package bridge

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/envolvosystems/heap-sweeper/internal/config"
	"github.com/envolvosystems/heap-sweeper/internal/policy"
	"github.com/envolvosystems/heap-sweeper/internal/quarantine"
	"github.com/envolvosystems/heap-sweeper/internal/scanner"
)

// TestEndToEndControlledLifecycle exercises the complete safe workflow inside an
// isolated t.TempDir():
// overview scan -> drill-down (InspectRoot) -> stage to quarantine ->
// verify files moved & ListQuarantine -> restore -> verify byte-identical contents ->
// re-stage -> purge -> verify disk removal + cleanup-YYYY-MM-DD.log audit entries.
func TestEndToEndControlledLifecycle(t *testing.T) {
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	stateDir := filepath.Join(tmp, "state")
	cfgPath := filepath.Join(tmp, "config.conf")

	cacheRoot := filepath.Join(homeDir, ".cache")
	downloadsRoot := filepath.Join(homeDir, "Downloads")

	// Fixture 1: large standalone file (> 1 MiB) with deterministic non-trivial bytes.
	largeFile := filepath.Join(cacheRoot, "stale-artifact.bin")
	largePayload := deterministicBytes(1024*1024+4096, 0x37)
	writeExactBytes(t, largeFile, largePayload)

	// Fixture 2: eligible cache subdirectory containing a nested file with distinct bytes.
	cacheSubdir := filepath.Join(cacheRoot, "build-cache")
	nestedFile := filepath.Join(cacheSubdir, "sub", "object.dat")
	nestedPayload := deterministicBytes(16384, 0x91)
	writeExactBytes(t, nestedFile, nestedPayload)

	// Fixture 3: protected top-level Downloads area so overview covers multiple roots.
	downloadSample := filepath.Join(downloadsRoot, "notes.txt")
	writeExactBytes(t, downloadSample, []byte("keep-my-downloads"))

	em := newFakeEmitter()
	app := NewAppWithOptions(Options{
		HomeDir:      homeDir,
		StateDir:     stateDir,
		ConfigPath:   cfgPath,
		SettingsPath: filepath.Join(tmp, "settings.json"),
		VolumePath:   tmp,
		Emitter:      em,
		DefaultRootsFn: func(string) []string {
			return []string{cacheRoot, downloadsRoot}
		},
	})
	app.Startup(context.Background())
	defer app.Shutdown(context.Background())

	s := config.DefaultSettings(homeDir)
	s.Presets.HprofDumps = false
	s.OverviewDepth = 0
	if _, err := app.SaveSettings(s); err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}

	// 1. Full scan across controlled preset roots.
	if err := app.StartFullScan(); err != nil {
		t.Fatalf("StartFullScan failed: %v", err)
	}
	overviewDone := em.waitForDone(t, 5*time.Second)
	if overviewDone.Mode != "full" || overviewDone.Cancelled || overviewDone.Error != "" {
		t.Fatalf("unexpected full scan:done: %+v", overviewDone)
	}
	if overviewDone.Count != 2 {
		t.Fatalf("expected overview count=2, got %d", overviewDone.Count)
	}

	overviewObs := collectObservations(t, em.snapshot())
	cacheObs, ok := overviewObs[cacheRoot]
	if !ok {
		t.Fatalf("overview missing observation for %s", cacheRoot)
	}
	if cacheObs.Status != scanner.StatusComplete || cacheObs.AllocatedBytes == nil || *cacheObs.AllocatedBytes <= 0 {
		t.Fatalf("expected complete positive measurement for %s, got %+v", cacheRoot, cacheObs)
	}
	if _, ok := overviewObs[downloadsRoot]; !ok {
		t.Fatalf("overview missing observation for %s", downloadsRoot)
	}

	// 2. Drill-down via InspectRoot (includeFiles=true, minFileMiB=1).
	em.reset()
	if err := app.InspectRoot(cacheRoot, true, 1, 15); err != nil {
		t.Fatalf("InspectRoot failed: %v", err)
	}
	inspectDone := em.waitForDone(t, 5*time.Second)
	if inspectDone.Mode != "inspect" || inspectDone.Root != cacheRoot || inspectDone.Cancelled || inspectDone.Error != "" {
		t.Fatalf("unexpected inspect scan:done: %+v", inspectDone)
	}

	inspectObs := collectObservations(t, em.snapshot())
	subObs, ok := inspectObs[cacheSubdir]
	if !ok {
		t.Fatalf("InspectRoot missing child directory observation for %s", cacheSubdir)
	}
	if subObs.Status != scanner.StatusComplete || !subObs.Eligible || subObs.ActionMode != policy.ModeQuarantine {
		t.Fatalf("expected eligible quarantine dir observation for %s, got %+v", cacheSubdir, subObs)
	}
	fileObs, ok := inspectObs[largeFile]
	if !ok {
		t.Fatalf("InspectRoot missing large file observation for %s", largeFile)
	}
	if fileObs.Status != scanner.StatusComplete || !fileObs.Eligible || fileObs.ActionMode != policy.ModeQuarantine {
		t.Fatalf("expected eligible quarantine file observation for %s, got %+v", largeFile, fileObs)
	}

	// 3. Stage both discovered items to quarantine.
	em.reset()
	staged, err := app.StageToQuarantine([]string{largeFile, cacheSubdir})
	if err != nil {
		t.Fatalf("StageToQuarantine failed: %v", err)
	}
	if len(staged) != 2 {
		t.Fatalf("expected 2 staged entries, got %d", len(staged))
	}

	stagedByOrig := make(map[string]quarantine.Entry, len(staged))
	for _, entry := range staged {
		if entry.Status != quarantine.StatusStaged {
			t.Fatalf("expected entry %s status=%s, got %s", entry.ID, quarantine.StatusStaged, entry.Status)
		}
		if _, err := os.Lstat(entry.OriginalPath); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected original path %s moved away, got err=%v", entry.OriginalPath, err)
		}
		if _, err := os.Lstat(entry.QuarantinedPath); err != nil {
			t.Fatalf("expected quarantined path %s to exist, got err=%v", entry.QuarantinedPath, err)
		}
		stagedByOrig[entry.OriginalPath] = entry
	}

	listedAfterStage, err := app.ListQuarantine()
	if err != nil {
		t.Fatalf("ListQuarantine after stage failed: %v", err)
	}
	if len(listedAfterStage) != 2 {
		t.Fatalf("expected 2 entries in ListQuarantine after stage, got %d", len(listedAfterStage))
	}
	assertLastQuarantineEventCount(t, em.snapshot(), 2)

	// 4. Restore both entries and verify byte-identical contents at original paths.
	em.reset()
	for _, orig := range []string{largeFile, cacheSubdir} {
		entry := stagedByOrig[orig]
		restored, err := app.RestoreFromQuarantine(entry.ID)
		if err != nil {
			t.Fatalf("RestoreFromQuarantine(%s) failed: %v", entry.ID, err)
		}
		if restored.Status != quarantine.StatusRestored {
			t.Fatalf("expected restored status for %s, got %s", entry.ID, restored.Status)
		}
		if _, err := os.Lstat(entry.QuarantinedPath); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected quarantined path %s removed after restore, got err=%v", entry.QuarantinedPath, err)
		}
	}

	gotLarge, err := os.ReadFile(largeFile)
	if err != nil {
		t.Fatalf("read restored largeFile: %v", err)
	}
	if !bytes.Equal(gotLarge, largePayload) {
		t.Fatalf("restored largeFile bytes differ from original (len got=%d want=%d)", len(gotLarge), len(largePayload))
	}

	gotNested, err := os.ReadFile(nestedFile)
	if err != nil {
		t.Fatalf("read restored nestedFile: %v", err)
	}
	if !bytes.Equal(gotNested, nestedPayload) {
		t.Fatalf("restored nestedFile bytes differ from original (len got=%d want=%d)", len(gotNested), len(nestedPayload))
	}

	listedAfterRestore, err := app.ListQuarantine()
	if err != nil {
		t.Fatalf("ListQuarantine after restore failed: %v", err)
	}
	if len(listedAfterRestore) != 0 {
		t.Fatalf("expected 0 active quarantine entries after restore, got %d", len(listedAfterRestore))
	}
	assertLastQuarantineEventCount(t, em.snapshot(), 0)

	// 5. Re-stage both items and permanently purge them.
	restaged, err := app.StageToQuarantine([]string{largeFile, cacheSubdir})
	if err != nil {
		t.Fatalf("re-stage failed: %v", err)
	}
	if len(restaged) != 2 {
		t.Fatalf("expected 2 re-staged entries, got %d", len(restaged))
	}

	purgeIDs := []string{restaged[0].ID, restaged[1].ID}
	em.reset()
	purged, err := app.PurgeQuarantine(purgeIDs)
	if err != nil {
		t.Fatalf("PurgeQuarantine failed: %v", err)
	}
	if len(purged) != 2 {
		t.Fatalf("expected 2 purged entries, got %d", len(purged))
	}
	for _, entry := range purged {
		if entry.Status != quarantine.StatusPurged {
			t.Fatalf("expected purged status for %s, got %s", entry.ID, entry.Status)
		}
		if _, err := os.Lstat(entry.OriginalPath); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected original path %s absent after purge, got err=%v", entry.OriginalPath, err)
		}
		if _, err := os.Lstat(entry.QuarantinedPath); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected quarantined path %s deleted after purge, got err=%v", entry.QuarantinedPath, err)
		}
		batchDir := filepath.Dir(entry.QuarantinedPath)
		if _, err := os.Lstat(batchDir); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected empty batch dir %s cleaned up after purge, got err=%v", batchDir, err)
		}
	}

	listedAfterPurge, err := app.ListQuarantine()
	if err != nil {
		t.Fatalf("ListQuarantine after purge failed: %v", err)
	}
	if len(listedAfterPurge) != 0 {
		t.Fatalf("expected 0 active quarantine entries after purge, got %d", len(listedAfterPurge))
	}
	assertLastQuarantineEventCount(t, em.snapshot(), 0)

	// Untouched protected fixture must still be intact.
	if got, err := os.ReadFile(downloadSample); err != nil || string(got) != "keep-my-downloads" {
		t.Fatalf("expected untouched protected sample intact, got %q err=%v", string(got), err)
	}

	// 6. Verify daily audit log cleanup-YYYY-MM-DD.log contains STAGE, RESTORE, and PURGE entries.
	logMatches, err := filepath.Glob(filepath.Join(stateDir, "cleanup-*.log"))
	if err != nil {
		t.Fatalf("glob audit logs: %v", err)
	}
	if len(logMatches) == 0 {
		t.Fatalf("expected cleanup-YYYY-MM-DD.log in %s, found none", stateDir)
	}

	datePattern := regexp.MustCompile(`^cleanup-\d{4}-\d{2}-\d{2}\.log$`)
	var allLines []string
	for _, logFile := range logMatches {
		base := filepath.Base(logFile)
		if !datePattern.MatchString(base) {
			t.Fatalf("audit log filename %q does not match cleanup-YYYY-MM-DD.log", base)
		}
		raw, err := os.ReadFile(logFile)
		if err != nil {
			t.Fatalf("read audit log %s: %v", logFile, err)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			if strings.TrimSpace(line) != "" {
				allLines = append(allLines, line)
			}
		}
	}

	counts := map[string]map[string]int{
		"STAGE":   {},
		"RESTORE": {},
		"PURGE":   {},
	}
	for _, line := range allLines {
		ts, rest, ok := strings.Cut(line, " ")
		if !ok {
			t.Fatalf("malformed audit log line: %q", line)
		}
		if _, err := time.Parse(time.RFC3339, ts); err != nil {
			t.Fatalf("invalid RFC3339 timestamp in audit line %q: %v", line, err)
		}
		action, remainder, ok := strings.Cut(rest, " ")
		if !ok {
			t.Fatalf("malformed audit log line (missing action): %q", line)
		}
		// Line tail is "<path> <allocatedBytes> <category>" (category is single token without spaces).
		lastSpace := strings.LastIndex(remainder, " ")
		if lastSpace <= 0 {
			t.Fatalf("malformed audit log line (missing category): %q", line)
		}
		beforeCat := remainder[:lastSpace]
		bytesSpace := strings.LastIndex(beforeCat, " ")
		if bytesSpace <= 0 {
			t.Fatalf("malformed audit log line (missing bytes): %q", line)
		}
		loggedPath := beforeCat[:bytesSpace]
		if byPath, ok := counts[action]; ok {
			byPath[loggedPath]++
		}
	}

	for _, target := range []string{largeFile, cacheSubdir} {
		if got := counts["STAGE"][target]; got != 2 {
			t.Fatalf("expected 2 STAGE audit lines for %s (initial + re-stage), got %d\nlog:\n%s",
				target, got, strings.Join(allLines, "\n"))
		}
		if got := counts["RESTORE"][target]; got != 1 {
			t.Fatalf("expected 1 RESTORE audit line for %s, got %d\nlog:\n%s",
				target, got, strings.Join(allLines, "\n"))
		}
		if got := counts["PURGE"][target]; got != 1 {
			t.Fatalf("expected 1 PURGE audit line for %s, got %d\nlog:\n%s",
				target, got, strings.Join(allLines, "\n"))
		}
	}
}

func deterministicBytes(size int, seed byte) []byte {
	buf := make([]byte, size)
	x := seed
	for i := range buf {
		x = x*31 + byte(i) + 17
		buf[i] = x
	}
	return buf
}

func writeExactBytes(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func collectObservations(t *testing.T, events []recordedEvent) map[string]scanner.Observation {
	t.Helper()
	out := make(map[string]scanner.Observation)
	for _, ev := range events {
		if ev.name != EventScanObservation {
			continue
		}
		obs, ok := ev.data.(scanner.Observation)
		if !ok {
			t.Fatalf("expected scanner.Observation payload, got %T", ev.data)
		}
		out[obs.Path] = obs
	}
	return out
}

func assertLastQuarantineEventCount(t *testing.T, events []recordedEvent, want int) {
	t.Helper()
	var (
		found   bool
		entries []quarantine.Entry
	)
	for _, ev := range events {
		if ev.name == EventQuarantineUpdated {
			got, ok := ev.data.([]quarantine.Entry)
			if !ok {
				t.Fatalf("expected []quarantine.Entry payload, got %T", ev.data)
			}
			entries = got
			found = true
		}
	}
	if !found {
		t.Fatalf("expected %q event to be emitted", EventQuarantineUpdated)
	}
	if len(entries) != want {
		t.Fatalf("expected %q with %d entries, got %d", EventQuarantineUpdated, want, len(entries))
	}
}
