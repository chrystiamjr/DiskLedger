package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sampleDoc(generatedAt string, avail uint64, alloc int64) Document {
	return Document{
		SchemaVersion: SchemaVersion,
		GeneratedAt:   generatedAt,
		Locale:        "pt-BR",
		Volume: VolumeSection{
			Path:           "~",
			TotalBytes:     500 * 1024 * 1024,
			UsedBytes:      500*1024*1024 - avail,
			AvailableBytes: avail,
		},
		Quarantine: QuarantineSection{
			Count: 1,
			Bytes: 1024,
		},
		Overview: []ObservationItem{
			{
				Path:           "~/Library/Caches",
				Kind:           "dir",
				Category:       "cache_location",
				Risk:           "low",
				ActionMode:     "quarantine",
				Status:         "complete",
				AllocatedBytes: int64Ptr(alloc),
			},
			{
				Path:           "~/Library/Mail",
				Kind:           "dir",
				Category:       "personal_files",
				Risk:           "high",
				ActionMode:     "readonly",
				Status:         "permission_denied",
				AllocatedBytes: nil,
			},
		},
		Dumps: []ObservationItem{
			{
				Path:           "~/Desktop/app.hprof",
				Kind:           "file",
				Category:       "possible_dump",
				Risk:           "low",
				ActionMode:     "quarantine",
				Status:         "complete",
				AllocatedBytes: int64Ptr(2048),
			},
		},
	}
}

func TestHistoryStore_ListMissingDirIsReadOnly(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state", "history")
	store := NewHistoryStore(dir, 0)
	if store.Dir() != dir {
		t.Fatalf("expected Dir()=%q, got %q", dir, store.Dir())
	}

	entries, err := store.List()
	if err != nil {
		t.Fatalf("List on missing dir failed: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected 0 entries, got %d", len(entries))
	}
	if _, statErr := os.Lstat(dir); !os.IsNotExist(statErr) {
		t.Fatalf("List must not create history directory, lstat err=%v", statErr)
	}
}

func TestHistoryStore_SaveListLoadAndPermissions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "history")
	store := NewHistoryStore(dir, 20)

	t1 := time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)
	t2 := t1.Add(10 * time.Minute)

	store.now = func() time.Time { return t1 }
	e1, err := store.Save(sampleDoc("", 100*1024*1024, 40*1024*1024))
	if err != nil {
		t.Fatalf("Save #1 failed: %v", err)
	}
	if e1.GeneratedAt != t1.Format(time.RFC3339) {
		t.Fatalf("expected auto GeneratedAt=%q, got %q", t1.Format(time.RFC3339), e1.GeneratedAt)
	}
	if e1.OverviewCount != 2 || e1.DumpsCount != 1 {
		t.Fatalf("unexpected counts: %+v", e1)
	}
	if e1.TotalMeasuredBytes != 40*1024*1024+2048 {
		t.Fatalf("unexpected TotalMeasuredBytes: %d", e1.TotalMeasuredBytes)
	}

	store.now = func() time.Time { return t2 }
	e2, err := store.Save(sampleDoc(t2.Format(time.RFC3339), 130*1024*1024, 10*1024*1024))
	if err != nil {
		t.Fatalf("Save #2 failed: %v", err)
	}

	entries, err := store.List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}
	if entries[0].ID != e2.ID || entries[1].ID != e1.ID {
		t.Fatalf("expected newest-first order [%s, %s], got [%s, %s]", e2.ID, e1.ID, entries[0].ID, entries[1].ID)
	}

	loaded, err := store.Load(e1.ID)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if loaded.SchemaVersion != SchemaVersion || loaded.Volume.AvailableBytes != 100*1024*1024 {
		t.Fatalf("unexpected loaded doc: %+v", loaded)
	}

	info, err := os.Lstat(filepath.Join(dir, e1.ID+".json"))
	if err != nil {
		t.Fatalf("Lstat snapshot: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 file perms, got %o", info.Mode().Perm())
	}
}

func TestHistoryStore_EnforcesStrictRetention(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "history")
	store := NewHistoryStore(dir, 3)

	base := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	var savedIDs []string
	for i := 0; i < 5; i++ {
		ts := base.Add(time.Duration(i) * time.Minute)
		store.now = func() time.Time { return ts }
		entry, err := store.Save(sampleDoc(ts.Format(time.RFC3339), uint64((i+1)*1024), int64((i+1)*512)))
		if err != nil {
			t.Fatalf("Save #%d failed: %v", i, err)
		}
		savedIDs = append(savedIDs, entry.ID)
	}

	entries, err := store.List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("expected retention cap of 3 entries, got %d", len(entries))
	}
	// Newest 3 should remain: savedIDs[4], savedIDs[3], savedIDs[2].
	want := []string{savedIDs[4], savedIDs[3], savedIDs[2]}
	for i, id := range want {
		if entries[i].ID != id {
			t.Fatalf("entries[%d].ID = %q, want %q", i, entries[i].ID, id)
		}
	}
	// Oldest 2 files must be pruned from disk.
	for _, oldID := range savedIDs[:2] {
		if _, err := os.Lstat(filepath.Join(dir, oldID+".json")); !os.IsNotExist(err) {
			t.Fatalf("expected pruned file %q to be deleted, err=%v", oldID, err)
		}
	}
}

func TestHistoryStore_RejectsSymlinksTraversalAndBadSchema(t *testing.T) {
	tmp := t.TempDir()

	// 1. Symlinked history directory is rejected on Save, List, Load.
	realDir := filepath.Join(tmp, "real")
	if err := os.MkdirAll(realDir, 0o700); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(tmp, "link-history")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatal(err)
	}
	linkStore := NewHistoryStore(linkDir, 5)
	if _, err := linkStore.Save(sampleDoc("2026-12-29T10:00:00Z", 100, 100)); err == nil {
		t.Fatalf("expected Save to reject symlinked history dir")
	}
	if _, err := linkStore.List(); err == nil {
		t.Fatalf("expected List to reject symlinked history dir")
	}
	if _, err := linkStore.Load("valid-id"); err == nil {
		t.Fatalf("expected Load to reject symlinked history dir")
	}

	// 2. Symlinked parent stateDir rejected on Save.
	parentLink := filepath.Join(tmp, "link-state")
	if err := os.Symlink(realDir, parentLink); err != nil {
		t.Fatal(err)
	}
	parentStore := NewHistoryStore(filepath.Join(parentLink, "history"), 5)
	if _, err := parentStore.Save(sampleDoc("2026-12-29T10:00:00Z", 100, 100)); err == nil {
		t.Fatalf("expected Save to reject symlinked parent state dir")
	}

	// 3. Symlink file, bad JSON, wrong schemaVersion, non-json, oversized file inside real historyDir.
	histDir := filepath.Join(tmp, "safe-history")
	store := NewHistoryStore(histDir, 5)
	good, err := store.Save(sampleDoc("2026-12-29T10:00:00Z", 100, 100))
	if err != nil {
		t.Fatalf("Save good doc failed: %v", err)
	}

	// Outside target symlinked into historyDir.
	outside := filepath.Join(tmp, "outside.json")
	if err := os.WriteFile(outside, []byte(`{"schemaVersion":"1","generatedAt":"2026-12-29T10:00:00Z"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(histDir, "symlink-snap.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(histDir, "corrupt.json"), []byte(`{not-json`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(histDir, "v2.json"), []byte(`{"schemaVersion":"2"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(histDir, "notes.txt"), []byte("ignore me"), 0o600); err != nil {
		t.Fatal(err)
	}
	hugePath := filepath.Join(histDir, "huge.json")
	f, err := os.Create(hugePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(maxHistoryFileBytes + 1024); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()

	entries, err := store.List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(entries) != 1 || entries[0].ID != good.ID {
		t.Fatalf("expected only valid snapshot %q, got %+v", good.ID, entries)
	}

	for _, badID := range []string{"", "../outside", "a/b", ".hidden", "bad id!", strings.Repeat("a", 129), "symlink-snap", "corrupt", "v2", "huge"} {
		if _, err := store.Load(badID); err == nil {
			t.Fatalf("expected Load(%q) to fail", badID)
		}
	}

	// Unsupported schemaVersion on Save.
	badDoc := sampleDoc("2026-12-29T10:00:00Z", 100, 100)
	badDoc.SchemaVersion = "2"
	if _, err := store.Save(badDoc); err == nil {
		t.Fatalf("expected Save with schemaVersion=2 to fail")
	}
}

func TestHistoryStore_EmptyDirConfig(t *testing.T) {
	store := NewHistoryStore("", 5)
	entries, err := store.List()
	if err != nil || len(entries) != 0 {
		t.Fatalf("expected empty list for empty dir, got (%v, %v)", entries, err)
	}
	if _, err := store.Save(sampleDoc("2026-12-29T10:00:00Z", 100, 100)); err == nil {
		t.Fatalf("expected Save error for empty dir")
	}
	if _, err := store.Load("snap-1"); err == nil {
		t.Fatalf("expected Load error for empty dir")
	}
}
