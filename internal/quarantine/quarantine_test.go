package quarantine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestStageRestoreAndPurgeRoundTrip(t *testing.T) {
	root := t.TempDir()
	homeDir := filepath.Join(root, "home")
	stateDir := filepath.Join(root, "state")

	cacheDir := filepath.Join(homeDir, ".cache", "sample-tool")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatalf("mkdir cacheDir: %v", err)
	}
	cachePayload := bytes.Repeat([]byte("c"), 8192)
	cacheFile := filepath.Join(cacheDir, "artifact.bin")
	if err := os.WriteFile(cacheFile, cachePayload, 0o644); err != nil {
		t.Fatalf("write cacheFile: %v", err)
	}

	hprofPath := filepath.Join(homeDir, "java_pid4242.hprof")
	hprofPayload := bytes.Repeat([]byte("h"), 16384)
	if err := os.WriteFile(hprofPath, hprofPayload, 0o644); err != nil {
		t.Fatalf("write hprofPath: %v", err)
	}

	m := NewManager(stateDir, homeDir)

	staged, err := m.Stage([]string{cacheDir, hprofPath})
	if err != nil {
		t.Fatalf("Stage returned unexpected error: %v", err)
	}
	if len(staged) != 2 {
		t.Fatalf("Stage returned %d entries, want 2", len(staged))
	}

	// Verify camelCase JSON tags for Wails v2 bindings.
	rawJSON, err := json.Marshal(staged[0])
	if err != nil {
		t.Fatalf("json.Marshal(Entry): %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(rawJSON, &fields); err != nil {
		t.Fatalf("json.Unmarshal(Entry): %v", err)
	}
	expectedKeys := []string{
		"id", "batchId", "originalPath", "quarantinedPath",
		"kind", "category", "allocatedBytes", "stagedAt", "status",
	}
	for _, k := range expectedKeys {
		if _, ok := fields[k]; !ok {
			t.Errorf("JSON output missing expected camelCase key %q: %s", k, string(rawJSON))
		}
	}
	if len(fields) != len(expectedKeys) {
		t.Errorf("JSON output has %d keys, want %d: %s", len(fields), len(expectedKeys), string(rawJSON))
	}

	byOrig := map[string]Entry{}
	for _, e := range staged {
		byOrig[e.OriginalPath] = e
		if e.ID == "" || e.BatchID == "" {
			t.Errorf("entry missing ID or BatchID: %+v", e)
		}
		if e.Status != StatusStaged {
			t.Errorf("entry %s status = %q, want %q", e.ID, e.Status, StatusStaged)
		}
		if _, err := time.Parse(time.RFC3339, e.StagedAt); err != nil {
			t.Errorf("entry %s StagedAt %q is not RFC3339: %v", e.ID, e.StagedAt, err)
		}
		if e.AllocatedBytes <= 0 {
			t.Errorf("entry %s AllocatedBytes = %d, want > 0", e.ID, e.AllocatedBytes)
		}
		if _, err := os.Lstat(e.OriginalPath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("original path %s still exists after Stage (err=%v)", e.OriginalPath, err)
		}
		if _, err := os.Lstat(e.QuarantinedPath); err != nil {
			t.Errorf("quarantined path %s missing after Stage: %v", e.QuarantinedPath, err)
		}
	}

	cacheEntry := byOrig[filepath.Clean(cacheDir)]
	hprofEntry := byOrig[filepath.Clean(hprofPath)]
	if cacheEntry.BatchID != hprofEntry.BatchID {
		t.Errorf("entries in same Stage call have different BatchIDs: %q vs %q", cacheEntry.BatchID, hprofEntry.BatchID)
	}
	if cacheEntry.Kind != "directory" || cacheEntry.Category != "cache_location" {
		t.Errorf("cacheEntry kind/category = (%q, %q), want (directory, cache_location)", cacheEntry.Kind, cacheEntry.Category)
	}
	if hprofEntry.Kind != "file" || hprofEntry.Category != "possible_dump" {
		t.Errorf("hprofEntry kind/category = (%q, %q), want (file, possible_dump)", hprofEntry.Kind, hprofEntry.Category)
	}

	// List() returns 2 staged entries.
	listed, err := m.List()
	if err != nil {
		t.Fatalf("List after Stage: %v", err)
	}
	if len(listed) != 2 {
		t.Fatalf("List after Stage returned %d entries, want 2", len(listed))
	}

	// Verify audit log has STAGE lines.
	logPath := filepath.Join(stateDir, fmt.Sprintf("cleanup-%s.log", time.Now().Format("2006-01-02")))
	logLines := readAuditLines(t, logPath)
	assertAuditLine(t, logLines, "STAGE", cacheEntry.OriginalPath, cacheEntry.AllocatedBytes, cacheEntry.Category)
	assertAuditLine(t, logLines, "STAGE", hprofEntry.OriginalPath, hprofEntry.AllocatedBytes, hprofEntry.Category)

	// Restore the .hprof entry.
	restored, err := m.Restore(hprofEntry.ID)
	if err != nil {
		t.Fatalf("Restore(%s): %v", hprofEntry.ID, err)
	}
	if restored.Status != StatusRestored {
		t.Errorf("restored.Status = %q, want %q", restored.Status, StatusRestored)
	}
	gotPayload, err := os.ReadFile(hprofPath)
	if err != nil {
		t.Fatalf("read restored file %s: %v", hprofPath, err)
	}
	if !bytes.Equal(gotPayload, hprofPayload) {
		t.Errorf("restored file content mismatch")
	}
	if _, err := os.Lstat(hprofEntry.QuarantinedPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("quarantined path %s still exists after Restore", hprofEntry.QuarantinedPath)
	}

	// List() now has 1 entry.
	listed, err = m.List()
	if err != nil {
		t.Fatalf("List after Restore: %v", err)
	}
	if len(listed) != 1 || listed[0].ID != cacheEntry.ID {
		t.Fatalf("List after Restore = %+v, want only %s", listed, cacheEntry.ID)
	}

	logLines = readAuditLines(t, logPath)
	assertAuditLine(t, logLines, "RESTORE", hprofEntry.OriginalPath, hprofEntry.AllocatedBytes, hprofEntry.Category)

	// Purge remaining entry.
	batchDir := filepath.Dir(cacheEntry.QuarantinedPath)
	purged, err := m.Purge([]string{cacheEntry.ID})
	if err != nil {
		t.Fatalf("Purge(%s): %v", cacheEntry.ID, err)
	}
	if len(purged) != 1 || purged[0].Status != StatusPurged {
		t.Fatalf("Purge returned %+v, want 1 purged entry", purged)
	}
	if _, err := os.Lstat(cacheEntry.QuarantinedPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("quarantined cache dir still exists after Purge")
	}
	if _, err := os.Lstat(batchDir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("empty batch directory %s was not removed after Purge", batchDir)
	}

	listed, err = m.List()
	if err != nil {
		t.Fatalf("List after Purge: %v", err)
	}
	if len(listed) != 0 {
		t.Fatalf("List after Purge returned %d entries, want 0", len(listed))
	}

	logLines = readAuditLines(t, logPath)
	assertAuditLine(t, logLines, "PURGE", cacheEntry.OriginalPath, cacheEntry.AllocatedBytes, cacheEntry.Category)
}

func TestStageRefusesProtectedPaths(t *testing.T) {
	root := t.TempDir()
	homeDir := filepath.Join(root, "home")
	stateDir := filepath.Join(root, "state")

	// Protected repo directory containing .git.
	repoDir := filepath.Join(homeDir, "projects", "my-repo")
	if err := os.MkdirAll(filepath.Join(repoDir, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir repo .git: %v", err)
	}
	readmePath := filepath.Join(repoDir, "README.md")
	if err := os.WriteFile(readmePath, []byte("keep me"), 0o644); err != nil {
		t.Fatalf("write README: %v", err)
	}

	// Eligible target + symlink pointing to it.
	targetFile := filepath.Join(homeDir, "real.hprof")
	if err := os.WriteFile(targetFile, []byte("dump"), 0o644); err != nil {
		t.Fatalf("write targetFile: %v", err)
	}
	symlinkPath := filepath.Join(homeDir, "link.hprof")
	if err := os.Symlink(targetFile, symlinkPath); err != nil {
		t.Fatalf("create symlink: %v", err)
	}

	m := NewManager(stateDir, homeDir)

	if _, err := m.Stage([]string{repoDir}); !errors.Is(err, ErrNotEligible) {
		t.Fatalf("Stage(repoDir) err = %v, want ErrNotEligible", err)
	}
	if _, err := os.Stat(readmePath); err != nil {
		t.Errorf("repo README should remain untouched: %v", err)
	}

	if _, err := m.Stage([]string{symlinkPath}); !errors.Is(err, ErrNotEligible) {
		t.Fatalf("Stage(symlink) err = %v, want ErrNotEligible", err)
	}
	if _, err := os.Lstat(symlinkPath); err != nil {
		t.Errorf("symlink should remain untouched: %v", err)
	}
	if _, err := os.Stat(targetFile); err != nil {
		t.Errorf("symlink target should remain untouched: %v", err)
	}

	// Mixed batch: valid file + protected symlink must reject whole batch without moving valid file.
	if _, err := m.Stage([]string{targetFile, symlinkPath}); !errors.Is(err, ErrNotEligible) {
		t.Fatalf("Stage(mixed batch) err = %v, want ErrNotEligible", err)
	}
	if _, err := os.Stat(targetFile); err != nil {
		t.Errorf("valid file in rejected batch should remain untouched: %v", err)
	}

	listed, err := m.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(listed) != 0 {
		t.Errorf("List() = %d entries, want 0", len(listed))
	}
}

func TestRestoreRefusesToOverwriteExistingDestination(t *testing.T) {
	root := t.TempDir()
	homeDir := filepath.Join(root, "home")
	stateDir := filepath.Join(root, "state")

	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatalf("mkdir homeDir: %v", err)
	}
	origPath := filepath.Join(homeDir, "dump.hprof")
	origContent := []byte("original-heap-dump")
	if err := os.WriteFile(origPath, origContent, 0o644); err != nil {
		t.Fatalf("write origPath: %v", err)
	}

	m := NewManager(stateDir, homeDir)
	staged, err := m.Stage([]string{origPath})
	if err != nil {
		t.Fatalf("Stage: %v", err)
	}
	entry := staged[0]

	// Recreate a different file at OriginalPath.
	replacementContent := []byte("brand-new-file")
	if err := os.WriteFile(origPath, replacementContent, 0o644); err != nil {
		t.Fatalf("write replacement: %v", err)
	}

	_, err = m.Restore(entry.ID)
	if !errors.Is(err, ErrDestinationExists) {
		t.Fatalf("Restore err = %v, want ErrDestinationExists", err)
	}

	// Both files must remain intact with their respective contents.
	gotDest, err := os.ReadFile(origPath)
	if err != nil {
		t.Fatalf("read destination: %v", err)
	}
	if !bytes.Equal(gotDest, replacementContent) {
		t.Errorf("destination content changed: got %q, want %q", gotDest, replacementContent)
	}

	gotQuarantined, err := os.ReadFile(entry.QuarantinedPath)
	if err != nil {
		t.Fatalf("read quarantined file: %v", err)
	}
	if !bytes.Equal(gotQuarantined, origContent) {
		t.Errorf("quarantined content changed: got %q, want %q", gotQuarantined, origContent)
	}

	listed, err := m.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(listed) != 1 || listed[0].Status != StatusStaged {
		t.Errorf("entry should remain staged after collision, got %+v", listed)
	}
}

func TestListToleratesCorruptManifestAndMissingFileAndPurgeBlocksEscape(t *testing.T) {
	root := t.TempDir()
	homeDir := filepath.Join(root, "home")
	stateDir := filepath.Join(root, "state")

	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatalf("mkdir homeDir: %v", err)
	}
	f1 := filepath.Join(homeDir, "one.hprof")
	f2 := filepath.Join(homeDir, "two.hprof")
	if err := os.WriteFile(f1, []byte("file-one"), 0o644); err != nil {
		t.Fatalf("write f1: %v", err)
	}
	if err := os.WriteFile(f2, []byte("file-two"), 0o644); err != nil {
		t.Fatalf("write f2: %v", err)
	}

	m := NewManager(stateDir, homeDir)
	staged, err := m.Stage([]string{f1, f2})
	if err != nil {
		t.Fatalf("Stage: %v", err)
	}
	e1, e2 := staged[0], staged[1]

	// Manually delete e1's quarantined file so it becomes StatusMissing.
	if err := os.Remove(e1.QuarantinedPath); err != nil {
		t.Fatalf("remove e1 quarantined file: %v", err)
	}

	// Create external victim file outside QuarantineRoot.
	externalDir := filepath.Join(root, "external")
	if err := os.MkdirAll(externalDir, 0o755); err != nil {
		t.Fatalf("mkdir externalDir: %v", err)
	}
	victimPath := filepath.Join(externalDir, "precious.txt")
	victimContent := []byte("do-not-delete")
	if err := os.WriteFile(victimPath, victimContent, 0o644); err != nil {
		t.Fatalf("write victimPath: %v", err)
	}

	// Create symlink escapes inside QuarantineRoot:
	// 1) A symlink file inside a batch pointing directly at victimPath.
	symlinkFilePath := filepath.Join(m.QuarantineRoot(), e2.BatchID, "evil-link")
	if err := os.Symlink(victimPath, symlinkFilePath); err != nil {
		t.Fatalf("create symlink file: %v", err)
	}
	// 2) A symlinked batch directory pointing at externalDir.
	symlinkBatchDir := filepath.Join(m.QuarantineRoot(), "evil-batch")
	if err := os.Symlink(externalDir, symlinkBatchDir); err != nil {
		t.Fatalf("create symlink batch dir: %v", err)
	}

	// Append garbage JSONL + crafted escape entries directly to manifest.jsonl.
	manifestPath := filepath.Join(m.QuarantineRoot(), "manifest.jsonl")
	craftedEntries := []Entry{
		{
			ID:              "escape-direct",
			BatchID:         "crafted",
			OriginalPath:    filepath.Join(homeDir, "fake1.hprof"),
			QuarantinedPath: victimPath,
			Kind:            "file",
			Category:        "possible_dump",
			AllocatedBytes:  4096,
			StagedAt:        time.Now().Format(time.RFC3339),
			Status:          StatusStaged,
		},
		{
			ID:              "escape-dotdot",
			BatchID:         "crafted",
			OriginalPath:    filepath.Join(homeDir, "fake2.hprof"),
			QuarantinedPath: filepath.Join(m.QuarantineRoot(), "batch") + string(filepath.Separator) + ".." + string(filepath.Separator) + ".." + string(filepath.Separator) + ".." + string(filepath.Separator) + "external" + string(filepath.Separator) + "precious.txt",
			Kind:            "file",
			Category:        "possible_dump",
			AllocatedBytes:  4096,
			StagedAt:        time.Now().Format(time.RFC3339),
			Status:          StatusStaged,
		},
		{
			ID:              "escape-symlink-file",
			BatchID:         e2.BatchID,
			OriginalPath:    filepath.Join(homeDir, "fake3.hprof"),
			QuarantinedPath: symlinkFilePath,
			Kind:            "file",
			Category:        "possible_dump",
			AllocatedBytes:  4096,
			StagedAt:        time.Now().Format(time.RFC3339),
			Status:          StatusStaged,
		},
		{
			ID:              "escape-symlink-parent",
			BatchID:         "evil-batch",
			OriginalPath:    filepath.Join(homeDir, "fake4.hprof"),
			QuarantinedPath: filepath.Join(symlinkBatchDir, "precious.txt"),
			Kind:            "file",
			Category:        "possible_dump",
			AllocatedBytes:  4096,
			StagedAt:        time.Now().Format(time.RFC3339),
			Status:          StatusStaged,
		},
		{
			ID:              "escape-root-itself",
			BatchID:         "crafted",
			OriginalPath:    filepath.Join(homeDir, "fake5.hprof"),
			QuarantinedPath: m.QuarantineRoot(),
			Kind:            "directory",
			Category:        "cache_location",
			AllocatedBytes:  4096,
			StagedAt:        time.Now().Format(time.RFC3339),
			Status:          StatusStaged,
		},
		{
			ID:              "escape-manifest-file",
			BatchID:         "crafted",
			OriginalPath:    filepath.Join(homeDir, "fake6.hprof"),
			QuarantinedPath: m.ManifestPath(),
			Kind:            "file",
			Category:        "cache_location",
			AllocatedBytes:  4096,
			StagedAt:        time.Now().Format(time.RFC3339),
			Status:          StatusStaged,
		},
	}

	mf, err := os.OpenFile(manifestPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("open manifest: %v", err)
	}
	if _, err := mf.WriteString("{corrupted json line without closing brace\n\n"); err != nil {
		mf.Close()
		t.Fatalf("write corrupt line: %v", err)
	}
	for _, ce := range craftedEntries {
		line, err := json.Marshal(ce)
		if err != nil {
			mf.Close()
			t.Fatalf("marshal crafted entry: %v", err)
		}
		if _, err := mf.Write(append(line, '\n')); err != nil {
			mf.Close()
			t.Fatalf("write crafted entry: %v", err)
		}
	}
	mf.Close()

	// List() must succeed despite corrupted line and mark deleted e1 as StatusMissing.
	listed, err := m.List()
	if err != nil {
		t.Fatalf("List() returned error on corrupt manifest: %v", err)
	}
	statusByID := make(map[string]string, len(listed))
	for _, item := range listed {
		statusByID[item.ID] = item.Status
	}
	if statusByID[e1.ID] != StatusMissing {
		t.Errorf("deleted entry %s status = %q, want %q", e1.ID, statusByID[e1.ID], StatusMissing)
	}
	if statusByID[e2.ID] != StatusStaged {
		t.Errorf("present entry %s status = %q, want %q", e2.ID, statusByID[e2.ID], StatusStaged)
	}

	// Purge() must reject every escape attempt with ErrOutsideQuarantine and leave victim untouched.
	for _, ce := range craftedEntries {
		_, err := m.Purge([]string{ce.ID})
		if !errors.Is(err, ErrOutsideQuarantine) {
			t.Errorf("Purge(%s) err = %v, want ErrOutsideQuarantine", ce.ID, err)
		}
	}
	gotVictim, err := os.ReadFile(victimPath)
	if err != nil {
		t.Fatalf("external victim file damaged or deleted: %v", err)
	}
	if !bytes.Equal(gotVictim, victimContent) {
		t.Errorf("external victim content = %q, want %q", gotVictim, victimContent)
	}
	if _, err := os.Lstat(e2.QuarantinedPath); err != nil {
		t.Errorf("legitimate quarantined entry e2 should remain untouched: %v", err)
	}

	// Purging legitimately missing entry e1 should succeed and clear it from List().
	if _, err := m.Purge([]string{e1.ID}); err != nil {
		t.Fatalf("Purge(missing e1) returned error: %v", err)
	}
	listedAfter, err := m.List()
	if err != nil {
		t.Fatalf("List after purging missing entry: %v", err)
	}
	for _, item := range listedAfter {
		if item.ID == e1.ID {
			t.Errorf("purged missing entry %s still returned by List()", e1.ID)
		}
	}
}

func TestStageRejectsCrossDevice(t *testing.T) {
	root := t.TempDir()
	homeDir := filepath.Join(root, "home")
	stateDir := filepath.Join(root, "state")

	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatalf("mkdir homeDir: %v", err)
	}
	filePath := filepath.Join(homeDir, "cross.hprof")
	if err := os.WriteFile(filePath, []byte("payload"), 0o644); err != nil {
		t.Fatalf("write filePath: %v", err)
	}

	m := NewManager(stateDir, homeDir)
	m.devOf = func(path string, _ os.FileInfo) (uint64, bool) {
		if filepath.Clean(path) == filepath.Clean(m.QuarantineRoot()) {
			return 1, true
		}
		return 2, true
	}

	if _, err := m.Stage([]string{filePath}); !errors.Is(err, ErrCrossDevice) {
		t.Fatalf("Stage cross-device err = %v, want ErrCrossDevice", err)
	}
	if _, err := os.Stat(filePath); err != nil {
		t.Errorf("original file should remain untouched on cross-device rejection: %v", err)
	}
}

func TestRestoreRecreatesMissingParentDirectory(t *testing.T) {
	root := t.TempDir()
	homeDir := filepath.Join(root, "home")
	stateDir := filepath.Join(root, "state")

	nestedDir := filepath.Join(homeDir, ".cache", "deep", "pkg")
	if err := os.MkdirAll(nestedDir, 0o755); err != nil {
		t.Fatalf("mkdir nestedDir: %v", err)
	}
	payload := []byte("nested-cache-data")
	if err := os.WriteFile(filepath.Join(nestedDir, "data.bin"), payload, 0o644); err != nil {
		t.Fatalf("write data.bin: %v", err)
	}

	m := NewManager(stateDir, homeDir)
	staged, err := m.Stage([]string{nestedDir})
	if err != nil {
		t.Fatalf("Stage: %v", err)
	}
	// Remove parent dir before restoring.
	if err := os.RemoveAll(filepath.Join(homeDir, ".cache", "deep")); err != nil {
		t.Fatalf("remove parent: %v", err)
	}

	restored, err := m.Restore(staged[0].ID)
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if restored.Status != StatusRestored {
		t.Errorf("restored.Status = %q, want %q", restored.Status, StatusRestored)
	}
	got, err := os.ReadFile(filepath.Join(nestedDir, "data.bin"))
	if err != nil {
		t.Fatalf("read restored file: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Errorf("restored content mismatch: got %q, want %q", got, payload)
	}
}

func TestEmptyStateDirRejected(t *testing.T) {
	homeDir := t.TempDir()
	sampleFile := filepath.Join(homeDir, "dump.hprof")
	if err := os.WriteFile(sampleFile, []byte("payload"), 0o644); err != nil {
		t.Fatalf("write sampleFile: %v", err)
	}

	assertEmptyStateErr := func(op, stateDir string, err error) {
		t.Helper()
		if err == nil {
			t.Errorf("%s with stateDir=%q returned nil error, want error", op, stateDir)
			return
		}
		if errors.Is(err, ErrEntryNotFound) {
			t.Errorf("%s with stateDir=%q returned ErrEntryNotFound (%v), want empty state directory error", op, stateDir, err)
		}
		if !strings.Contains(err.Error(), "state directory") {
			t.Errorf("%s with stateDir=%q returned %q, want message mentioning state directory", op, stateDir, err.Error())
		}
	}

	for _, stateDir := range []string{"", "   "} {
		m := NewManager(stateDir, homeDir)

		_, err := m.Stage([]string{sampleFile})
		assertEmptyStateErr("Stage(non-empty)", stateDir, err)

		_, err = m.Stage(nil)
		assertEmptyStateErr("Stage(nil)", stateDir, err)

		_, err = m.List()
		assertEmptyStateErr("List()", stateDir, err)

		_, err = m.Restore("any-id")
		assertEmptyStateErr("Restore()", stateDir, err)

		_, err = m.Purge([]string{"any-id"})
		assertEmptyStateErr("Purge(non-empty)", stateDir, err)

		_, err = m.Purge(nil)
		assertEmptyStateErr("Purge(nil)", stateDir, err)
	}

	if _, err := os.Stat(sampleFile); err != nil {
		t.Errorf("sampleFile should remain untouched: %v", err)
	}
}

func TestRestoreAndPurgeUnknownEntry(t *testing.T) {
	root := t.TempDir()
	m := NewManager(filepath.Join(root, "state"), filepath.Join(root, "home"))

	if _, err := m.Restore("nonexistent"); !errors.Is(err, ErrEntryNotFound) {
		t.Fatalf("Restore(nonexistent) err = %v, want ErrEntryNotFound", err)
	}
	if _, err := m.Purge([]string{"nonexistent"}); !errors.Is(err, ErrEntryNotFound) {
		t.Fatalf("Purge(nonexistent) err = %v, want ErrEntryNotFound", err)
	}
}

func TestConcurrentStageAndListSafety(t *testing.T) {
	root := t.TempDir()
	homeDir := filepath.Join(root, "home")
	stateDir := filepath.Join(root, "state")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatalf("mkdir homeDir: %v", err)
	}

	const n = 8
	paths := make([]string, n)
	for i := 0; i < n; i++ {
		p := filepath.Join(homeDir, fmt.Sprintf("dump-%d.hprof", i))
		if err := os.WriteFile(p, []byte(fmt.Sprintf("dump-%d", i)), 0o644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
		paths[i] = p
	}

	m := NewManager(stateDir, homeDir)
	var wg sync.WaitGroup
	errCh := make(chan error, n*2)

	for i := 0; i < n; i++ {
		p := paths[i]
		wg.Add(2)
		go func() {
			defer wg.Done()
			if _, err := m.Stage([]string{p}); err != nil {
				errCh <- err
			}
		}()
		go func() {
			defer wg.Done()
			if _, err := m.List(); err != nil {
				errCh <- err
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent error: %v", err)
	}

	listed, err := m.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(listed) != n {
		t.Fatalf("List returned %d entries, want %d", len(listed), n)
	}
}

func TestRestoreRemovesEmptyBatchDirEvenOnAuditLogError(t *testing.T) {
	root := t.TempDir()
	homeDir := filepath.Join(root, "home")
	stateDir := filepath.Join(root, "state")

	origPath := filepath.Join(homeDir, "dump.hprof")
	payload := []byte("restore-batch-cleanup")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatalf("mkdir homeDir: %v", err)
	}
	if err := os.WriteFile(origPath, payload, 0o644); err != nil {
		t.Fatalf("write origPath: %v", err)
	}

	fixedTime := time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)
	m := NewManager(stateDir, homeDir)
	m.now = func() time.Time { return fixedTime }

	staged, err := m.Stage([]string{origPath})
	if err != nil {
		t.Fatalf("Stage: %v", err)
	}
	batchDir := filepath.Dir(staged[0].QuarantinedPath)

	// Replace today's audit log file with a directory so appendAuditLog fails deterministically.
	logPath := filepath.Join(stateDir, "cleanup-2026-12-14.log")
	if err := os.Remove(logPath); err != nil {
		t.Fatalf("remove audit log: %v", err)
	}
	if err := os.Mkdir(logPath, 0o755); err != nil {
		t.Fatalf("mkdir blocking audit log: %v", err)
	}

	restored, err := m.Restore(staged[0].ID)
	if err == nil {
		t.Fatalf("expected audit-log error from Restore, got nil")
	}
	if restored.Status != StatusRestored {
		t.Fatalf("restored.Status = %q, want %q", restored.Status, StatusRestored)
	}
	if got, readErr := os.ReadFile(origPath); readErr != nil || !bytes.Equal(got, payload) {
		t.Fatalf("restored file check failed: err=%v, got=%q", readErr, got)
	}
	if _, statErr := os.Lstat(batchDir); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("empty batch directory %s was left behind on audit-log error (err=%v)", batchDir, statErr)
	}
}

func TestStageRejectsLegacyHeapSweeperStateDir(t *testing.T) {
	root := t.TempDir()
	homeDir := filepath.Join(root, "home")
	stateDir := filepath.Join(homeDir, ".local", "state", "diskledger")
	legacyItem := filepath.Join(homeDir, ".local", "state", "heap-sweeper", "quarantine", "batch-1", "old.hprof")
	if err := os.MkdirAll(filepath.Dir(legacyItem), 0o755); err != nil {
		t.Fatalf("mkdir legacyItem parent: %v", err)
	}
	if err := os.WriteFile(legacyItem, []byte("legacy-quarantine-payload"), 0o644); err != nil {
		t.Fatalf("write legacyItem: %v", err)
	}

	m := NewManager(stateDir, homeDir)
	if _, err := m.Stage([]string{legacyItem}); !errors.Is(err, ErrNotEligible) {
		t.Fatalf("Stage(legacyItem) err = %v, want ErrNotEligible", err)
	}
	if _, err := os.Stat(legacyItem); err != nil {
		t.Errorf("legacy quarantine file should remain untouched: %v", err)
	}
}

func TestStageUsesInjectedLaunchctlLookupAdapter(t *testing.T) {
	root := t.TempDir()
	homeDir := filepath.Join(root, "home")
	stateDir := filepath.Join(root, "state")
	customOllama := filepath.Join(homeDir, "custom-ollama-models")
	modelBlob := filepath.Join(customOllama, "blobs", "sha256-abc")
	if err := os.MkdirAll(filepath.Dir(modelBlob), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(modelBlob, []byte("weights"), 0o644); err != nil {
		t.Fatal(err)
	}

	called := 0
	m := NewManager(stateDir, homeDir)
	m.SetLaunchctlLookup(func(_ context.Context, key string) string {
		if key == "OLLAMA_MODELS" {
			called++
			return customOllama
		}
		return ""
	})

	if _, err := m.Stage([]string{modelBlob}); !errors.Is(err, ErrNotEligible) {
		t.Fatalf("Stage(customOllama blob) err = %v, want ErrNotEligible", err)
	}
	if called != 1 {
		t.Fatalf("expected injected launchctl lookup called once, got %d", called)
	}
	if _, err := os.Stat(modelBlob); err != nil {
		t.Fatalf("protected Ollama model blob must remain untouched: %v", err)
	}
}

func TestStageBlocksXDGStateLegacyHeapSweeperDir(t *testing.T) {
	homeDir := t.TempDir()
	xdgState := filepath.Join(t.TempDir(), "xdg-state")
	t.Setenv("XDG_STATE_HOME", xdgState)

	stateDir := filepath.Join(xdgState, "diskledger")
	legacyDir := filepath.Join(xdgState, "heap-sweeper", "quarantine")
	legacyFile := filepath.Join(legacyDir, "artifact.hprof")
	if err := os.MkdirAll(legacyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyFile, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}

	m := NewManager(stateDir, homeDir)
	if _, err := m.Stage([]string{legacyFile}); !errors.Is(err, ErrNotEligible) {
		t.Fatalf("Stage(XDG_STATE_HOME/heap-sweeper file) err = %v, want ErrNotEligible", err)
	}
	if _, err := os.Stat(legacyFile); err != nil {
		t.Fatalf("legacy XDG state file must remain untouched: %v", err)
	}
}

func readAuditLines(t *testing.T, logPath string) []string {
	t.Helper()
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read audit log %s: %v", logPath, err)
	}
	raw := strings.Split(strings.TrimSpace(string(data)), "\n")
	out := make([]string, 0, len(raw))
	for _, line := range raw {
		if strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	return out
}

func assertAuditLine(t *testing.T, lines []string, action, origPath string, bytes int64, category string) {
	t.Helper()
	suffix := fmt.Sprintf(" %s %s %d %s", action, origPath, bytes, category)
	for _, line := range lines {
		if strings.HasSuffix(line, suffix) {
			ts := strings.TrimSuffix(line, suffix)
			if _, err := time.Parse(time.RFC3339, ts); err == nil {
				return
			}
		}
	}
	t.Errorf("audit log missing line matching '<RFC3339>%s'; got lines:\n%s", suffix, strings.Join(lines, "\n"))
}
