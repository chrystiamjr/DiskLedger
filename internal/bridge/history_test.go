package bridge

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/envolvosystems/heap-sweeper/internal/config"
	"github.com/envolvosystems/heap-sweeper/internal/report"
)

func TestApp_ScanHistory_AutoSavesAndComparesBeforeVsAfter(t *testing.T) {
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	stateDir := filepath.Join(tmp, "state")
	settingsPath := filepath.Join(tmp, "settings.json")
	cacheDir := filepath.Join(homeDir, "Library", "Caches", "demo")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	payloadFile := filepath.Join(cacheDir, "big.bin")
	if err := os.WriteFile(payloadFile, make([]byte, 128*1024), 0o644); err != nil {
		t.Fatal(err)
	}

	emitter := newFakeEmitter()
	app := NewAppWithOptions(Options{
		HomeDir:      homeDir,
		StateDir:     stateDir,
		SettingsPath: settingsPath,
		VolumePath:   homeDir,
		Emitter:      emitter,
		DefaultRootsFn: func(h string) []string {
			return []string{filepath.Join(h, "Library", "Caches")}
		},
	})
	app.Startup(context.Background())
	defer app.Shutdown(context.Background())

	// Startup / initial ListScanHistory must be read-only (no history dir created).
	initial, err := app.ListScanHistory()
	if err != nil {
		t.Fatalf("ListScanHistory initial failed: %v", err)
	}
	if len(initial) != 0 {
		t.Fatalf("expected 0 initial history entries, got %d", len(initial))
	}
	if _, err := os.Lstat(filepath.Join(stateDir, "history")); !os.IsNotExist(err) {
		t.Fatalf("ListScanHistory must not create history dir before scan, err=%v", err)
	}

	// Disable dump scan so full scan focuses on the test cache root quickly.
	s := config.DefaultSettings(homeDir)
	s.Presets.HprofDumps = false
	s.OverviewDepth = 0
	if _, err := app.SaveSettings(s); err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}

	// Scan 1 (Before).
	if err := app.StartFullScan(); err != nil {
		t.Fatalf("StartFullScan #1 failed: %v", err)
	}
	waitForEventCount(t, emitter, EventScanDone, 1, 5*time.Second)

	afterFirst, err := app.ListScanHistory()
	if err != nil {
		t.Fatalf("ListScanHistory after scan #1 failed: %v", err)
	}
	if len(afterFirst) != 1 {
		t.Fatalf("expected 1 history entry after scan #1, got %d", len(afterFirst))
	}

	// Verify saved JSON on disk does not leak unredacted homeDir.
	savedPath := filepath.Join(stateDir, "history", afterFirst[0].ID+".json")
	raw, err := os.ReadFile(savedPath)
	if err != nil {
		t.Fatalf("read saved snapshot: %v", err)
	}
	if strings.Contains(string(raw), homeDir) {
		t.Fatalf("saved history JSON leaked homeDir %q", homeDir)
	}

	// Clean up file (simulate Quarantine / guided cleanup) before Scan 2.
	if err := os.Remove(payloadFile); err != nil {
		t.Fatal(err)
	}
	time.Sleep(15 * time.Millisecond)

	// Scan 2 (After).
	if err := app.StartFullScan(); err != nil {
		t.Fatalf("StartFullScan #2 failed: %v", err)
	}
	waitForEventCount(t, emitter, EventScanDone, 2, 5*time.Second)

	entries, err := app.ListScanHistory()
	if err != nil {
		t.Fatalf("ListScanHistory after scan #2 failed: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 history entries after scan #2, got %d", len(entries))
	}

	beforeID := entries[1].ID
	afterID := entries[0].ID
	diff, err := app.CompareScans(beforeID, afterID)
	if err != nil {
		t.Fatalf("CompareScans failed: %v", err)
	}
	if diff.Before.ID != beforeID || diff.After.ID != afterID {
		t.Fatalf("unexpected diff before/after IDs: %+v", diff)
	}
	if diff.ShrankCount < 1 || diff.MeasuredDelta >= 0 {
		t.Fatalf("expected cache dir to shrink with negative MeasuredDelta, got ShrankCount=%d MeasuredDelta=%d items=%+v",
			diff.ShrankCount, diff.MeasuredDelta, diff.Items)
	}

	var foundCache bool
	for _, item := range diff.Items {
		if item.Path == "~/Library/Caches" {
			foundCache = true
			if item.Status != report.DiffStatusShrank || item.DeltaBytes >= 0 {
				t.Fatalf("expected ~/Library/Caches to shrink, got %+v", item)
			}
		}
	}
	if !foundCache {
		t.Fatalf("expected ~/Library/Caches in diff items, got %+v", diff.Items)
	}
}

func TestApp_CompareScans_ErrorsWhenInvalidOrUnconfigured(t *testing.T) {
	tmp := t.TempDir()
	app := NewAppWithOptions(Options{
		HomeDir:  tmp,
		StateDir: filepath.Join(tmp, "state"),
		Emitter:  newFakeEmitter(),
	})

	if _, err := app.CompareScans("missing-before", "missing-after"); err == nil {
		t.Fatalf("expected CompareScans to fail for missing snapshot IDs")
	}

	// Unconfigured history store path.
	app.history = nil
	entries, err := app.ListScanHistory()
	if err != nil || len(entries) != 0 {
		t.Fatalf("expected empty list when history is nil, got (%v, %v)", entries, err)
	}
	if _, err := app.CompareScans("a", "b"); err == nil {
		t.Fatalf("expected CompareScans error when history is nil")
	}
}

func waitForEventCount(t *testing.T, em *fakeEmitter, event string, want int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		em.mu.Lock()
		count := 0
		for _, ev := range em.events {
			if ev.name == event {
				count++
			}
		}
		em.mu.Unlock()
		if count >= want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d %q events", want, event)
}
