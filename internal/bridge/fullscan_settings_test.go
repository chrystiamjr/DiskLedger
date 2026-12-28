package bridge

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/envolvosystems/heap-sweeper/internal/classify"
	"github.com/envolvosystems/heap-sweeper/internal/config"
	"github.com/envolvosystems/heap-sweeper/internal/policy"
	"github.com/envolvosystems/heap-sweeper/internal/scanner"
)

func TestBridgeSettingsRoundTripAndSelectDirectory(t *testing.T) {
	tmp := t.TempDir()
	settingsPath := filepath.Join(tmp, "config", "settings.json")

	app := NewAppWithOptions(Options{
		HomeDir:      tmp,
		StateDir:     filepath.Join(tmp, "state"),
		SettingsPath: settingsPath,
		SelectDirFn: func(title string) (string, error) {
			return filepath.Join(tmp, "picked"), nil
		},
	})

	initial, err := app.GetSettings()
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if initial.LargeFileMiB != 100 || !initial.Presets.HprofDumps {
		t.Fatalf("unexpected defaults: %+v", initial)
	}

	initial.LargeFileMiB = 250
	initial.MinDisplayMiB = 20
	initial.Presets.Docker = false
	saved, err := app.SaveSettings(initial)
	if err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	if saved.LargeFileMiB != 250 || saved.MinDisplayMiB != 20 || saved.Presets.Docker {
		t.Fatalf("unexpected saved settings: %+v", saved)
	}

	reloaded, err := app.GetSettings()
	if err != nil {
		t.Fatalf("reload GetSettings: %v", err)
	}
	if reloaded.LargeFileMiB != 250 || reloaded.MinDisplayMiB != 20 {
		t.Fatalf("persisted settings mismatch: %+v", reloaded)
	}

	reset, err := app.ResetSettings()
	if err != nil {
		t.Fatalf("ResetSettings: %v", err)
	}
	if reset.LargeFileMiB != 100 || !reset.Presets.Docker {
		t.Fatalf("ResetSettings did not restore defaults: %+v", reset)
	}

	picked, err := app.SelectDirectory("Choose")
	if err != nil || picked != filepath.Join(tmp, "picked") {
		t.Fatalf("SelectDirectory = (%q, %v)", picked, err)
	}
}

func TestBridgeStartFullScanEmitsOverviewAndDumpsWithProgress(t *testing.T) {
	home := t.TempDir()
	cacheDir := filepath.Join(home, ".gradle", "caches")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cacheDir, "artifact.jar"), make([]byte, 64*1024), 0o600); err != nil {
		t.Fatal(err)
	}
	dumpPath := filepath.Join(home, "java_error_in_idea_101.hprof")
	if err := os.WriteFile(dumpPath, make([]byte, 32*1024), 0o600); err != nil {
		t.Fatal(err)
	}

	em := newFakeEmitter()
	settingsPath := filepath.Join(home, ".config", "diskledger", "settings.json")
	app := NewAppWithOptions(Options{
		HomeDir:      home,
		StateDir:     filepath.Join(home, ".local", "state", "diskledger"),
		SettingsPath: settingsPath,
		Emitter:      em,
		LaunchctlLookupFn: func(context.Context, string) string {
			return ""
		},
	})

	s := config.DefaultSettings(home)
	s.Presets.Docker = false
	s.Presets.Simulators = false
	s.Presets.AIModels = false
	s.Presets.Applications = false
	s.Presets.UserCaches = false
	s.Presets.PersonalFolders = false
	s.Presets.BuildCaches = true
	s.Presets.HprofDumps = true
	s.DumpScanFolders = []string{home}
	s.DumpMinSizeMB = 0
	s.DumpMinAgeDays = 0
	if _, err := app.SaveSettings(s); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	if err := app.StartFullScan(); err != nil {
		t.Fatalf("StartFullScan: %v", err)
	}

	done := em.waitForDone(t, 5*time.Second)
	if done.Mode != "full" || done.Cancelled || done.Error != "" {
		t.Fatalf("unexpected ScanDoneEvent: %+v", done)
	}

	var sawOverview, sawDump, sawProgress100 bool
	for _, ev := range em.snapshot() {
		switch ev.name {
		case EventScanObservation:
			obs := ev.data.(scanner.Observation)
			if obs.Source == "overview" && obs.Path == cacheDir {
				sawOverview = true
			}
			if obs.Source == "dumps" && obs.Path == dumpPath {
				sawDump = true
			}
		case EventScanProgress:
			p := ev.data.(scanner.ProgressEvent)
			if p.Percent == 100 {
				sawProgress100 = true
			}
		}
	}
	if !sawOverview {
		t.Fatalf("expected overview observation for %s", cacheDir)
	}
	if !sawDump {
		t.Fatalf("expected dumps observation for %s", dumpPath)
	}
	if !sawProgress100 {
		t.Fatalf("expected final progress event with Percent == 100")
	}
}

func TestBridgeStartFullScanDepthOneMeasuresChildren(t *testing.T) {
	home := t.TempDir()
	gradleCaches := filepath.Join(home, ".gradle", "caches")
	childA := filepath.Join(gradleCaches, "modules-2")
	childB := filepath.Join(gradleCaches, "transforms-4")
	if err := os.MkdirAll(childA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(childB, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(childA, "a.jar"), make([]byte, 32*1024), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(childB, "b.jar"), make([]byte, 16*1024), 0o600); err != nil {
		t.Fatal(err)
	}

	em := newFakeEmitter()
	app := NewAppWithOptions(Options{
		HomeDir:      home,
		StateDir:     filepath.Join(home, ".local", "state", "diskledger"),
		SettingsPath: filepath.Join(home, ".config", "diskledger", "settings.json"),
		Emitter:      em,
	})

	s := config.DefaultSettings(home)
	s.Presets = config.PresetToggles{BuildCaches: true}
	s.OverviewDepth = 1
	if _, err := app.SaveSettings(s); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	if err := app.StartFullScan(); err != nil {
		t.Fatalf("StartFullScan: %v", err)
	}

	done := em.waitForDone(t, 5*time.Second)
	if done.Mode != "full" || done.Cancelled || done.Error != "" {
		t.Fatalf("unexpected ScanDoneEvent: %+v", done)
	}

	var sawChildA, sawChildB bool
	for _, ev := range em.snapshot() {
		if ev.name == EventScanObservation {
			obs := ev.data.(scanner.Observation)
			if obs.Source == "overview" && obs.Path == childA {
				sawChildA = true
			}
			if obs.Source == "overview" && obs.Path == childB {
				sawChildB = true
			}
		}
	}
	if !sawChildA || !sawChildB {
		t.Fatalf("expected depth=1 overview observations for %s and %s", childA, childB)
	}
}

func TestBridgeStartFullScanDumpsOnlyStartsAtLowPercent(t *testing.T) {
	home := t.TempDir()
	dumpPath := filepath.Join(home, "java_error_in_idea_202.hprof")
	if err := os.WriteFile(dumpPath, make([]byte, 16*1024), 0o600); err != nil {
		t.Fatal(err)
	}

	em := newFakeEmitter()
	app := NewAppWithOptions(Options{
		HomeDir:      home,
		StateDir:     filepath.Join(home, ".local", "state", "diskledger"),
		SettingsPath: filepath.Join(home, ".config", "diskledger", "settings.json"),
		Emitter:      em,
	})

	s := config.DefaultSettings(home)
	s.Presets = config.PresetToggles{HprofDumps: true}
	s.CustomRoots = []string{}
	s.DumpScanFolders = []string{home}
	s.DumpMinSizeMB = 0
	s.DumpMinAgeDays = 0
	if _, err := app.SaveSettings(s); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	if err := app.StartFullScan(); err != nil {
		t.Fatalf("StartFullScan: %v", err)
	}

	done := em.waitForDone(t, 5*time.Second)
	if done.Mode != "full" || done.Cancelled || done.Error != "" {
		t.Fatalf("unexpected ScanDoneEvent: %+v", done)
	}

	var firstDumpsPct = -1
	var sawDump, saw100 bool
	for _, ev := range em.snapshot() {
		switch ev.name {
		case EventScanProgress:
			p := ev.data.(scanner.ProgressEvent)
			if p.Phase == "dumps" && firstDumpsPct == -1 {
				firstDumpsPct = p.Percent
			}
			if p.Percent == 100 {
				saw100 = true
			}
		case EventScanObservation:
			obs := ev.data.(scanner.Observation)
			if obs.Source == "dumps" && obs.Path == dumpPath {
				sawDump = true
			}
		}
	}
	if firstDumpsPct != 2 {
		t.Fatalf("first dumps-only progress percent = %d, want 2", firstDumpsPct)
	}
	if !sawDump || !saw100 {
		t.Fatalf("expected dump observation (%v) and 100%% progress (%v)", sawDump, saw100)
	}
}

func TestBridgeStartFullScanCancelStopsCleanly(t *testing.T) {
	home := t.TempDir()
	roots := make([]string, 0, 12)
	for i := 0; i < 12; i++ {
		dir := filepath.Join(home, "area-"+string(rune('a'+i)))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for j := 0; j < 20; j++ {
			if err := os.WriteFile(filepath.Join(dir, "f-"+string(rune('a'+j))+".bin"), make([]byte, 1024), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		roots = append(roots, dir)
	}

	em := newFakeEmitter()
	app := NewAppWithOptions(Options{
		HomeDir:      home,
		StateDir:     filepath.Join(home, ".local", "state", "diskledger"),
		SettingsPath: filepath.Join(home, ".config", "diskledger", "settings.json"),
		Emitter:      em,
		DefaultRootsFn: func(string) []string {
			return roots
		},
	})

	s := config.DefaultSettings(home)
	s.Presets = config.PresetToggles{HprofDumps: false}
	s.OverviewDepth = 1
	if _, err := app.SaveSettings(s); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	if err := app.StartFullScan(); err != nil {
		t.Fatalf("StartFullScan: %v", err)
	}
	app.CancelScan()

	done := em.waitForDone(t, 5*time.Second)
	if done.Mode != "full" {
		t.Fatalf("done.Mode = %q, want full", done.Mode)
	}
	if done.Error != "" {
		t.Fatalf("expected no error on cancel, got %q", done.Error)
	}
}

func TestBridgeStartFullScanDiscoversAIModelsWithLaunchctlOverride(t *testing.T) {
	home := t.TempDir()
	customOllama := filepath.Join(home, "ollama-gui-models")
	hfHub := filepath.Join(home, ".cache", "huggingface", "hub")
	for _, dir := range []string{customOllama, hfHub} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "blob.bin"), make([]byte, 16*1024), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	em := newFakeEmitter()
	app := NewAppWithOptions(Options{
		HomeDir:      home,
		StateDir:     filepath.Join(home, ".local", "state", "diskledger"),
		SettingsPath: filepath.Join(home, ".config", "diskledger", "settings.json"),
		Emitter:      em,
		LaunchctlLookupFn: func(_ context.Context, key string) string {
			if key == "OLLAMA_MODELS" {
				return customOllama
			}
			return ""
		},
	})

	s := config.DefaultSettings(home)
	s.Presets = config.PresetToggles{AIModels: true}
	if _, err := app.SaveSettings(s); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	if err := app.StartFullScan(); err != nil {
		t.Fatalf("StartFullScan: %v", err)
	}
	done := em.waitForDone(t, 5*time.Second)
	if done.Error != "" || done.Cancelled {
		t.Fatalf("unexpected done event: %+v", done)
	}

	var sawOllama, sawHF bool
	for _, ev := range em.snapshot() {
		if ev.name != EventScanObservation {
			continue
		}
		obs := ev.data.(scanner.Observation)
		if obs.Path == customOllama {
			sawOllama = true
			if obs.Category != classify.AIModels || obs.ActionMode != policy.ModeGuided || obs.Eligible || obs.HintKey != "hint.ai_ollama_override" {
				t.Fatalf("unexpected Ollama observation: %+v", obs)
			}
		}
		if obs.Path == hfHub {
			sawHF = true
			if obs.Category != classify.AIModels || obs.ActionMode != policy.ModeGuided || obs.Eligible || len(obs.GuidedCommands) != 2 {
				t.Fatalf("unexpected HF observation: %+v", obs)
			}
		}
	}
	if !sawOllama || !sawHF {
		t.Fatalf("expected both Ollama (%v) and HF (%v) observations", sawOllama, sawHF)
	}
}
