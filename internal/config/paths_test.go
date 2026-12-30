package config

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestResolveAppPathsAndProtectedStateDirs(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")

	t.Run("defaults without XDG env vars", func(t *testing.T) {
		t.Setenv("XDG_STATE_HOME", "")
		t.Setenv("XDG_CONFIG_HOME", "")

		paths := ResolveAppPaths(home)
		if paths.HomeDir != home || paths.VolumePath != home {
			t.Fatalf("unexpected HomeDir/VolumePath: %+v", paths)
		}
		if paths.StateDir != filepath.Join(home, ".local", "state", "diskledger") {
			t.Errorf("StateDir = %q", paths.StateDir)
		}
		if paths.SettingsPath != filepath.Join(home, ".config", "diskledger", "settings.json") {
			t.Errorf("SettingsPath = %q", paths.SettingsPath)
		}
		if paths.LegacyConfigPath != filepath.Join(home, ".config", "heap-sweeper", "config.conf") {
			t.Errorf("LegacyConfigPath = %q", paths.LegacyConfigPath)
		}

		wantProtected := []string{
			filepath.Join(home, ".local", "state", "diskledger"),
			filepath.Join(home, ".local", "state", "heap-sweeper"),
		}
		if got := ProtectedStateDirs(home); !reflect.DeepEqual(got, wantProtected) {
			t.Fatalf("ProtectedStateDirs = %v, want %v", got, wantProtected)
		}
	})

	t.Run("respects XDG_STATE_HOME and XDG_CONFIG_HOME", func(t *testing.T) {
		xdgState := filepath.Join(t.TempDir(), "xdg-state")
		xdgConfig := filepath.Join(t.TempDir(), "xdg-config")
		t.Setenv("XDG_STATE_HOME", xdgState)
		t.Setenv("XDG_CONFIG_HOME", xdgConfig)

		paths := ResolveAppPaths(home)
		if paths.StateDir != filepath.Join(xdgState, "diskledger") {
			t.Errorf("StateDir = %q", paths.StateDir)
		}
		if paths.SettingsPath != filepath.Join(xdgConfig, "diskledger", "settings.json") {
			t.Errorf("SettingsPath = %q", paths.SettingsPath)
		}
		if paths.LegacyConfigPath != filepath.Join(xdgConfig, "heap-sweeper", "config.conf") {
			t.Errorf("LegacyConfigPath = %q", paths.LegacyConfigPath)
		}

		wantProtected := []string{
			filepath.Join(home, ".local", "state", "diskledger"),
			filepath.Join(home, ".local", "state", "heap-sweeper"),
			filepath.Join(xdgState, "diskledger"),
			filepath.Join(xdgState, "heap-sweeper"),
		}
		if got := ProtectedStateDirs(home); !reflect.DeepEqual(got, wantProtected) {
			t.Fatalf("ProtectedStateDirs = %v, want %v", got, wantProtected)
		}
	})
}
