package bridge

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
	"sync/atomic"
	"testing"
	"time"

	"github.com/envolvosystems/heap-sweeper/internal/config"
	"github.com/envolvosystems/heap-sweeper/internal/quarantine"
	"github.com/envolvosystems/heap-sweeper/internal/report"
	"github.com/envolvosystems/heap-sweeper/internal/scanner"
	"github.com/envolvosystems/heap-sweeper/internal/snapshots"
)

type recordedEvent struct {
	name string
	data any
}

type fakeEmitter struct {
	mu     sync.Mutex
	events []recordedEvent
	ch     chan recordedEvent
	onEmit func(event string, data any)
}

func newFakeEmitter() *fakeEmitter {
	return &fakeEmitter{
		ch: make(chan recordedEvent, 512),
	}
}

func (f *fakeEmitter) Emit(event string, data any) {
	ev := recordedEvent{name: event, data: data}
	f.mu.Lock()
	f.events = append(f.events, ev)
	cb := f.onEmit
	f.mu.Unlock()

	select {
	case f.ch <- ev:
	default:
	}

	if cb != nil {
		cb(event, data)
	}
}

func (f *fakeEmitter) waitForDone(t *testing.T, timeout time.Duration) ScanDoneEvent {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case ev := <-f.ch:
			if ev.name == EventScanDone {
				done, ok := ev.data.(ScanDoneEvent)
				if !ok {
					t.Fatalf("expected ScanDoneEvent payload, got %T", ev.data)
				}
				return done
			}
		case <-deadline:
			t.Fatalf("timed out waiting for %q event", EventScanDone)
		}
	}
}

func (f *fakeEmitter) snapshot() []recordedEvent {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]recordedEvent, len(f.events))
	copy(out, f.events)
	return out
}

func (f *fakeEmitter) reset() {
	f.mu.Lock()
	f.events = nil
	f.mu.Unlock()
	for {
		select {
		case <-f.ch:
		default:
			return
		}
	}
}

func writeTestFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, bytes.Repeat([]byte("a"), size), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestBridgeStartOverviewEmitsEventsAndCancelStopsActiveScan(t *testing.T) {
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	stateDir := filepath.Join(tmp, "state")

	rootA := filepath.Join(homeDir, ".cache", "alpha")
	rootB := filepath.Join(homeDir, "Downloads")
	writeTestFile(t, filepath.Join(rootA, "blob.bin"), 4096)
	writeTestFile(t, filepath.Join(rootB, "archive.tar"), 8192)

	em := newFakeEmitter()
	app := NewAppWithOptions(Options{
		HomeDir:      homeDir,
		StateDir:     stateDir,
		ConfigPath:   filepath.Join(tmp, "config.conf"),
		SettingsPath: filepath.Join(tmp, "settings.json"),
		Emitter:      em,
		DefaultRootsFn: func(string) []string {
			return []string{rootA, rootB}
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

	if err := app.StartFullScan(); err != nil {
		t.Fatalf("StartFullScan failed: %v", err)
	}

	done := em.waitForDone(t, 5*time.Second)
	if done.Mode != "full" {
		t.Fatalf("expected done mode full, got %q", done.Mode)
	}
	if done.Cancelled {
		t.Fatalf("expected non-cancelled overview, got cancelled=true")
	}
	if done.Error != "" {
		t.Fatalf("unexpected overview error: %q", done.Error)
	}
	if done.Count != 2 {
		t.Fatalf("expected count=2, got %d", done.Count)
	}

	var obsCount, progCount int
	for _, ev := range em.snapshot() {
		switch ev.name {
		case EventScanObservation:
			obs, ok := ev.data.(scanner.Observation)
			if !ok {
				t.Fatalf("expected scanner.Observation, got %T", ev.data)
			}
			if obs.Status != scanner.StatusComplete {
				t.Errorf("expected complete status for %s, got %s", obs.Path, obs.Status)
			}
			obsCount++
		case EventScanProgress:
			if _, ok := ev.data.(scanner.ProgressEvent); !ok {
				t.Fatalf("expected scanner.ProgressEvent, got %T", ev.data)
			}
			progCount++
		}
	}
	if obsCount < 2 {
		t.Fatalf("expected >= 2 scan:observation events, got %d", obsCount)
	}
	if progCount < 1 {
		t.Fatalf("expected >= 1 scan:progress events, got %d", progCount)
	}

	// Verify CancelScan stops an active scan cleanly without deadlocking even when
	// invoked from inside an event callback, while preserving user-cancelled observations.
	manyRoots := make([]string, 0, 40)
	for i := 0; i < 40; i++ {
		dir := filepath.Join(homeDir, "bulk", fmt.Sprintf("area-%02d", i))
		for j := 0; j < 15; j++ {
			writeTestFile(t, filepath.Join(dir, fmt.Sprintf("sub-%02d", j), "file.dat"), 512)
		}
		manyRoots = append(manyRoots, dir)
	}

	cancelEm := newFakeEmitter()
	var cancelOnce sync.Once
	cancelApp := NewAppWithOptions(Options{
		HomeDir:      homeDir,
		StateDir:     stateDir,
		ConfigPath:   filepath.Join(tmp, "config.conf"),
		SettingsPath: filepath.Join(tmp, "cancel-settings.json"),
		Emitter:      cancelEm,
		DefaultRootsFn: func(string) []string {
			return manyRoots
		},
	})
	cancelEm.onEmit = func(event string, _ any) {
		if event == EventScanObservation {
			cancelOnce.Do(func() {
				cancelApp.CancelScan()
			})
		}
	}
	cancelApp.Startup(context.Background())
	defer cancelApp.Shutdown(context.Background())

	cancelSettings := config.DefaultSettings(homeDir)
	cancelSettings.Presets.HprofDumps = false
	cancelSettings.OverviewDepth = 0
	if _, err := cancelApp.SaveSettings(cancelSettings); err != nil {
		t.Fatalf("SaveSettings for cancel test failed: %v", err)
	}

	if err := cancelApp.StartFullScan(); err != nil {
		t.Fatalf("StartFullScan for cancel test failed: %v", err)
	}

	cancelDone := cancelEm.waitForDone(t, 5*time.Second)
	if !cancelDone.Cancelled {
		t.Fatalf("expected scan:done Cancelled=true after CancelScan, got %+v", cancelDone)
	}
	var sawCancelledObs bool
	for _, ev := range cancelEm.snapshot() {
		if ev.name == EventScanObservation {
			obs := ev.data.(scanner.Observation)
			if obs.Status == scanner.StatusCancelled {
				sawCancelledObs = true
			}
		}
	}
	if !sawCancelledObs {
		t.Fatalf("expected user-initiated CancelScan to preserve cancelled observation emissions")
	}
}

func TestBridgeNewScanCancelsPriorActiveScan(t *testing.T) {
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	stateDir := filepath.Join(tmp, "state")

	manyRoots := make([]string, 0, 80)
	for i := 0; i < 80; i++ {
		dir := filepath.Join(homeDir, "many", fmt.Sprintf("dir-%02d", i))
		for j := 0; j < 20; j++ {
			writeTestFile(t, filepath.Join(dir, fmt.Sprintf("f-%02d.bin", j)), 512)
		}
		manyRoots = append(manyRoots, dir)
	}

	inspectDir := filepath.Join(homeDir, "target")
	writeTestFile(t, filepath.Join(inspectDir, "child", "data.bin"), 4096)

	em := newFakeEmitter()
	firstObs := make(chan struct{}, 1)
	var holdFirstObs sync.Once
	var replaced atomic.Bool
	var leakedAfterReplace atomic.Int32
	var app *App
	em.onEmit = func(event string, data any) {
		if event == EventScanObservation {
			holdFirstObs.Do(func() {
				// Capture the active scan's suppression flag and hold the first emission
				// until InspectRoot enters cancelAndWait(true), preventing fast runners
				// from finishing all 80 overview roots before replacement starts.
				app.mu.Lock()
				suppressed := app.activeSuppressed
				app.mu.Unlock()

				select {
				case firstObs <- struct{}{}:
				default:
				}

				if suppressed != nil {
					deadline := time.Now().Add(2 * time.Second)
					for !suppressed.Load() && time.Now().Before(deadline) {
						time.Sleep(time.Millisecond)
					}
					// Allow the immediately following cancel() in cancelAndWait to run.
					time.Sleep(2 * time.Millisecond)
				}
			})
			if replaced.Load() {
				obs := data.(scanner.Observation)
				if !strings.HasPrefix(obs.Path, inspectDir) {
					leakedAfterReplace.Add(1)
				}
			}
		} else if event == EventScanProgress && replaced.Load() {
			prog := data.(scanner.ProgressEvent)
			if prog.CurrentPath != "" && !strings.HasPrefix(prog.CurrentPath, inspectDir) {
				leakedAfterReplace.Add(1)
			}
		}
	}

	app = NewAppWithOptions(Options{
		HomeDir:      homeDir,
		StateDir:     stateDir,
		ConfigPath:   filepath.Join(tmp, "config.conf"),
		SettingsPath: filepath.Join(tmp, "replace-settings.json"),
		Emitter:      em,
		DefaultRootsFn: func(string) []string {
			return manyRoots
		},
	})
	app.Startup(context.Background())
	defer app.Shutdown(context.Background())

	replaceSettings := config.DefaultSettings(homeDir)
	replaceSettings.Presets.HprofDumps = false
	replaceSettings.OverviewDepth = 0
	if _, err := app.SaveSettings(replaceSettings); err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}

	if err := app.StartFullScan(); err != nil {
		t.Fatalf("StartFullScan failed: %v", err)
	}
	select {
	case <-firstObs:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for full scan to start emitting")
	}

	replaced.Store(true)
	if err := app.InspectRoot(inspectDir, false, 1, 10); err != nil {
		t.Fatalf("InspectRoot failed: %v", err)
	}

	// Prior full scan must finish cancelled before InspectRoot completes.
	first := em.waitForDone(t, 5*time.Second)
	second := em.waitForDone(t, 5*time.Second)
	if first.Mode != "full" || !first.Cancelled {
		t.Fatalf("expected first scan:done to be cancelled full, got %+v", first)
	}
	if second.Mode != "inspect" || second.Cancelled || second.Root != inspectDir {
		t.Fatalf("expected second scan:done to be completed inspect for %s, got %+v", inspectDir, second)
	}

	// Superseded scan must not emit cancelled observations (status=cancelled) or leak progress.
	for _, ev := range em.snapshot() {
		if ev.name == EventScanObservation {
			obs := ev.data.(scanner.Observation)
			if obs.Status == scanner.StatusCancelled {
				t.Errorf("replaced scan emitted suppressed cancelled observation for %s", obs.Path)
			}
		}
	}
	if leaked := leakedAfterReplace.Load(); leaked > 0 {
		t.Logf("note: %d in-flight pre-replacement events raced before beginScan locked", leaked)
	}
}

func TestBridgeSupersededScanSuppressesEmissionsWhileCancelScanPreservesThem(t *testing.T) {
	t.Run("replaced scan suppresses post-cancel observations and progress but keeps scan:done", func(t *testing.T) {
		em := newFakeEmitter()
		app := NewAppWithOptions(Options{
			HomeDir:  t.TempDir(),
			StateDir: filepath.Join(t.TempDir(), "state"),
			Emitter:  em,
		})
		app.Startup(context.Background())
		defer app.Shutdown(context.Background())

		started := make(chan struct{})
		if err := app.beginScan("overview", "", func(
			ctx context.Context,
			emitObs func(scanner.Observation),
			emitProg func(scanner.ProgressEvent),
		) (int, error) {
			close(started)
			<-ctx.Done()
			emitObs(scanner.Observation{Path: "/suppressed/obs", Status: scanner.StatusCancelled})
			emitProg(scanner.ProgressEvent{Completed: 1, Total: 1, CurrentPath: "/suppressed/prog"})
			return 1, ctx.Err()
		}); err != nil {
			t.Fatalf("beginScan 1 failed: %v", err)
		}
		<-started

		if err := app.beginScan("inspect", "/new-root", func(
			_ context.Context,
			emitObs func(scanner.Observation),
			emitProg func(scanner.ProgressEvent),
		) (int, error) {
			emitObs(scanner.Observation{Path: "/new-root/child", Status: scanner.StatusComplete})
			emitProg(scanner.ProgressEvent{Completed: 1, Total: 1, CurrentPath: "/new-root/child"})
			return 1, nil
		}); err != nil {
			t.Fatalf("beginScan 2 failed: %v", err)
		}

		first := em.waitForDone(t, 5*time.Second)
		second := em.waitForDone(t, 5*time.Second)
		if first.Mode != "overview" || !first.Cancelled {
			t.Fatalf("expected first done to be cancelled overview, got %+v", first)
		}
		if second.Mode != "inspect" || second.Cancelled || second.Root != "/new-root" {
			t.Fatalf("expected second done to be completed inspect, got %+v", second)
		}

		var sawNewObs, sawNewProg bool
		for _, ev := range em.snapshot() {
			switch ev.name {
			case EventScanObservation:
				obs := ev.data.(scanner.Observation)
				if obs.Path == "/suppressed/obs" {
					t.Errorf("superseded scan leaked observation %q", obs.Path)
				}
				if obs.Path == "/new-root/child" {
					sawNewObs = true
				}
			case EventScanProgress:
				prog := ev.data.(scanner.ProgressEvent)
				if prog.CurrentPath == "/suppressed/prog" {
					t.Errorf("superseded scan leaked progress %q", prog.CurrentPath)
				}
				if prog.CurrentPath == "/new-root/child" {
					sawNewProg = true
				}
			}
		}
		if !sawNewObs || !sawNewProg {
			t.Fatalf("expected new scan observation (%v) and progress (%v)", sawNewObs, sawNewProg)
		}
	})

	t.Run("user-initiated CancelScan preserves post-cancel observations and progress", func(t *testing.T) {
		em := newFakeEmitter()
		app := NewAppWithOptions(Options{
			HomeDir:  t.TempDir(),
			StateDir: filepath.Join(t.TempDir(), "state"),
			Emitter:  em,
		})
		app.Startup(context.Background())
		defer app.Shutdown(context.Background())

		started := make(chan struct{})
		if err := app.beginScan("overview", "", func(
			ctx context.Context,
			emitObs func(scanner.Observation),
			emitProg func(scanner.ProgressEvent),
		) (int, error) {
			close(started)
			<-ctx.Done()
			emitObs(scanner.Observation{Path: "/user-cancelled/obs", Status: scanner.StatusCancelled})
			emitProg(scanner.ProgressEvent{Completed: 1, Total: 1, CurrentPath: "/user-cancelled/prog"})
			return 1, ctx.Err()
		}); err != nil {
			t.Fatalf("beginScan failed: %v", err)
		}
		<-started
		app.CancelScan()

		done := em.waitForDone(t, 5*time.Second)
		if !done.Cancelled {
			t.Fatalf("expected Cancelled=true after CancelScan, got %+v", done)
		}

		var sawObs, sawProg bool
		for _, ev := range em.snapshot() {
			switch ev.name {
			case EventScanObservation:
				if ev.data.(scanner.Observation).Path == "/user-cancelled/obs" {
					sawObs = true
				}
			case EventScanProgress:
				if ev.data.(scanner.ProgressEvent).CurrentPath == "/user-cancelled/prog" {
					sawProg = true
				}
			}
		}
		if !sawObs || !sawProg {
			t.Fatalf("expected user-cancelled observation (%v) and progress (%v) to be preserved", sawObs, sawProg)
		}
	})
}

func TestBridgeInspectRootAndRetryArea(t *testing.T) {
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	stateDir := filepath.Join(tmp, "state")

	root := filepath.Join(homeDir, ".cache")
	childDir := filepath.Join(root, "pip")
	writeTestFile(t, filepath.Join(childDir, "wheel.whl"), 4096)
	largeFile := filepath.Join(childDir, "big.bin")
	writeTestFile(t, largeFile, 1024*1024+512) // > 1 MiB

	em := newFakeEmitter()
	app := NewAppWithOptions(Options{
		HomeDir:    homeDir,
		StateDir:   stateDir,
		ConfigPath: filepath.Join(tmp, "config.conf"),
		Emitter:    em,
	})
	app.Startup(context.Background())
	defer app.Shutdown(context.Background())

	if err := app.InspectRoot("", false, 1, 10); err == nil {
		t.Fatalf("expected error for empty InspectRoot path")
	}
	if err := app.InspectRoot(filepath.Join(tmp, "nonexistent"), false, 1, 10); err == nil {
		t.Fatalf("expected error for missing InspectRoot path")
	}
	if err := app.RetryArea("", 10); err == nil {
		t.Fatalf("expected error for empty RetryArea path")
	}

	if err := app.InspectRoot(root, true, 1, 10); err != nil {
		t.Fatalf("InspectRoot failed: %v", err)
	}
	done := em.waitForDone(t, 5*time.Second)
	if done.Mode != "inspect" || done.Cancelled || done.Error != "" {
		t.Fatalf("unexpected InspectRoot done: %+v", done)
	}

	var sawChildDir, sawLargeFile bool
	for _, ev := range em.snapshot() {
		if ev.name != EventScanObservation {
			continue
		}
		obs := ev.data.(scanner.Observation)
		if obs.Path == childDir {
			sawChildDir = true
		}
		if obs.Path == largeFile {
			sawLargeFile = true
		}
	}
	if !sawChildDir || !sawLargeFile {
		t.Fatalf("expected both child dir (%v) and large file (%v) observations", sawChildDir, sawLargeFile)
	}

	// RetryArea on childDir should emit observation for childDir itself + progress + done.
	em.reset()
	if err := app.RetryArea(childDir, 15); err != nil {
		t.Fatalf("RetryArea failed: %v", err)
	}
	retryDone := em.waitForDone(t, 5*time.Second)
	if retryDone.Mode != "retry" || retryDone.Root != childDir || retryDone.Cancelled || retryDone.Count != 1 {
		t.Fatalf("unexpected RetryArea done: %+v", retryDone)
	}
	var sawRetryObs bool
	for _, ev := range em.snapshot() {
		if ev.name == EventScanObservation {
			obs := ev.data.(scanner.Observation)
			if obs.Path == childDir && obs.Status == scanner.StatusComplete && obs.AllocatedBytes != nil && *obs.AllocatedBytes > 0 {
				sawRetryObs = true
			}
		}
	}
	if !sawRetryObs {
		t.Fatalf("expected complete observation for retried area %s", childDir)
	}
}

func TestBridgeScanDumpsLoadsConfigAndStreamsMatches(t *testing.T) {
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	stateDir := filepath.Join(tmp, "state")
	dumpsRoot := filepath.Join(homeDir, "dumps")
	hprofPath := filepath.Join(dumpsRoot, "IntelliJIdea", "java_pid42.hprof")
	writeTestFile(t, hprofPath, 4096)

	cfgPath := filepath.Join(tmp, "config.conf")
	cfgContent := fmt.Sprintf("scan_folders=%s\nmin_age_days=0\nmin_size_mb=0\napp_detection=enabled\n", dumpsRoot)
	if err := os.WriteFile(cfgPath, []byte(cfgContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	em := newFakeEmitter()
	app := NewAppWithOptions(Options{
		HomeDir:    homeDir,
		StateDir:   stateDir,
		ConfigPath: cfgPath,
		Emitter:    em,
	})
	app.Startup(context.Background())
	defer app.Shutdown(context.Background())

	if err := app.ScanDumps(); err != nil {
		t.Fatalf("ScanDumps failed: %v", err)
	}
	done := em.waitForDone(t, 5*time.Second)
	if done.Mode != "dumps" || done.Cancelled || done.Error != "" || done.Count != 1 {
		t.Fatalf("unexpected ScanDumps done: %+v", done)
	}

	var sawObs, sawProg bool
	for _, ev := range em.snapshot() {
		switch ev.name {
		case EventScanObservation:
			obs := ev.data.(scanner.Observation)
			if obs.Path == hprofPath && obs.App != "" {
				sawObs = true
			}
		case EventScanProgress:
			sawProg = true
		}
	}
	if !sawObs || !sawProg {
		t.Fatalf("expected scan:observation (%v) and scan:progress (%v) during ScanDumps", sawObs, sawProg)
	}

	// Malformed config should return error synchronously.
	badCfgPath := filepath.Join(tmp, "bad.conf")
	if err := os.WriteFile(badCfgPath, []byte("min_age_days=-5\n"), 0o644); err != nil {
		t.Fatalf("write bad config: %v", err)
	}
	badApp := NewAppWithOptions(Options{
		HomeDir:    homeDir,
		StateDir:   stateDir,
		ConfigPath: badCfgPath,
		Emitter:    newFakeEmitter(),
	})
	if err := badApp.ScanDumps(); err == nil {
		t.Fatalf("expected synchronous error for malformed config")
	}
}

func TestBridgeScanDumpsSkipsAlreadyQuarantinedHprof(t *testing.T) {
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	stateDir := filepath.Join(homeDir, ".local", "state", "heap-sweeper")

	stagedDump := filepath.Join(homeDir, "dumps", "java_error_in_studio_staged.hprof")
	activeDump := filepath.Join(homeDir, "dumps", "java_error_in_idea_active.hprof")
	writeTestFile(t, stagedDump, 4096)
	writeTestFile(t, activeDump, 4096)

	cfgPath := filepath.Join(tmp, "config.conf")
	cfgContent := fmt.Sprintf("scan_folders=%s\nmin_age_days=0\nmin_size_mb=0\napp_detection=enabled\n", homeDir)
	if err := os.WriteFile(cfgPath, []byte(cfgContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	em := newFakeEmitter()
	app := NewAppWithOptions(Options{
		HomeDir:    homeDir,
		StateDir:   stateDir,
		ConfigPath: cfgPath,
		Emitter:    em,
	})
	app.Startup(context.Background())
	defer app.Shutdown(context.Background())

	staged, err := app.StageToQuarantine([]string{stagedDump})
	if err != nil {
		t.Fatalf("StageToQuarantine failed: %v", err)
	}
	if len(staged) != 1 {
		t.Fatalf("expected 1 staged entry, got %d", len(staged))
	}

	em.reset()
	if err := app.ScanDumps(); err != nil {
		t.Fatalf("ScanDumps failed: %v", err)
	}
	done := em.waitForDone(t, 5*time.Second)
	if done.Mode != "dumps" || done.Cancelled || done.Error != "" {
		t.Fatalf("unexpected ScanDumps done: %+v", done)
	}
	if done.Count != 1 {
		t.Fatalf("expected ScanDumps count=1 (excluding quarantined .hprof), got %d", done.Count)
	}

	for _, ev := range em.snapshot() {
		if ev.name != EventScanObservation {
			continue
		}
		obs := ev.data.(scanner.Observation)
		if obs.Path != activeDump {
			t.Errorf("unexpected ScanDumps observation %q (want only %q)", obs.Path, activeDump)
		}
	}
}

func TestBridgeStageRestorePurgeEmitsQuarantineUpdated(t *testing.T) {
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	stateDir := filepath.Join(tmp, "state")

	targetFile := filepath.Join(homeDir, ".cache", "demo", "artifact.bin")
	payload := []byte("reversible-quarantine-content")
	if err := os.MkdirAll(filepath.Dir(targetFile), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(targetFile, payload, 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}

	em := newFakeEmitter()
	app := NewAppWithOptions(Options{
		HomeDir:    homeDir,
		StateDir:   stateDir,
		ConfigPath: filepath.Join(tmp, "config.conf"),
		Emitter:    em,
	})
	app.Startup(context.Background())
	defer app.Shutdown(context.Background())

	initial, err := app.ListQuarantine()
	if err != nil {
		t.Fatalf("ListQuarantine failed: %v", err)
	}
	if len(initial) != 0 {
		t.Fatalf("expected empty initial quarantine, got %d", len(initial))
	}

	// Stage eligible file -> expect quarantine:updated with count 1.
	staged, err := app.StageToQuarantine([]string{targetFile})
	if err != nil {
		t.Fatalf("StageToQuarantine failed: %v", err)
	}
	if len(staged) != 1 {
		t.Fatalf("expected 1 staged entry, got %d", len(staged))
	}
	if _, err := os.Lstat(targetFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected staged file removed from original path, got err=%v", err)
	}

	lastQuarantineList := func() []quarantine.Entry {
		t.Helper()
		var found []quarantine.Entry
		var ok bool
		for _, ev := range em.snapshot() {
			if ev.name == EventQuarantineUpdated {
				found, ok = ev.data.([]quarantine.Entry)
				if !ok {
					t.Fatalf("expected []quarantine.Entry payload, got %T", ev.data)
				}
			}
		}
		if !ok {
			t.Fatalf("expected %q event to be emitted", EventQuarantineUpdated)
		}
		return found
	}

	if got := lastQuarantineList(); len(got) != 1 {
		t.Fatalf("expected quarantine:updated count=1 after stage, got %d", len(got))
	}

	// Restore -> expect quarantine:updated with count 0 and identical file bytes.
	em.reset()
	restored, err := app.RestoreFromQuarantine(staged[0].ID)
	if err != nil {
		t.Fatalf("RestoreFromQuarantine failed: %v", err)
	}
	if restored.Status != quarantine.StatusRestored {
		t.Fatalf("expected status restored, got %q", restored.Status)
	}
	gotBytes, err := os.ReadFile(targetFile)
	if err != nil {
		t.Fatalf("read restored file: %v", err)
	}
	if !bytes.Equal(gotBytes, payload) {
		t.Fatalf("restored bytes mismatch: got %q, want %q", gotBytes, payload)
	}
	if got := lastQuarantineList(); len(got) != 0 {
		t.Fatalf("expected quarantine:updated count=0 after restore, got %d", len(got))
	}

	// Re-stage then purge -> expect quarantine:updated count 0 and file gone.
	staged2, err := app.StageToQuarantine([]string{targetFile})
	if err != nil {
		t.Fatalf("re-stage failed: %v", err)
	}
	em.reset()
	purged, err := app.PurgeQuarantine([]string{staged2[0].ID})
	if err != nil {
		t.Fatalf("PurgeQuarantine failed: %v", err)
	}
	if len(purged) != 1 || purged[0].Status != quarantine.StatusPurged {
		t.Fatalf("unexpected purged entries: %+v", purged)
	}
	if got := lastQuarantineList(); len(got) != 0 {
		t.Fatalf("expected quarantine:updated count=0 after purge, got %d", len(got))
	}

	// Ineligible path should fail and NOT emit quarantine:updated.
	gitFile := filepath.Join(homeDir, "repo", ".git", "HEAD")
	writeTestFile(t, gitFile, 64)
	em.reset()
	if _, err := app.StageToQuarantine([]string{gitFile}); err == nil {
		t.Fatalf("expected error staging protected .git path")
	}
	for _, ev := range em.snapshot() {
		if ev.name == EventQuarantineUpdated {
			t.Fatalf("did not expect quarantine:updated on rejected stage")
		}
	}
}

func TestBridgeRestoreEmitsQuarantineUpdatedOnAuditLogError(t *testing.T) {
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	stateDir := filepath.Join(tmp, "state")

	targetFile := filepath.Join(homeDir, ".cache", "demo", "artifact.bin")
	writeTestFile(t, targetFile, 256)

	em := newFakeEmitter()
	app := NewAppWithOptions(Options{
		HomeDir:    homeDir,
		StateDir:   stateDir,
		ConfigPath: filepath.Join(tmp, "config.conf"),
		Emitter:    em,
	})
	app.Startup(context.Background())
	defer app.Shutdown(context.Background())

	staged, err := app.StageToQuarantine([]string{targetFile})
	if err != nil {
		t.Fatalf("StageToQuarantine failed: %v", err)
	}

	// Block today's audit log file with a directory so Restore returns StatusRestored + audit-log error.
	logPath := filepath.Join(stateDir, fmt.Sprintf("cleanup-%s.log", time.Now().Format("2006-01-02")))
	if err := os.Remove(logPath); err != nil {
		t.Fatalf("remove audit log: %v", err)
	}
	if err := os.Mkdir(logPath, 0o755); err != nil {
		t.Fatalf("mkdir blocking audit log: %v", err)
	}

	em.reset()
	restored, err := app.RestoreFromQuarantine(staged[0].ID)
	if err == nil {
		t.Fatalf("expected audit-log error from RestoreFromQuarantine, got nil")
	}
	if restored.Status != quarantine.StatusRestored {
		t.Fatalf("expected StatusRestored, got %q", restored.Status)
	}

	var sawUpdated bool
	for _, ev := range em.snapshot() {
		if ev.name == EventQuarantineUpdated {
			entries, ok := ev.data.([]quarantine.Entry)
			if !ok {
				t.Fatalf("expected []quarantine.Entry, got %T", ev.data)
			}
			if len(entries) != 0 {
				t.Fatalf("expected empty quarantine list after restore, got %d entries", len(entries))
			}
			sawUpdated = true
		}
	}
	if !sawUpdated {
		t.Fatalf("expected %q event even when audit log append failed after restore", EventQuarantineUpdated)
	}
}

func TestBridgeGetVolumeInfo(t *testing.T) {
	tmp := t.TempDir()
	app := NewAppWithOptions(Options{
		HomeDir:    tmp,
		StateDir:   filepath.Join(tmp, "state"),
		VolumePath: tmp,
		Emitter:    newFakeEmitter(),
	})

	info, err := app.GetVolumeInfo()
	if err != nil {
		t.Fatalf("GetVolumeInfo failed: %v", err)
	}
	if info.TotalBytes == 0 {
		t.Fatalf("expected positive TotalBytes, got %+v", info)
	}
	if info.Path != filepath.Clean(tmp) {
		t.Fatalf("expected Path %q, got %q", filepath.Clean(tmp), info.Path)
	}
}

func TestBridgeRevealInFinder(t *testing.T) {
	tmp := t.TempDir()
	existing := filepath.Join(tmp, "sample.txt")
	writeTestFile(t, existing, 16)
	flagNamed := filepath.Join(tmp, "-flag")
	writeTestFile(t, flagNamed, 16)
	t.Chdir(tmp)

	var opened []string
	app := NewAppWithOptions(Options{
		HomeDir:  tmp,
		StateDir: filepath.Join(tmp, "state"),
		Emitter:  newFakeEmitter(),
		RevealFn: func(path string) error {
			opened = append(opened, path)
			return nil
		},
	})

	if err := app.RevealInFinder(""); err == nil {
		t.Fatalf("expected error for empty path")
	}
	for _, rel := range []string{"sample.txt", "./sample.txt", "-flag"} {
		err := app.RevealInFinder(rel)
		if err == nil {
			t.Fatalf("expected error for non-absolute path %q", rel)
		}
		if !strings.Contains(err.Error(), "absolute") {
			t.Fatalf("expected absolute-path error for %q, got %v", rel, err)
		}
	}
	if err := app.RevealInFinder(filepath.Join(tmp, "does-not-exist")); err == nil {
		t.Fatalf("expected error for missing path")
	}
	if len(opened) != 0 {
		t.Fatalf("expected reveal hook not called on errors, got %v", opened)
	}

	if err := app.RevealInFinder(existing); err != nil {
		t.Fatalf("RevealInFinder failed: %v", err)
	}
	if len(opened) != 1 || opened[0] != existing {
		t.Fatalf("expected reveal hook called with %q, got %v", existing, opened)
	}

	// Symlink (even dangling) should pass os.Lstat without following target.
	danglingLink := filepath.Join(tmp, "dangling-link")
	if err := os.Symlink(filepath.Join(tmp, "missing-target"), danglingLink); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if err := app.RevealInFinder(danglingLink); err != nil {
		t.Fatalf("RevealInFinder on symlink failed: %v", err)
	}
	if len(opened) != 2 || opened[1] != danglingLink {
		t.Fatalf("expected reveal hook called with symlink %q, got %v", danglingLink, opened)
	}
}

func TestApp_ListLocalSnapshots_UsesInjectedFn(t *testing.T) {
	tmp := t.TempDir()
	var gotCtx context.Context
	expected := snapshots.Report{
		Available: true,
		Snapshots: []snapshots.LocalSnapshot{
			{
				Name:                "com.apple.TimeMachine.2026-12-20-101500.local",
				Volume:              "/",
				DateToken:           "2026-12-20-101500",
				CreatedAtUnix:       1797761700,
				Kind:                snapshots.KindTimeMachine,
				GuidedDeleteCommand: "tmutil deletelocalsnapshots 2026-12-20-101500",
			},
			{
				Name:   "com.apple.os.update-MSUPrepareUpdate",
				Volume: "/System/Volumes/Data",
				Kind:   snapshots.KindSystem,
			},
		},
		GuidedThinCommand: "tmutil thinlocalsnapshots / 10000000000 1",
		CheckedAtUnix:     1797762000,
	}

	app := NewAppWithOptions(Options{
		HomeDir:  tmp,
		StateDir: filepath.Join(tmp, "state"),
		Emitter:  newFakeEmitter(),
		ListSnapshotsFn: func(ctx context.Context) snapshots.Report {
			gotCtx = ctx
			return expected
		},
	})

	report, err := app.ListLocalSnapshots()
	if err != nil {
		t.Fatalf("ListLocalSnapshots failed: %v", err)
	}
	if gotCtx == nil {
		t.Fatalf("expected non-nil context passed to ListSnapshotsFn")
	}
	if !report.Available || len(report.Snapshots) != 2 {
		t.Fatalf("expected available report with 2 snapshots, got %+v", report)
	}
	if report.Snapshots[0] != expected.Snapshots[0] || report.Snapshots[1] != expected.Snapshots[1] {
		t.Fatalf("snapshots mismatch: got %+v, want %+v", report.Snapshots, expected.Snapshots)
	}
	if report.GuidedThinCommand != expected.GuidedThinCommand || report.CheckedAtUnix != expected.CheckedAtUnix {
		t.Fatalf("report metadata mismatch: got %+v, want %+v", report, expected)
	}
}

func TestApp_ExportDiagnosticReport_SavesFileAndRedacts(t *testing.T) {
	homeDir := t.TempDir()
	outPath := filepath.Join(homeDir, "out.json")
	alloc := int64(4096)

	var gotTitle, gotDefaultFilename, gotExt string
	app := NewAppWithOptions(Options{
		HomeDir:  homeDir,
		StateDir: filepath.Join(homeDir, ".local", "state", "diskledger"),
		Emitter:  newFakeEmitter(),
		SaveFileFn: func(title, defaultFilename, ext string) (string, error) {
			gotTitle = title
			gotDefaultFilename = defaultFilename
			gotExt = ext
			return outPath, nil
		},
	})
	app.Startup(context.Background())
	defer app.Shutdown(context.Background())

	req := report.ExportRequest{
		Format: report.FormatJSON,
		Locale: "pt-BR",
		Volume: scanner.VolumeInfo{
			Path:           homeDir,
			TotalBytes:     1000,
			UsedBytes:      600,
			AvailableBytes: 400,
		},
		Overview: []scanner.Observation{
			{
				ID:             "obs-1",
				Path:           filepath.Join(homeDir, "Library", "Caches"),
				Kind:           "dir",
				Category:       "cache_location",
				Risk:           "low",
				ActionMode:     "quarantine",
				Status:         scanner.StatusComplete,
				AllocatedBytes: &alloc,
			},
		},
		GeneratedAtUnix: 1797762000,
	}

	res, err := app.ExportDiagnosticReport(req)
	if err != nil {
		t.Fatalf("ExportDiagnosticReport failed: %v", err)
	}
	if !res.Saved {
		t.Fatalf("expected Saved=true, got %+v", res)
	}
	if res.Cancelled {
		t.Fatalf("expected Cancelled=false, got %+v", res)
	}
	if res.BytesWritten <= 0 {
		t.Fatalf("expected BytesWritten > 0, got %d", res.BytesWritten)
	}
	if res.Path != outPath {
		t.Fatalf("expected Path %q, got %q", outPath, res.Path)
	}
	if res.DisplayPath != "~/out.json" {
		t.Fatalf("expected DisplayPath %q, got %q", "~/out.json", res.DisplayPath)
	}
	if res.Format != report.FormatJSON {
		t.Fatalf("expected Format %q, got %q", report.FormatJSON, res.Format)
	}
	if gotTitle != "Exportar relatório de diagnóstico" {
		t.Fatalf("expected pt-BR dialog title, got %q", gotTitle)
	}
	if gotExt != "json" {
		t.Fatalf("expected ext json, got %q", gotExt)
	}
	if !strings.HasPrefix(gotDefaultFilename, "diskledger-report-") || !strings.HasSuffix(gotDefaultFilename, ".json") {
		t.Fatalf("unexpected defaultFilename %q", gotDefaultFilename)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read exported file: %v", err)
	}
	if len(raw) != res.BytesWritten {
		t.Fatalf("expected file length %d == BytesWritten %d", len(raw), res.BytesWritten)
	}
	if strings.Contains(string(raw), homeDir) {
		t.Fatalf("exported JSON leaked homeDir %q:\n%s", homeDir, string(raw))
	}

	var parsed struct {
		SchemaVersion string `json:"schemaVersion"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("unmarshal exported JSON: %v", err)
	}
	if parsed.SchemaVersion != "1" {
		t.Fatalf("expected schemaVersion \"1\", got %q", parsed.SchemaVersion)
	}
}

func TestApp_ExportDiagnosticReport_CancelReturnsCancelled(t *testing.T) {
	homeDir := t.TempDir()
	var gotTitle, gotExt string
	app := NewAppWithOptions(Options{
		HomeDir:  homeDir,
		StateDir: filepath.Join(homeDir, ".local", "state", "diskledger"),
		Emitter:  newFakeEmitter(),
		SaveFileFn: func(title, defaultFilename, ext string) (string, error) {
			gotTitle = title
			gotExt = ext
			return "", nil
		},
	})
	app.Startup(context.Background())
	defer app.Shutdown(context.Background())

	res, err := app.ExportDiagnosticReport(report.ExportRequest{
		Format: report.FormatMarkdown,
		Locale: "en-US",
	})
	if err != nil {
		t.Fatalf("expected nil error on cancel, got %v", err)
	}
	if !res.Cancelled {
		t.Fatalf("expected Cancelled=true, got %+v", res)
	}
	if res.Saved {
		t.Fatalf("expected Saved=false, got %+v", res)
	}
	if res.Format != report.FormatMarkdown {
		t.Fatalf("expected Format %q, got %q", report.FormatMarkdown, res.Format)
	}
	if gotTitle != "Export diagnostic report" {
		t.Fatalf("expected en-US dialog title, got %q", gotTitle)
	}
	if gotExt != "md" {
		t.Fatalf("expected ext md, got %q", gotExt)
	}
}

func TestApp_ExportDiagnosticReport_RejectsInvalidFormatBeforeDialog(t *testing.T) {
	homeDir := t.TempDir()
	called := false
	app := NewAppWithOptions(Options{
		HomeDir:  homeDir,
		StateDir: filepath.Join(homeDir, ".local", "state", "diskledger"),
		Emitter:  newFakeEmitter(),
		SaveFileFn: func(title, defaultFilename, ext string) (string, error) {
			called = true
			return filepath.Join(homeDir, "should-not-write.xml"), nil
		},
	})
	app.Startup(context.Background())
	defer app.Shutdown(context.Background())

	_, err := app.ExportDiagnosticReport(report.ExportRequest{
		Format: report.Format("xml"),
		Locale: "en-US",
	})
	if err == nil {
		t.Fatalf("expected error for invalid format \"xml\"")
	}
	if called {
		t.Fatalf("SaveFileFn must not be called when format is invalid")
	}
}
