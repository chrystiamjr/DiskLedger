package config

import (
	"os"
	"path/filepath"
	"strings"
)

// AppPaths holds the canonical DiskLedger and legacy heap-sweeper config/state locations.
type AppPaths struct {
	HomeDir          string
	StateDir         string
	SettingsPath     string
	LegacyConfigPath string
	VolumePath       string
}

// ResolveHome returns the cleaned homeDir, falling back to os.UserHomeDir when empty.
func ResolveHome(homeDir string) string {
	trimmed := strings.TrimSpace(homeDir)
	if trimmed == "" {
		if h, err := os.UserHomeDir(); err == nil {
			trimmed = h
		}
	}
	if trimmed == "" {
		return ""
	}
	return filepath.Clean(trimmed)
}

// ResolveAppPaths computes default DiskLedger and legacy heap-sweeper directories
// respecting XDG_STATE_HOME and XDG_CONFIG_HOME.
func ResolveAppPaths(homeDir string) AppPaths {
	cleanHome := ResolveHome(homeDir)
	xdgState := strings.TrimSpace(os.Getenv("XDG_STATE_HOME"))
	xdgConfig := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))

	var stateDir, settingsPath, legacyConfigPath string
	if xdgState != "" {
		stateDir = filepath.Clean(filepath.Join(xdgState, "diskledger"))
	} else if cleanHome != "" {
		stateDir = filepath.Join(cleanHome, ".local", "state", "diskledger")
	}

	if xdgConfig != "" {
		settingsPath = filepath.Clean(filepath.Join(xdgConfig, "diskledger", "settings.json"))
		legacyConfigPath = filepath.Clean(filepath.Join(xdgConfig, "heap-sweeper", "config.conf"))
	} else if cleanHome != "" {
		settingsPath = filepath.Join(cleanHome, ".config", "diskledger", "settings.json")
		legacyConfigPath = filepath.Join(cleanHome, ".config", "heap-sweeper", "config.conf")
	}

	volumePath := "/"
	if cleanHome != "" {
		volumePath = cleanHome
	}

	return AppPaths{
		HomeDir:          cleanHome,
		StateDir:         stateDir,
		SettingsPath:     settingsPath,
		LegacyConfigPath: legacyConfigPath,
		VolumePath:       volumePath,
	}
}

// ProtectedStateDirs returns all canonical DiskLedger and legacy heap-sweeper state
// directories (both default ~/.local/state and XDG_STATE_HOME when set) so scanner
// exclusions and quarantine overlap protection stay strictly in sync.
func ProtectedStateDirs(homeDir string) []string {
	cleanHome := strings.TrimSpace(homeDir)
	if cleanHome != "" {
		cleanHome = filepath.Clean(cleanHome)
	}

	seen := make(map[string]struct{}, 4)
	out := make([]string, 0, 4)
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		if _, dup := seen[clean]; dup {
			return
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}

	if cleanHome != "" {
		add(filepath.Join(cleanHome, ".local", "state", "diskledger"))
		add(filepath.Join(cleanHome, ".local", "state", "heap-sweeper"))
	}
	if xdgState := strings.TrimSpace(os.Getenv("XDG_STATE_HOME")); xdgState != "" {
		add(filepath.Join(xdgState, "diskledger"))
		add(filepath.Join(xdgState, "heap-sweeper"))
	}
	return out
}
