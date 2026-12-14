package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadDefaultsWhenFileMissing(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.conf"), "/Users/alice")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}

	wantFolders := []string{"/Users/alice", "/tmp", "/var/tmp"}
	if !reflect.DeepEqual(cfg.ScanFolders, wantFolders) {
		t.Errorf("ScanFolders = %v, want %v", cfg.ScanFolders, wantFolders)
	}
	if cfg.MinAgeDays != 7 {
		t.Errorf("MinAgeDays = %d, want 7", cfg.MinAgeDays)
	}
	if cfg.MinSizeMB != 10 {
		t.Errorf("MinSizeMB = %d, want 10", cfg.MinSizeMB)
	}
	wantExcluded := []string{"node_modules", ".git"}
	if !reflect.DeepEqual(cfg.ExcludedPatterns, wantExcluded) {
		t.Errorf("ExcludedPatterns = %v, want %v", cfg.ExcludedPatterns, wantExcluded)
	}
	if !cfg.AppDetection {
		t.Errorf("AppDetection = %v, want true", cfg.AppDetection)
	}
}

func TestLoadOverridesAndExpandsHome(t *testing.T) {
	dir := t.TempDir()
	confPath := filepath.Join(dir, "config.conf")
	content := `# comment line
scan_folders=$HOME/work:/tmp

min_age_days=14
min_size_mb=50
excluded_patterns=dist,coverage,.cache
app_detection=disabled
unknown_key=ignored
`
	if err := os.WriteFile(confPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(confPath, "/Users/alice")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}

	wantFolders := []string{"/Users/alice/work", "/tmp"}
	if !reflect.DeepEqual(cfg.ScanFolders, wantFolders) {
		t.Errorf("ScanFolders = %v, want %v", cfg.ScanFolders, wantFolders)
	}
	if cfg.MinAgeDays != 14 {
		t.Errorf("MinAgeDays = %d, want 14", cfg.MinAgeDays)
	}
	if cfg.MinSizeMB != 50 {
		t.Errorf("MinSizeMB = %d, want 50", cfg.MinSizeMB)
	}
	wantExcluded := []string{"dist", "coverage", ".cache"}
	if !reflect.DeepEqual(cfg.ExcludedPatterns, wantExcluded) {
		t.Errorf("ExcludedPatterns = %v, want %v", cfg.ExcludedPatterns, wantExcluded)
	}
	if cfg.AppDetection {
		t.Errorf("AppDetection = %v, want false", cfg.AppDetection)
	}
}

func TestLoadPartialOverridesPreserveDefaults(t *testing.T) {
	dir := t.TempDir()
	confPath := filepath.Join(dir, "config.conf")
	if err := os.WriteFile(confPath, []byte("min_age_days=30\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(confPath, "/Users/bob")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}

	if cfg.MinAgeDays != 30 {
		t.Errorf("MinAgeDays = %d, want 30", cfg.MinAgeDays)
	}
	wantFolders := []string{"/Users/bob", "/tmp", "/var/tmp"}
	if !reflect.DeepEqual(cfg.ScanFolders, wantFolders) {
		t.Errorf("ScanFolders = %v, want %v", cfg.ScanFolders, wantFolders)
	}
	if cfg.MinSizeMB != 10 {
		t.Errorf("MinSizeMB = %d, want 10", cfg.MinSizeMB)
	}
	if !cfg.AppDetection {
		t.Errorf("AppDetection = %v, want true", cfg.AppDetection)
	}
}
