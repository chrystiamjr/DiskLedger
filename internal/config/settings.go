package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// PresetToggles controls which built-in macOS storage groups are included in a full scan.
type PresetToggles struct {
	Docker          bool `json:"docker"`
	Simulators      bool `json:"simulators"`
	AIModels        bool `json:"aiModels"`
	PackageStores   bool `json:"packageStores"`
	AgentWorktrees  bool `json:"agentWorktrees"`
	Applications    bool `json:"applications"`
	BuildCaches     bool `json:"buildCaches"`
	UserCaches      bool `json:"userCaches"`
	PersonalFolders bool `json:"personalFolders"`
	HprofDumps      bool `json:"hprofDumps"`
}

// Settings holds persistent desktop scan preferences stored in settings.json.
type Settings struct {
	Language                   string        `json:"language"`
	Presets                    PresetToggles `json:"presets"`
	CustomRoots                []string      `json:"customRoots"`
	DumpScanFolders            []string      `json:"dumpScanFolders"`
	ExcludedPatterns           []string      `json:"excludedPatterns"`
	BudgetSeconds              int           `json:"budgetSeconds"`
	AreaTimeoutSeconds         int           `json:"areaTimeoutSeconds"`
	OverviewDepth              int           `json:"overviewDepth"`
	MaxChildren                int           `json:"maxChildren"`
	MinDisplayMiB              int           `json:"minDisplayMiB"`
	LargeFileMiB               int           `json:"largeFileMiB"`
	IncludeLargeFilesByDefault bool          `json:"includeLargeFilesByDefault"`
	DumpMinSizeMB              int           `json:"dumpMinSizeMB"`
	DumpMinAgeDays             int           `json:"dumpMinAgeDays"`
	AppDetection               bool          `json:"appDetection"`
}

const (
	minBudgetSeconds  = 5
	maxBudgetSeconds  = 3600
	minAreaTimeout    = 1
	maxAreaTimeout    = 3600
	minMaxChildren    = 10
	maxMaxChildren    = 2000
	maxMinDisplayMiB  = 1048576
	minLargeFileMiB   = 1
	maxLargeFileMiB   = 1048576
	maxDumpMinSizeMB  = 1048576
	maxDumpMinAgeDays = 36500
)

// DefaultSettings returns the standard v1.1 DiskLedger scan configuration.
func DefaultSettings(homeDir string) Settings {
	cleanHome := resolveHome(homeDir)
	return Settings{
		Language: "auto",
		Presets: PresetToggles{
			Docker:          true,
			Simulators:      true,
			AIModels:        true,
			PackageStores:   true,
			AgentWorktrees:  true,
			Applications:    true,
			BuildCaches:     true,
			UserCaches:      true,
			PersonalFolders: true,
			HprofDumps:      true,
		},
		CustomRoots:                []string{},
		DumpScanFolders:            normalizePaths(splitNonEmpty(expandHome(defaultScanFolders, cleanHome), ":"), cleanHome),
		ExcludedPatterns:           normalizeStrings(splitNonEmpty(defaultExcludedPatterns, ",")),
		BudgetSeconds:              30,
		AreaTimeoutSeconds:         15,
		OverviewDepth:              0,
		MaxChildren:                200,
		MinDisplayMiB:              0,
		LargeFileMiB:               100,
		IncludeLargeFilesByDefault: false,
		DumpMinSizeMB:              defaultMinSizeMB,
		DumpMinAgeDays:             defaultMinAgeDays,
		AppDetection:               true,
	}
}

// ToDumpConfig converts Settings into the Config struct expected by scanner.ScanDumps.
func (s Settings) ToDumpConfig() Config {
	return Config{
		ScanFolders:      append([]string(nil), s.DumpScanFolders...),
		MinAgeDays:       s.DumpMinAgeDays,
		MinSizeMB:        s.DumpMinSizeMB,
		ExcludedPatterns: append([]string(nil), s.ExcludedPatterns...),
		AppDetection:     s.AppDetection,
	}
}

// ValidateSettings checks that all numeric bounds and settings values are within safe operational ranges.
func ValidateSettings(s Settings) error {
	switch s.Language {
	case "", "auto", "en-US", "pt-BR":
	default:
		return fmt.Errorf("language %q must be one of auto, en-US, or pt-BR", s.Language)
	}
	if s.BudgetSeconds < minBudgetSeconds || s.BudgetSeconds > maxBudgetSeconds {
		return fmt.Errorf("budgetSeconds must be between %d and %d", minBudgetSeconds, maxBudgetSeconds)
	}
	if s.AreaTimeoutSeconds < minAreaTimeout || s.AreaTimeoutSeconds > maxAreaTimeout {
		return fmt.Errorf("areaTimeoutSeconds must be between %d and %d", minAreaTimeout, maxAreaTimeout)
	}
	if s.OverviewDepth != 0 && s.OverviewDepth != 1 {
		return fmt.Errorf("overviewDepth must be 0 or 1")
	}
	if s.MaxChildren < minMaxChildren || s.MaxChildren > maxMaxChildren {
		return fmt.Errorf("maxChildren must be between %d and %d", minMaxChildren, maxMaxChildren)
	}
	if s.MinDisplayMiB < 0 || s.MinDisplayMiB > maxMinDisplayMiB {
		return fmt.Errorf("minDisplayMiB must be between 0 and %d", maxMinDisplayMiB)
	}
	if s.LargeFileMiB < minLargeFileMiB || s.LargeFileMiB > maxLargeFileMiB {
		return fmt.Errorf("largeFileMiB must be between %d and %d", minLargeFileMiB, maxLargeFileMiB)
	}
	if s.DumpMinSizeMB < 0 || s.DumpMinSizeMB > maxDumpMinSizeMB {
		return fmt.Errorf("dumpMinSizeMB must be between 0 and %d", maxDumpMinSizeMB)
	}
	if s.DumpMinAgeDays < 0 || s.DumpMinAgeDays > maxDumpMinAgeDays {
		return fmt.Errorf("dumpMinAgeDays must be between 0 and %d", maxDumpMinAgeDays)
	}
	for _, p := range s.CustomRoots {
		if !filepath.IsAbs(p) {
			return fmt.Errorf("customRoots path %q must be absolute", p)
		}
	}
	for _, p := range s.DumpScanFolders {
		if !filepath.IsAbs(p) {
			return fmt.Errorf("dumpScanFolders path %q must be absolute", p)
		}
	}
	return nil
}

// LoadSettings reads settings.json if present, otherwise seeds defaults from legacy config.conf.
func LoadSettings(settingsPath, legacyConfigPath, homeDir string) (Settings, error) {
	cleanHome := resolveHome(homeDir)
	defaults := DefaultSettings(cleanHome)

	if strings.TrimSpace(settingsPath) != "" {
		raw, err := os.ReadFile(settingsPath)
		if err == nil {
			s := defaults
			if err := json.Unmarshal(raw, &s); err != nil {
				return Settings{}, fmt.Errorf("parse settings %q: %w", settingsPath, err)
			}
			s = normalizeSettings(s, cleanHome)
			if err := ValidateSettings(s); err != nil {
				return Settings{}, fmt.Errorf("invalid settings %q: %w", settingsPath, err)
			}
			return s, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return Settings{}, fmt.Errorf("read settings %q: %w", settingsPath, err)
		}
	}

	if strings.TrimSpace(legacyConfigPath) != "" {
		legacy, err := Load(legacyConfigPath, cleanHome)
		if err != nil {
			return Settings{}, err
		}
		defaults.DumpScanFolders = normalizePaths(legacy.ScanFolders, cleanHome)
		defaults.DumpMinAgeDays = legacy.MinAgeDays
		defaults.DumpMinSizeMB = legacy.MinSizeMB
		defaults.ExcludedPatterns = normalizeStrings(legacy.ExcludedPatterns)
		defaults.AppDetection = legacy.AppDetection
	}

	return normalizeSettings(defaults, cleanHome), nil
}

// SaveSettings normalizes, validates, and atomically writes settings to settingsPath.
func SaveSettings(settingsPath string, s Settings, homeDir string) (Settings, error) {
	if strings.TrimSpace(settingsPath) == "" {
		return Settings{}, errors.New("settings path is required")
	}
	cleanHome := resolveHome(homeDir)
	normalized := normalizeSettings(s, cleanHome)
	if err := ValidateSettings(normalized); err != nil {
		return Settings{}, err
	}

	dir := filepath.Dir(settingsPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Settings{}, fmt.Errorf("create settings dir %q: %w", dir, err)
	}

	payload, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return Settings{}, fmt.Errorf("marshal settings: %w", err)
	}
	payload = append(payload, '\n')

	tmpFile, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return Settings{}, fmt.Errorf("create temp settings file: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmpFile.Write(payload); err != nil {
		_ = tmpFile.Close()
		return Settings{}, fmt.Errorf("write temp settings: %w", err)
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return Settings{}, fmt.Errorf("sync temp settings: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return Settings{}, fmt.Errorf("close temp settings: %w", err)
	}
	if err := os.Rename(tmpPath, settingsPath); err != nil {
		return Settings{}, fmt.Errorf("commit settings %q: %w", settingsPath, err)
	}
	cleanup = false
	return normalized, nil
}

func resolveHome(homeDir string) string {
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

func normalizeSettings(s Settings, homeDir string) Settings {
	s.Language = strings.TrimSpace(s.Language)
	if s.Language == "" {
		s.Language = "auto"
	}
	s.CustomRoots = normalizePaths(s.CustomRoots, homeDir)
	s.DumpScanFolders = normalizePaths(s.DumpScanFolders, homeDir)
	if len(s.DumpScanFolders) == 0 && homeDir != "" {
		s.DumpScanFolders = []string{homeDir}
	}
	s.ExcludedPatterns = normalizeStrings(s.ExcludedPatterns)
	return s
}

func normalizePaths(paths []string, homeDir string) []string {
	out := make([]string, 0, len(paths))
	seen := make(map[string]struct{}, len(paths))
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if homeDir != "" {
			if p == "~" {
				p = homeDir
			} else if strings.HasPrefix(p, "~/") {
				p = filepath.Join(homeDir, p[2:])
			}
			p = expandHome(p, homeDir)
		}
		p = filepath.Clean(p)
		if _, dup := seen[p]; dup {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out
}

func normalizeStrings(items []string) []string {
	out := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, raw := range items {
		item := strings.TrimSpace(raw)
		if item == "" {
			continue
		}
		if _, dup := seen[item]; dup {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}
