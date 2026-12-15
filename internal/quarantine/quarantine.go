package quarantine

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/envolvosystems/heap-sweeper/internal/classify"
	"github.com/envolvosystems/heap-sweeper/internal/policy"
)

// Sentinel errors returned by Manager operations.
var (
	ErrNotEligible       = errors.New("path is not eligible for quarantine")
	ErrDestinationExists = errors.New("restore destination already exists")
	ErrCrossDevice       = errors.New("cross-device move is not supported for quarantine")
	ErrEntryNotFound     = errors.New("quarantine entry not found")
	ErrOutsideQuarantine = errors.New("path is outside quarantine root")
)

// Entry lifecycle statuses recorded in the JSONL manifest and returned by List.
const (
	StatusStaged   = "staged"
	StatusRestored = "restored"
	StatusPurged   = "purged"
	StatusMissing  = "missing"
)

// Entry represents a single quarantined file or directory and its lifecycle state.
// All exported fields use camelCase JSON tags for Wails v2 TypeScript bindings.
type Entry struct {
	ID              string `json:"id"`
	BatchID         string `json:"batchId"`
	OriginalPath    string `json:"originalPath"`
	QuarantinedPath string `json:"quarantinedPath"`
	Kind            string `json:"kind"`
	Category        string `json:"category"`
	AllocatedBytes  int64  `json:"allocatedBytes"`
	StagedAt        string `json:"stagedAt"`
	Status          string `json:"status"`
}

// Manager coordinates same-volume reversible quarantine, JSONL manifest persistence,
// and daily append-only audit logs under stateDir.
type Manager struct {
	mu       sync.Mutex
	stateDir string
	homeDir  string
	now      func() time.Time
	devOf    func(path string, info os.FileInfo) (uint64, bool)
}

// NewManager constructs a quarantine Manager rooted at stateDir.
func NewManager(stateDir, homeDir string) *Manager {
	cleanState := ""
	if strings.TrimSpace(stateDir) != "" {
		cleanState = filepath.Clean(stateDir)
	}
	cleanHome := ""
	if strings.TrimSpace(homeDir) != "" {
		cleanHome = filepath.Clean(homeDir)
	}
	return &Manager{
		stateDir: cleanState,
		homeDir:  cleanHome,
		now:      time.Now,
		devOf:    defaultDevOf,
	}
}

// QuarantineRoot returns the directory holding quarantined batches and manifest.jsonl.
func (m *Manager) QuarantineRoot() string {
	return filepath.Join(m.stateDir, "quarantine")
}

// ManifestPath returns the path to the append-only JSONL quarantine manifest.
func (m *Manager) ManifestPath() string {
	return filepath.Join(m.QuarantineRoot(), "manifest.jsonl")
}

type stageCandidate struct {
	originalPath   string
	kind           string
	category       string
	allocatedBytes int64
}

func (m *Manager) requireStateDir() error {
	if m.stateDir == "" {
		return errors.New("quarantine state directory is empty")
	}
	return nil
}

// Stage validates every path with policy.EvaluateForStage and same-volume checks,
// then atomically moves each item into a new quarantine batch, recording manifest
// events and STAGE audit log lines.
func (m *Manager) Stage(paths []string) ([]Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.requireStateDir(); err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return []Entry{}, nil
	}

	qRoot := m.QuarantineRoot()
	if err := os.MkdirAll(qRoot, 0o755); err != nil {
		return nil, fmt.Errorf("create quarantine root: %w", err)
	}

	qRootInfo, err := os.Stat(qRoot)
	if err != nil {
		return nil, fmt.Errorf("stat quarantine root: %w", err)
	}
	qRootDev, hasQRootDev := m.devOf(qRoot, qRootInfo)

	resolvedQRoot, err := filepath.EvalSymlinks(qRoot)
	if err != nil {
		return nil, fmt.Errorf("resolve quarantine root: %w", err)
	}
	resolvedQRoot = filepath.Clean(resolvedQRoot)

	resolvedStateDir := filepath.Clean(m.stateDir)
	if rs, err := filepath.EvalSymlinks(m.stateDir); err == nil {
		resolvedStateDir = filepath.Clean(rs)
	}

	// Validate all requested paths before moving any item on disk.
	candidates := make([]stageCandidate, 0, len(paths))
	seenPaths := make(map[string]struct{}, len(paths))
	resolvedTargets := make([]string, 0, len(paths))
	for _, rawPath := range paths {
		dec, evalErr := policy.EvaluateForStage(rawPath, m.homeDir)
		if evalErr != nil {
			return nil, fmt.Errorf("evaluate %s: %w", rawPath, evalErr)
		}
		if !dec.Eligible {
			return nil, fmt.Errorf("%w: %s: %s", ErrNotEligible, rawPath, dec.Reason)
		}

		cleanPath := filepath.Clean(rawPath)
		if _, dup := seenPaths[cleanPath]; dup {
			continue
		}
		seenPaths[cleanPath] = struct{}{}

		info, err := os.Lstat(cleanPath)
		if err != nil {
			return nil, fmt.Errorf("lstat %s: %w", cleanPath, err)
		}
		if info.Mode()&os.ModeSymlink != 0 || (!info.IsDir() && !info.Mode().IsRegular()) {
			return nil, fmt.Errorf("%w: %s: unsupported filesystem entry", ErrNotEligible, cleanPath)
		}

		// Prevent staging anything inside or enclosing the quarantine/state directory.
		resolvedParent, err := filepath.EvalSymlinks(filepath.Dir(cleanPath))
		if err != nil {
			return nil, fmt.Errorf("resolve parent of %s: %w", cleanPath, err)
		}
		resolvedTarget := filepath.Clean(filepath.Join(resolvedParent, filepath.Base(cleanPath)))
		if pathsOverlap(resolvedTarget, resolvedQRoot) || pathsOverlap(resolvedTarget, resolvedStateDir) {
			return nil, fmt.Errorf("%w: %s: overlaps quarantine state directory", ErrNotEligible, cleanPath)
		}
		if m.homeDir != "" {
			legacyState := filepath.Join(m.homeDir, ".local", "state", "heap-sweeper")
			if resolvedLegacy, lerr := resolveNonExistentPath(legacyState); lerr == nil && pathsOverlap(resolvedTarget, resolvedLegacy) {
				return nil, fmt.Errorf("%w: %s: overlaps legacy quarantine state directory", ErrNotEligible, cleanPath)
			} else if pathsOverlap(resolvedTarget, legacyState) {
				return nil, fmt.Errorf("%w: %s: overlaps legacy quarantine state directory", ErrNotEligible, cleanPath)
			}
		}
		for _, prev := range resolvedTargets {
			if pathsOverlap(resolvedTarget, prev) {
				return nil, fmt.Errorf("%w: %s: overlaps another path in the same batch", ErrNotEligible, cleanPath)
			}
		}
		resolvedTargets = append(resolvedTargets, resolvedTarget)

		if hasQRootDev {
			if targetDev, ok := m.devOf(cleanPath, info); ok && targetDev != qRootDev {
				return nil, fmt.Errorf("%w: %s", ErrCrossDevice, cleanPath)
			}
		}

		kind := "file"
		if info.IsDir() {
			kind = "directory"
		}
		cls := classify.Path(cleanPath, m.homeDir)
		allocBytes := computeAllocatedBytes(cleanPath, info)

		candidates = append(candidates, stageCandidate{
			originalPath:   cleanPath,
			kind:           kind,
			category:       string(cls.Category),
			allocatedBytes: allocBytes,
		})
	}

	if len(candidates) == 0 {
		return []Entry{}, nil
	}

	now := m.now()
	batchID := fmt.Sprintf("%s-%s", now.UTC().Format("20060102T150405Z"), randomHex(4))
	batchDir := filepath.Join(qRoot, batchID)
	if err := os.MkdirAll(batchDir, 0o755); err != nil {
		return nil, fmt.Errorf("create batch directory: %w", err)
	}

	staged := make([]Entry, 0, len(candidates))
	stagedAt := now.Format(time.RFC3339)

	for _, cand := range candidates {
		entryID := randomHex(8)
		dstName := fmt.Sprintf("%s-%s", entryID, sanitizeBaseName(filepath.Base(cand.originalPath)))
		dstPath := filepath.Join(batchDir, dstName)

		if err := os.Rename(cand.originalPath, dstPath); err != nil {
			if len(staged) == 0 {
				_ = os.Remove(batchDir)
			}
			if errors.Is(err, syscall.EXDEV) {
				return staged, fmt.Errorf("%w: %s", ErrCrossDevice, cand.originalPath)
			}
			return staged, fmt.Errorf("move %s to quarantine: %w", cand.originalPath, err)
		}

		entry := Entry{
			ID:              entryID,
			BatchID:         batchID,
			OriginalPath:    cand.originalPath,
			QuarantinedPath: dstPath,
			Kind:            cand.kind,
			Category:        cand.category,
			AllocatedBytes:  cand.allocatedBytes,
			StagedAt:        stagedAt,
			Status:          StatusStaged,
		}

		if err := m.appendManifestEntry(entry); err != nil {
			// Roll back the move so the filesystem never drifts from the manifest.
			_ = os.Rename(dstPath, cand.originalPath)
			if len(staged) == 0 {
				_ = os.Remove(batchDir)
			}
			return staged, fmt.Errorf("record manifest entry for %s: %w", cand.originalPath, err)
		}

		if err := m.appendAuditLog(now, "STAGE", entry.OriginalPath, entry.AllocatedBytes, entry.Category); err != nil {
			return append(staged, entry), fmt.Errorf("append audit log for %s: %w", cand.originalPath, err)
		}

		staged = append(staged, entry)
	}

	return staged, nil
}

// List folds the append-only manifest by entry ID (skipping corrupted lines safely)
// and returns active "staged" and "missing" entries.
func (m *Manager) List() ([]Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.requireStateDir(); err != nil {
		return nil, err
	}

	order, byID, err := m.loadManifest()
	if err != nil {
		return nil, err
	}

	active := make([]Entry, 0, len(order))
	for _, id := range order {
		entry := byID[id]
		if entry.Status != StatusStaged && entry.Status != StatusMissing {
			continue
		}
		if entry.Status == StatusStaged {
			if strings.TrimSpace(entry.QuarantinedPath) == "" {
				entry.Status = StatusMissing
			} else if _, err := os.Lstat(entry.QuarantinedPath); errors.Is(err, os.ErrNotExist) {
				entry.Status = StatusMissing
			}
		}
		active = append(active, entry)
	}

	return active, nil
}

// Restore moves an active staged item back to its OriginalPath without overwriting
// any existing file or directory at the destination.
func (m *Manager) Restore(entryID string) (Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.requireStateDir(); err != nil {
		return Entry{}, err
	}

	_, byID, err := m.loadManifest()
	if err != nil {
		return Entry{}, err
	}

	entry, ok := byID[entryID]
	if !ok || entry.Status != StatusStaged {
		return Entry{}, fmt.Errorf("%w: %s", ErrEntryNotFound, entryID)
	}

	resolvedQuarantined, resolvedRoot, err := m.validateInsideQuarantine(entry.QuarantinedPath)
	if err != nil {
		return Entry{}, err
	}

	qInfo, err := os.Lstat(resolvedQuarantined)
	if err != nil {
		return Entry{}, fmt.Errorf("inspect quarantined item %s: %w", entry.QuarantinedPath, err)
	}
	if qInfo.Mode()&os.ModeSymlink != 0 {
		return Entry{}, fmt.Errorf("%w: quarantined path is a symlink: %s", ErrOutsideQuarantine, entry.QuarantinedPath)
	}

	if strings.TrimSpace(entry.OriginalPath) == "" || hasParentTraversal(entry.OriginalPath) || !filepath.IsAbs(entry.OriginalPath) {
		return Entry{}, fmt.Errorf("invalid restore destination %q", entry.OriginalPath)
	}
	origPath := filepath.Clean(entry.OriginalPath)

	if _, err := os.Lstat(origPath); err == nil {
		return Entry{}, fmt.Errorf("%w: %s", ErrDestinationExists, origPath)
	} else if !errors.Is(err, os.ErrNotExist) {
		return Entry{}, fmt.Errorf("inspect restore destination %s: %w", origPath, err)
	}

	origParent := filepath.Dir(origPath)
	if err := os.MkdirAll(origParent, 0o755); err != nil {
		return Entry{}, fmt.Errorf("create restore parent directory %s: %w", origParent, err)
	}

	if parentInfo, err := os.Stat(origParent); err == nil {
		if qDev, ok1 := m.devOf(resolvedQuarantined, qInfo); ok1 {
			if pDev, ok2 := m.devOf(origParent, parentInfo); ok2 && qDev != pDev {
				return Entry{}, fmt.Errorf("%w: %s", ErrCrossDevice, origPath)
			}
		}
	}

	if err := os.Rename(resolvedQuarantined, origPath); err != nil {
		if errors.Is(err, syscall.EXDEV) {
			return Entry{}, fmt.Errorf("%w: %s", ErrCrossDevice, origPath)
		}
		return Entry{}, fmt.Errorf("restore %s to %s: %w", entry.QuarantinedPath, origPath, err)
	}

	entry.Status = StatusRestored
	if err := m.appendManifestEntry(entry); err != nil {
		_ = os.Rename(origPath, resolvedQuarantined)
		return Entry{}, fmt.Errorf("record restore manifest event for %s: %w", entry.ID, err)
	}

	removeEmptyBatchDir(filepath.Dir(resolvedQuarantined), resolvedRoot)

	now := m.now()
	if err := m.appendAuditLog(now, "RESTORE", entry.OriginalPath, entry.AllocatedBytes, entry.Category); err != nil {
		return entry, fmt.Errorf("append restore audit log for %s: %w", entry.ID, err)
	}

	return entry, nil
}

type purgeTarget struct {
	entry        Entry
	resolvedPath string
	resolvedRoot string
}

// Purge permanently deletes quarantined entries strictly contained inside QuarantineRoot,
// recording manifest events, PURGE audit log lines, and cleaning up empty batch directories.
func (m *Manager) Purge(entryIDs []string) ([]Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.requireStateDir(); err != nil {
		return nil, err
	}
	if len(entryIDs) == 0 {
		return []Entry{}, nil
	}

	_, byID, err := m.loadManifest()
	if err != nil {
		return nil, err
	}

	// Validate all requested IDs and path containment before deleting anything.
	targets := make([]purgeTarget, 0, len(entryIDs))
	seenIDs := make(map[string]struct{}, len(entryIDs))
	for _, id := range entryIDs {
		if _, dup := seenIDs[id]; dup {
			continue
		}
		seenIDs[id] = struct{}{}

		entry, ok := byID[id]
		if !ok || (entry.Status != StatusStaged && entry.Status != StatusMissing) {
			return nil, fmt.Errorf("%w: %s", ErrEntryNotFound, id)
		}

		resolvedTarget, resolvedRoot, err := m.validateInsideQuarantine(entry.QuarantinedPath)
		if err != nil {
			return nil, err
		}

		targets = append(targets, purgeTarget{
			entry:        entry,
			resolvedPath: resolvedTarget,
			resolvedRoot: resolvedRoot,
		})
	}

	now := m.now()
	purged := make([]Entry, 0, len(targets))
	for _, tgt := range targets {
		if err := os.RemoveAll(tgt.resolvedPath); err != nil {
			return purged, fmt.Errorf("purge quarantined path %s: %w", tgt.entry.QuarantinedPath, err)
		}

		entry := tgt.entry
		entry.Status = StatusPurged
		if err := m.appendManifestEntry(entry); err != nil {
			return purged, fmt.Errorf("record purge manifest event for %s: %w", entry.ID, err)
		}

		removeEmptyBatchDir(filepath.Dir(tgt.resolvedPath), tgt.resolvedRoot)

		if err := m.appendAuditLog(now, "PURGE", entry.OriginalPath, entry.AllocatedBytes, entry.Category); err != nil {
			return append(purged, entry), fmt.Errorf("append purge audit log for %s: %w", entry.ID, err)
		}

		purged = append(purged, entry)
	}

	return purged, nil
}

func (m *Manager) loadManifest() ([]string, map[string]Entry, error) {
	if err := m.requireStateDir(); err != nil {
		return nil, nil, err
	}

	byID := make(map[string]Entry)
	order := make([]string, 0)

	f, err := os.Open(m.ManifestPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return order, byID, nil
		}
		return nil, nil, fmt.Errorf("open quarantine manifest: %w", err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var ev Entry
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			// Tolerate corrupted/truncated JSONL lines safely.
			continue
		}
		if strings.TrimSpace(ev.ID) == "" {
			continue
		}
		if existing, ok := byID[ev.ID]; ok {
			byID[ev.ID] = mergeEntry(existing, ev)
		} else {
			order = append(order, ev.ID)
			byID[ev.ID] = ev
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, nil, fmt.Errorf("read quarantine manifest: %w", err)
	}

	return order, byID, nil
}

func mergeEntry(base, update Entry) Entry {
	if update.BatchID != "" {
		base.BatchID = update.BatchID
	}
	if update.OriginalPath != "" {
		base.OriginalPath = update.OriginalPath
	}
	if update.QuarantinedPath != "" {
		base.QuarantinedPath = update.QuarantinedPath
	}
	if update.Kind != "" {
		base.Kind = update.Kind
	}
	if update.Category != "" {
		base.Category = update.Category
	}
	if update.AllocatedBytes > 0 {
		base.AllocatedBytes = update.AllocatedBytes
	}
	if update.StagedAt != "" {
		base.StagedAt = update.StagedAt
	}
	if update.Status != "" {
		base.Status = update.Status
	}
	return base
}

func (m *Manager) appendManifestEntry(entry Entry) error {
	if err := os.MkdirAll(m.QuarantineRoot(), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	data = append(data, '\n')

	f, err := os.OpenFile(m.ManifestPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func (m *Manager) appendAuditLog(ts time.Time, action, origPath string, allocatedBytes int64, category string) error {
	if err := os.MkdirAll(m.stateDir, 0o755); err != nil {
		return err
	}
	logPath := filepath.Join(m.stateDir, fmt.Sprintf("cleanup-%s.log", ts.Format("2006-01-02")))
	safePath := sanitizeLogField(origPath)
	safeCategory := sanitizeLogField(category)
	if safeCategory == "" {
		safeCategory = "unknown"
	}
	line := fmt.Sprintf("%s %s %s %d %s\n", ts.Format(time.RFC3339), action, safePath, allocatedBytes, safeCategory)

	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(line); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// validateInsideQuarantine verifies rawTarget is strictly contained inside QuarantineRoot
// after cleaning and symlink resolution, rejecting "..", symlinks, and external escapes.
func (m *Manager) validateInsideQuarantine(rawTarget string) (string, string, error) {
	if strings.TrimSpace(rawTarget) == "" {
		return "", "", fmt.Errorf("%w: empty path", ErrOutsideQuarantine)
	}
	if hasParentTraversal(rawTarget) {
		return "", "", fmt.Errorf("%w: path contains '..': %s", ErrOutsideQuarantine, rawTarget)
	}
	cleanTarget := filepath.Clean(rawTarget)
	if !filepath.IsAbs(cleanTarget) {
		return "", "", fmt.Errorf("%w: path is not absolute: %s", ErrOutsideQuarantine, rawTarget)
	}

	qRoot := m.QuarantineRoot()
	resolvedRoot, err := filepath.EvalSymlinks(qRoot)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", "", fmt.Errorf("%w: quarantine root does not exist", ErrOutsideQuarantine)
		}
		return "", "", fmt.Errorf("resolve quarantine root: %w", err)
	}
	resolvedRoot = filepath.Clean(resolvedRoot)
	resolvedManifest := filepath.Join(resolvedRoot, "manifest.jsonl")

	if info, err := os.Lstat(cleanTarget); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return "", "", fmt.Errorf("%w: quarantined path is a symlink: %s", ErrOutsideQuarantine, rawTarget)
		}
		resolvedTarget, err := filepath.EvalSymlinks(cleanTarget)
		if err != nil {
			return "", "", fmt.Errorf("%w: cannot resolve path %s: %v", ErrOutsideQuarantine, rawTarget, err)
		}
		resolvedTarget = filepath.Clean(resolvedTarget)
		if !isStrictDescendant(resolvedTarget, resolvedRoot) || resolvedTarget == resolvedManifest {
			return "", "", fmt.Errorf("%w: %s", ErrOutsideQuarantine, rawTarget)
		}
		return resolvedTarget, resolvedRoot, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", "", fmt.Errorf("inspect quarantined path %s: %w", rawTarget, err)
	}

	// Target does not exist on disk (e.g. StatusMissing). Walk up to the deepest
	// existing ancestor, resolve symlinks there, and verify strict containment.
	resolvedMissing, err := resolveNonExistentPath(cleanTarget)
	if err != nil {
		return "", "", fmt.Errorf("%w: cannot resolve ancestor of %s: %v", ErrOutsideQuarantine, rawTarget, err)
	}
	if !isStrictDescendant(resolvedMissing, resolvedRoot) || resolvedMissing == resolvedManifest {
		return "", "", fmt.Errorf("%w: %s", ErrOutsideQuarantine, rawTarget)
	}
	return resolvedMissing, resolvedRoot, nil
}

func resolveNonExistentPath(cleanTarget string) (string, error) {
	var tail []string
	cur := cleanTarget
	for {
		if _, err := os.Lstat(cur); err == nil {
			resolvedBase, err := filepath.EvalSymlinks(cur)
			if err != nil {
				return "", err
			}
			parts := make([]string, 0, len(tail)+1)
			parts = append(parts, filepath.Clean(resolvedBase))
			for i := len(tail) - 1; i >= 0; i-- {
				parts = append(parts, tail[i])
			}
			return filepath.Clean(filepath.Join(parts...)), nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}

		parent := filepath.Dir(cur)
		if parent == cur {
			return "", os.ErrNotExist
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

func isStrictDescendant(target, root string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	if rel == "." || rel == ".." {
		return false
	}
	if strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return !filepath.IsAbs(rel)
}

func pathsOverlap(a, b string) bool {
	return a == b || isStrictDescendant(a, b) || isStrictDescendant(b, a)
}

func hasParentTraversal(rawPath string) bool {
	for _, seg := range strings.Split(filepath.ToSlash(rawPath), "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

func removeEmptyBatchDir(batchDir, resolvedRoot string) {
	cleanBatch := filepath.Clean(batchDir)
	if !isStrictDescendant(cleanBatch, resolvedRoot) {
		return
	}
	_ = os.Remove(cleanBatch)
}

func defaultDevOf(_ string, info os.FileInfo) (uint64, bool) {
	if st, ok := info.Sys().(*syscall.Stat_t); ok && st != nil {
		return uint64(uint32(st.Dev)), true
	}
	return 0, false
}

type devInode struct {
	dev uint64
	ino uint64
}

func allocatedBytesForInfo(info os.FileInfo) (int64, devInode, bool) {
	if st, ok := info.Sys().(*syscall.Stat_t); ok && st != nil {
		var alloc int64
		if st.Blocks > 0 {
			alloc = st.Blocks * 512
		}
		return alloc, devInode{dev: uint64(uint32(st.Dev)), ino: st.Ino}, true
	}
	return info.Size(), devInode{}, false
}

func computeAllocatedBytes(targetPath string, rootInfo os.FileInfo) int64 {
	rootAlloc, rootKey, hasStat := allocatedBytesForInfo(rootInfo)
	if !rootInfo.IsDir() {
		return rootAlloc
	}

	seen := make(map[devInode]struct{}, 64)
	if hasStat {
		seen[rootKey] = struct{}{}
	}
	total := rootAlloc
	rootDev := rootKey.dev

	stack := []string{targetPath}
	for len(stack) > 0 {
		dir := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, de := range entries {
			if de.Type()&os.ModeSymlink != 0 {
				continue
			}
			childPath := filepath.Join(dir, de.Name())
			info, err := os.Lstat(childPath)
			if err != nil {
				continue
			}
			if info.Mode()&os.ModeSymlink != 0 {
				continue
			}

			alloc, key, ok := allocatedBytesForInfo(info)
			if ok {
				if hasStat && key.dev != rootDev {
					continue
				}
				if _, dup := seen[key]; dup {
					continue
				}
				seen[key] = struct{}{}
			}
			total += alloc

			if info.IsDir() {
				stack = append(stack, childPath)
			}
		}
	}

	return total
}

func randomHex(numBytes int) string {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		// Fallback to monotonic timestamp bytes if crypto/rand is ever unavailable.
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func sanitizeBaseName(base string) string {
	base = strings.ReplaceAll(base, "/", "_")
	base = strings.ReplaceAll(base, "\\", "_")
	base = strings.ReplaceAll(base, "\x00", "_")
	if base == "" || base == "." || base == ".." {
		return "item"
	}
	return base
}

func sanitizeLogField(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}
