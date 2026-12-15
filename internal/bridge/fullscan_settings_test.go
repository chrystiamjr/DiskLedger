package bridge

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/envolvosystems/heap-sweeper/internal/config"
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
	})

	s := config.DefaultSettings(home)
	s.Presets.Docker = false
	s.Presets.Simulators = false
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
