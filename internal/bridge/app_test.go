package bridge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/envolvosystems/heap-sweeper/internal/quarantine"
	"github.com/envolvosystems/heap-sweeper/internal/scanner"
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
		HomeDir:    homeDir,
		StateDir:   stateDir,
		ConfigPath: filepath.Join(tmp, "config.conf"),
		Emitter:    em,
		DefaultRootsFn: func(string) []string {
			return []string{rootA, rootB}
		},
	})
	app.Startup(context.Background())
	defer app.Shutdown(context.Background())

	if err := app.StartOverview(10); err != nil {
		t.Fatalf("StartOverview failed: %v", err)
	}

	done := em.waitForDone(t, 5*time.Second)
	if done.Mode != "overview" {
		t.Fatalf("expected done mode overview, got %q", done.Mode)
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
	// invoked from inside an event callback.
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
		HomeDir:    homeDir,
		StateDir:   stateDir,
		ConfigPath: filepath.Join(tmp, "config.conf"),
		Emitter:    cancelEm,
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

	if err := cancelApp.StartOverview(30); err != nil {
		t.Fatalf("StartOverview for cancel test failed: %v", err)
	}

	cancelDone := cancelEm.waitForDone(t, 5*time.Second)
	if !cancelDone.Cancelled {
		t.Fatalf("expected scan:done Cancelled=true after CancelScan, got %+v", cancelDone)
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
	em.onEmit = func(event string, _ any) {
		if event == EventScanObservation {
			select {
			case firstObs <- struct{}{}:
			default:
			}
		}
	}

	app := NewAppWithOptions(Options{
		HomeDir:    homeDir,
		StateDir:   stateDir,
		ConfigPath: filepath.Join(tmp, "config.conf"),
		Emitter:    em,
		DefaultRootsFn: func(string) []string {
			return manyRoots
		},
	})
	app.Startup(context.Background())
	defer app.Shutdown(context.Background())

	if err := app.StartOverview(30); err != nil {
		t.Fatalf("StartOverview failed: %v", err)
	}
	select {
	case <-firstObs:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for overview scan to start emitting")
	}

	if err := app.InspectRoot(inspectDir, false, 1, 10); err != nil {
		t.Fatalf("InspectRoot failed: %v", err)
	}

	// Prior overview must finish cancelled before InspectRoot completes.
	first := em.waitForDone(t, 5*time.Second)
	second := em.waitForDone(t, 5*time.Second)
	if first.Mode != "overview" || !first.Cancelled {
		t.Fatalf("expected first scan:done to be cancelled overview, got %+v", first)
	}
	if second.Mode != "inspect" || second.Cancelled || second.Root != inspectDir {
		t.Fatalf("expected second scan:done to be completed inspect for %s, got %+v", inspectDir, second)
	}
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
