package scanner

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/envolvosystems/heap-sweeper/internal/config"
)

func TestRootsForSettingsRespectsPresetTogglesAndCustomRoots(t *testing.T) {
	home := t.TempDir()
	gradleDir := filepath.Join(home, ".gradle", "caches")
	downloadsDir := filepath.Join(home, "Downloads")
	customDir := filepath.Join(home, "CustomMedia")
	for _, dir := range []string{gradleDir, downloadsDir, customDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	s := config.DefaultSettings(home)
	s.Presets.Docker = false
	s.Presets.Simulators = false
	s.Presets.Applications = false
	s.Presets.UserCaches = false
	s.Presets.PersonalFolders = false
	s.Presets.BuildCaches = true
	s.CustomRoots = []string{"~/CustomMedia", customDir}

	roots := RootsForSettings(home, s)
	want := []string{gradleDir, customDir}
	if !reflect.DeepEqual(roots, want) {
		t.Fatalf("RootsForSettings = %v, want %v", roots, want)
	}
}
