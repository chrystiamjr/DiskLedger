package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDefaultSettingsValues(t *testing.T) {
	s := DefaultSettings("/Users/alice")
	if s.Language != "auto" {
		t.Fatalf("Language = %q, want auto", s.Language)
	}
	if !s.Presets.Docker || !s.Presets.Simulators || !s.Presets.AIModels || !s.Presets.PackageStores ||
		!s.Presets.AgentWorktrees || !s.Presets.Applications || !s.Presets.BuildCaches ||
		!s.Presets.UserCaches || !s.Presets.PersonalFolders || !s.Presets.HprofDumps {
		t.Fatalf("expected all presets enabled by default, got %+v", s.Presets)
	}
	if s.BudgetSeconds != 30 || s.AreaTimeoutSeconds != 15 || s.OverviewDepth != 0 {
		t.Fatalf("unexpected timing/depth defaults: %+v", s)
	}
	if s.MaxChildren != 200 || s.MinDisplayMiB != 0 || s.LargeFileMiB != 100 || s.IncludeLargeFilesByDefault {
		t.Fatalf("unexpected size/limit defaults: %+v", s)
	}
	if s.DumpMinSizeMB != 10 || s.DumpMinAgeDays != 7 || !s.AppDetection {
		t.Fatalf("unexpected dump defaults: %+v", s)
	}
	wantFolders := []string{"/Users/alice", "/tmp", "/var/tmp"}
	if !reflect.DeepEqual(s.DumpScanFolders, wantFolders) {
		t.Fatalf("DumpScanFolders = %v, want %v", s.DumpScanFolders, wantFolders)
	}
	wantExcl := []string{"node_modules", ".git"}
	if !reflect.DeepEqual(s.ExcludedPatterns, wantExcl) {
		t.Fatalf("ExcludedPatterns = %v, want %v", s.ExcludedPatterns, wantExcl)
	}
	if len(s.CustomRoots) != 0 {
		t.Fatalf("expected empty CustomRoots, got %v", s.CustomRoots)
	}
}

func TestLoadSettingsSeedsFromLegacyConfigWhenJSONMissing(t *testing.T) {
	tmp := t.TempDir()
	legacyPath := filepath.Join(tmp, "config.conf")
	legacyBody := "scan_folders=$HOME/work:/tmp\nmin_age_days=21\nmin_size_mb=40\nexcluded_patterns=.git,dist\napp_detection=disabled\n"
	if err := os.WriteFile(legacyPath, []byte(legacyBody), 0o600); err != nil {
		t.Fatal(err)
	}

	s, err := LoadSettings(filepath.Join(tmp, "settings.json"), legacyPath, "/Users/alice")
	if err != nil {
		t.Fatalf("LoadSettings failed: %v", err)
	}
	if !reflect.DeepEqual(s.DumpScanFolders, []string{"/Users/alice/work", "/tmp"}) {
		t.Fatalf("DumpScanFolders = %v", s.DumpScanFolders)
	}
	if s.DumpMinAgeDays != 21 || s.DumpMinSizeMB != 40 || s.AppDetection {
		t.Fatalf("legacy overrides not applied: %+v", s)
	}
	if !reflect.DeepEqual(s.ExcludedPatterns, []string{".git", "dist"}) {
		t.Fatalf("ExcludedPatterns = %v", s.ExcludedPatterns)
	}
	if s.LargeFileMiB != 100 || s.BudgetSeconds != 30 {
		t.Fatalf("non-legacy defaults should be preserved: %+v", s)
	}
}

func TestSaveAndLoadSettingsRoundTrip(t *testing.T) {
	tmp := t.TempDir()
	settingsPath := filepath.Join(tmp, "nested", "settings.json")

	in := DefaultSettings("/Users/alice")
	in.Language = "en-US"
	in.Presets.Docker = false
	in.Presets.AIModels = false
	in.Presets.PersonalFolders = false
	in.CustomRoots = []string{"~/Movies", "/Users/alice/Android/Sdk", "~/Movies"}
	in.ExcludedPatterns = []string{"node_modules", ".git", "target"}
	in.BudgetSeconds = 60
	in.AreaTimeoutSeconds = 20
	in.OverviewDepth = 1
	in.MaxChildren = 300
	in.MinDisplayMiB = 25
	in.LargeFileMiB = 250
	in.IncludeLargeFilesByDefault = true
	in.DumpMinSizeMB = 50
	in.DumpMinAgeDays = 14
	in.AppDetection = false

	saved, err := SaveSettings(settingsPath, in, "/Users/alice")
	if err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}
	wantRoots := []string{"/Users/alice/Movies", "/Users/alice/Android/Sdk"}
	if !reflect.DeepEqual(saved.CustomRoots, wantRoots) {
		t.Fatalf("saved.CustomRoots = %v, want %v", saved.CustomRoots, wantRoots)
	}

	loaded, err := LoadSettings(settingsPath, "", "/Users/alice")
	if err != nil {
		t.Fatalf("LoadSettings failed: %v", err)
	}
	if !reflect.DeepEqual(loaded, saved) {
		t.Fatalf("round-trip mismatch:\ngot:  %+v\nwant: %+v", loaded, saved)
	}
}

func TestValidateSettingsRejectsInvalidBounds(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Settings)
	}{
		{"budget too low", func(s *Settings) { s.BudgetSeconds = 4 }},
		{"budget too high", func(s *Settings) { s.BudgetSeconds = 4000 }},
		{"timeout too low", func(s *Settings) { s.AreaTimeoutSeconds = 0 }},
		{"depth invalid", func(s *Settings) { s.OverviewDepth = 2 }},
		{"max children too low", func(s *Settings) { s.MaxChildren = 5 }},
		{"min display negative", func(s *Settings) { s.MinDisplayMiB = -1 }},
		{"min display too high", func(s *Settings) { s.MinDisplayMiB = maxMinDisplayMiB + 1 }},
		{"large file zero", func(s *Settings) { s.LargeFileMiB = 0 }},
		{"large file too high", func(s *Settings) { s.LargeFileMiB = maxLargeFileMiB + 1 }},
		{"dump min size negative", func(s *Settings) { s.DumpMinSizeMB = -1 }},
		{"dump min size too high", func(s *Settings) { s.DumpMinSizeMB = maxDumpMinSizeMB + 1 }},
		{"dump min age negative", func(s *Settings) { s.DumpMinAgeDays = -1 }},
		{"dump min age too high", func(s *Settings) { s.DumpMinAgeDays = maxDumpMinAgeDays + 1 }},
		{"relative custom root", func(s *Settings) { s.CustomRoots = []string{"relative/path"} }},
		{"relative dump scan folder", func(s *Settings) { s.DumpScanFolders = []string{"relative/dumps"} }},
		{"unsupported language", func(s *Settings) { s.Language = "fr-FR" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := DefaultSettings("/Users/alice")
			tc.mutate(&s)
			if err := ValidateSettings(s); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestLoadSettingsRejectsMalformedFiles(t *testing.T) {
	t.Run("malformed settings json", func(t *testing.T) {
		tmp := t.TempDir()
		settingsPath := filepath.Join(tmp, "settings.json")
		if err := os.WriteFile(settingsPath, []byte("{not valid json"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadSettings(settingsPath, "", "/Users/alice"); err == nil {
			t.Fatalf("expected error for malformed settings.json, got nil")
		}
	})

	t.Run("malformed legacy config", func(t *testing.T) {
		tmp := t.TempDir()
		legacyPath := filepath.Join(tmp, "config.conf")
		if err := os.WriteFile(legacyPath, []byte("min_age_days=not-a-number\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadSettings(filepath.Join(tmp, "missing.json"), legacyPath, "/Users/alice"); err == nil {
			t.Fatalf("expected error for malformed legacy config.conf, got nil")
		}
	})
}
