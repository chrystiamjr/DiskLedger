package report

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultHistoryRetention is the hard upper bound of local scan snapshots retained on disk.
	DefaultHistoryRetention = 20

	maxHistoryFileBytes = 16 * 1024 * 1024
)

// HistoryEntry is a lightweight metadata summary of a saved schemaVersion "1" scan snapshot.
type HistoryEntry struct {
	ID                   string `json:"id"`
	GeneratedAt          string `json:"generatedAt"`
	VolumePath           string `json:"volumePath"`
	VolumeTotalBytes     uint64 `json:"volumeTotalBytes"`
	VolumeUsedBytes      uint64 `json:"volumeUsedBytes"`
	VolumeAvailableBytes uint64 `json:"volumeAvailableBytes"`
	OverviewCount        int    `json:"overviewCount"`
	DumpsCount           int    `json:"dumpsCount"`
	TotalMeasuredBytes   int64  `json:"totalMeasuredBytes"`
	QuarantineCount      int    `json:"quarantineCount"`
	QuarantineBytes      int64  `json:"quarantineBytes"`
}

// HistoryStore persists bounded, redacted schemaVersion "1" scan snapshots under a local directory.
type HistoryStore struct {
	mu         sync.Mutex
	dir        string
	maxEntries int
	now        func() time.Time
}

// NewHistoryStore constructs a HistoryStore rooted at dir with retention capped at maxEntries.
// Passing maxEntries <= 0 falls back to DefaultHistoryRetention.
func NewHistoryStore(dir string, maxEntries int) *HistoryStore {
	cleanDir := strings.TrimSpace(dir)
	if cleanDir != "" {
		cleanDir = filepath.Clean(cleanDir)
	}
	if maxEntries <= 0 {
		maxEntries = DefaultHistoryRetention
	}
	return &HistoryStore{
		dir:        cleanDir,
		maxEntries: maxEntries,
		now:        func() time.Time { return time.Now().UTC() },
	}
}

// Dir returns the configured history storage directory.
func (s *HistoryStore) Dir() string {
	return s.dir
}

// Save writes doc as an atomic schemaVersion "1" JSON snapshot and enforces strict retention.
func (s *HistoryStore) Save(doc Document) (HistoryEntry, error) {
	if s.dir == "" {
		return HistoryEntry{}, errors.New("history directory is not configured")
	}
	if doc.SchemaVersion != SchemaVersion {
		return HistoryEntry{}, fmt.Errorf("unsupported schemaVersion %q", doc.SchemaVersion)
	}
	if strings.TrimSpace(doc.GeneratedAt) == "" {
		doc.GeneratedAt = s.now().UTC().Format(time.RFC3339)
	}

	payload, err := Render(doc, FormatJSON)
	if err != nil {
		return HistoryEntry{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.ensureSafeDir(); err != nil {
		return HistoryEntry{}, err
	}

	id, err := s.newSnapshotID(doc.GeneratedAt)
	if err != nil {
		return HistoryEntry{}, err
	}

	destPath := filepath.Join(s.dir, id+".json")
	if err := writeAtomicPrivate(destPath, payload); err != nil {
		return HistoryEntry{}, err
	}

	if err := s.pruneLocked(); err != nil {
		return HistoryEntry{}, err
	}

	return SummarizeDocument(id, doc), nil
}

// List returns saved history entries ordered newest-first without creating or mutating state.
// Missing directories yield an empty slice so startup stays strictly read-only.
func (s *HistoryStore) List() ([]HistoryEntry, error) {
	if s.dir == "" {
		return []HistoryEntry{}, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	info, err := os.Lstat(s.dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []HistoryEntry{}, nil
		}
		return nil, fmt.Errorf("stat history dir: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return nil, errors.New("history directory must be a real directory, not a symlink")
	}

	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, fmt.Errorf("read history dir: %w", err)
	}

	out := make([]HistoryEntry, 0, len(entries))
	for _, de := range entries {
		name := de.Name()
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		id := strings.TrimSuffix(name, ".json")
		if !isValidHistoryID(id) {
			continue
		}
		doc, err := s.loadLocked(id)
		if err != nil {
			continue
		}
		out = append(out, SummarizeDocument(id, doc))
	}

	slices.SortFunc(out, compareHistoryEntriesDesc)
	return out, nil
}

// Load reads and validates a single schemaVersion "1" snapshot by ID without following symlinks.
func (s *HistoryStore) Load(id string) (Document, error) {
	if s.dir == "" {
		return Document{}, errors.New("history directory is not configured")
	}
	if !isValidHistoryID(id) {
		return Document{}, fmt.Errorf("invalid history snapshot id %q", id)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	info, err := os.Lstat(s.dir)
	if err != nil {
		return Document{}, fmt.Errorf("stat history dir: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return Document{}, errors.New("history directory must be a real directory, not a symlink")
	}

	return s.loadLocked(id)
}

// SummarizeDocument builds a HistoryEntry summary from a schemaVersion "1" Document.
func SummarizeDocument(id string, doc Document) HistoryEntry {
	var totalMeasured int64
	seen := make(map[string]struct{}, len(doc.Overview)+len(doc.Dumps))
	addMeasured := func(items []ObservationItem) {
		for _, item := range items {
			if item.Path == "" {
				continue
			}
			if _, ok := seen[item.Path]; ok {
				continue
			}
			if item.AllocatedBytes != nil {
				seen[item.Path] = struct{}{}
				totalMeasured += *item.AllocatedBytes
			}
		}
	}
	addMeasured(doc.Overview)
	addMeasured(doc.Dumps)

	return HistoryEntry{
		ID:                   id,
		GeneratedAt:          doc.GeneratedAt,
		VolumePath:           doc.Volume.Path,
		VolumeTotalBytes:     doc.Volume.TotalBytes,
		VolumeUsedBytes:      doc.Volume.UsedBytes,
		VolumeAvailableBytes: doc.Volume.AvailableBytes,
		OverviewCount:        len(doc.Overview),
		DumpsCount:           len(doc.Dumps),
		TotalMeasuredBytes:   totalMeasured,
		QuarantineCount:      doc.Quarantine.Count,
		QuarantineBytes:      doc.Quarantine.Bytes,
	}
}

func (s *HistoryStore) ensureSafeDir() error {
	info, err := os.Lstat(s.dir)
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return errors.New("history directory must be a real directory, not a symlink")
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat history dir: %w", err)
	}

	// Verify parent state directory is not a symlink if it already exists.
	parent := filepath.Dir(s.dir)
	if pInfo, pErr := os.Lstat(parent); pErr == nil && pInfo.Mode()&os.ModeSymlink != 0 {
		return errors.New("history parent directory must not be a symlink")
	}

	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return fmt.Errorf("create history dir: %w", err)
	}
	return nil
}

func (s *HistoryStore) newSnapshotID(generatedAt string) (string, error) {
	ts := s.now().UTC()
	if parsed, err := time.Parse(time.RFC3339, generatedAt); err == nil {
		// Preserve millisecond precision from now if generatedAt has second precision.
		if parsed.Nanosecond() == 0 && ts.Truncate(time.Second).Equal(parsed.UTC()) {
			ts = ts.UTC()
		} else {
			ts = parsed.UTC()
		}
	}
	var rnd [4]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return "", fmt.Errorf("generate snapshot id: %w", err)
	}
	return fmt.Sprintf("%s-%s", ts.Format("20060102T150405.000Z"), hex.EncodeToString(rnd[:])), nil
}

func (s *HistoryStore) loadLocked(id string) (Document, error) {
	fullPath := filepath.Join(s.dir, id+".json")
	if filepath.Dir(fullPath) != s.dir {
		return Document{}, fmt.Errorf("snapshot path escapes history dir: %q", id)
	}
	info, err := os.Lstat(fullPath)
	if err != nil {
		return Document{}, fmt.Errorf("stat snapshot %q: %w", id, err)
	}
	if !info.Mode().IsRegular() {
		return Document{}, fmt.Errorf("snapshot %q is not a regular file", id)
	}
	if info.Size() > maxHistoryFileBytes {
		return Document{}, fmt.Errorf("snapshot %q exceeds size limit", id)
	}

	raw, err := os.ReadFile(fullPath)
	if err != nil {
		return Document{}, fmt.Errorf("read snapshot %q: %w", id, err)
	}

	var doc Document
	if err := json.Unmarshal(raw, &doc); err != nil {
		return Document{}, fmt.Errorf("decode snapshot %q: %w", id, err)
	}
	if doc.SchemaVersion != SchemaVersion {
		return Document{}, fmt.Errorf("snapshot %q has unsupported schemaVersion %q", id, doc.SchemaVersion)
	}
	return doc, nil
}

func (s *HistoryStore) pruneLocked() error {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return fmt.Errorf("read history dir for prune: %w", err)
	}

	type candidate struct {
		id       string
		fullPath string
		modTime  time.Time
	}
	valid := make([]candidate, 0, len(entries))
	for _, de := range entries {
		name := de.Name()
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		id := strings.TrimSuffix(name, ".json")
		if !isValidHistoryID(id) {
			continue
		}
		fullPath := filepath.Join(s.dir, name)
		info, err := os.Lstat(fullPath)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		valid = append(valid, candidate{id: id, fullPath: fullPath, modTime: info.ModTime()})
	}

	if len(valid) <= s.maxEntries {
		return nil
	}

	// Sort newest-first by snapshot ID (UTC timestamp prefix), tie-breaking by modTime.
	slices.SortFunc(valid, func(a, b candidate) int {
		if c := cmp.Compare(b.id, a.id); c != 0 {
			return c
		}
		return b.modTime.Compare(a.modTime)
	})

	for _, old := range valid[s.maxEntries:] {
		if filepath.Dir(old.fullPath) != s.dir {
			continue
		}
		info, err := os.Lstat(old.fullPath)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if err := os.Remove(old.fullPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("prune old snapshot %q: %w", old.id, err)
		}
	}
	return nil
}

func isValidHistoryID(id string) bool {
	if id == "" || len(id) > 128 || strings.HasPrefix(id, ".") || strings.Contains(id, "..") {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if !isAlphaNum && c != '-' && c != '_' && c != '.' {
			return false
		}
	}
	return true
}

func compareHistoryEntriesDesc(a, b HistoryEntry) int {
	ta, errA := time.Parse(time.RFC3339, a.GeneratedAt)
	tb, errB := time.Parse(time.RFC3339, b.GeneratedAt)
	if errA == nil && errB == nil && !ta.Equal(tb) {
		if tb.After(ta) {
			return 1
		}
		return -1
	}
	return cmp.Compare(b.ID, a.ID)
}

func writeAtomicPrivate(destPath string, data []byte) error {
	dir := filepath.Dir(destPath)
	tmpFile, err := os.CreateTemp(dir, ".diskledger-history-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp history file: %w", err)
	}
	tmpName := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("write temp history file: %w", err)
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("sync temp history file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("close temp history file: %w", err)
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		return fmt.Errorf("chmod temp history file: %w", err)
	}
	if err := os.Rename(tmpName, destPath); err != nil {
		return fmt.Errorf("rename temp history file: %w", err)
	}
	cleanup = false
	return nil
}
