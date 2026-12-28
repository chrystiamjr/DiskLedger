package scanner

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/envolvosystems/heap-sweeper/internal/classify"
	"github.com/envolvosystems/heap-sweeper/internal/config"
	"github.com/envolvosystems/heap-sweeper/internal/policy"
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
	s.Presets.AIModels = false
	s.Presets.Applications = false
	s.Presets.UserCaches = false
	s.Presets.PersonalFolders = false
	s.Presets.BuildCaches = true
	s.CustomRoots = []string{"~/CustomMedia", customDir}

	roots := RootsForSettingsWithEnv(home, s, classify.AIEnvConfig{})
	want := []string{gradleDir, customDir}
	if !reflect.DeepEqual(roots, want) {
		t.Fatalf("RootsForSettingsWithEnv = %v, want %v", roots, want)
	}
}

func TestRootsForSettingsWithEnvAIModelsAndOverviewClassification(t *testing.T) {
	home := t.TempDir()
	ollamaOverride := filepath.Join(home, "custom-ollama")
	ollamaDefault := filepath.Join(home, ".ollama", "models")
	hfHub := filepath.Join(home, ".cache", "huggingface", "hub")
	lmStudio := filepath.Join(home, ".lmstudio", "models")
	lmStudioLegacy := filepath.Join(home, ".cache", "lm-studio")
	torchDir := filepath.Join(home, ".cache", "torch")

	for _, dir := range []string{ollamaOverride, ollamaDefault, hfHub, lmStudio, lmStudioLegacy, torchDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "weights.bin"), make([]byte, 8192), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	env := classify.AIEnvConfig{
		OllamaLaunchctlModels: ollamaOverride,
		TorchHome:             hfHub, // overlaps HF hub -> deduplicated out
	}

	s := config.DefaultSettings(home)
	s.Presets = config.PresetToggles{AIModels: true}

	roots := RootsForSettingsWithEnv(home, s, env)
	want := []string{ollamaOverride, ollamaDefault, hfHub, lmStudio, lmStudioLegacy, torchDir}
	if !reflect.DeepEqual(roots, want) {
		t.Fatalf("RootsForSettingsWithEnv = %v, want %v", roots, want)
	}

	obs, err := Overview(context.Background(), roots, Options{
		HomeDir: home,
		AIEnv:   &env,
	}, nil, nil)
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	if len(obs) != len(want) {
		t.Fatalf("len(obs) = %d, want %d", len(obs), len(want))
	}

	byPath := make(map[string]Observation, len(obs))
	for _, item := range obs {
		byPath[item.Path] = item
		if item.Category != classify.AIModels {
			t.Errorf("obs %q Category = %q, want %q", item.Path, item.Category, classify.AIModels)
		}
		if item.ActionMode != policy.ModeGuided || item.Eligible {
			t.Errorf("obs %q must be guided & non-eligible, got mode=%q eligible=%v", item.Path, item.ActionMode, item.Eligible)
		}
	}

	if got := byPath[ollamaOverride].HintKey; got != "hint.ai_ollama_override" {
		t.Errorf("ollamaOverride HintKey = %q, want hint.ai_ollama_override", got)
	}
	if got := byPath[hfHub].GuidedCommands; !reflect.DeepEqual(got, []string{"hf cache ls", "hf cache rm --dry-run"}) {
		t.Errorf("hfHub GuidedCommands = %v", got)
	}

	// InspectRoot inside HF hub must keep nested files guided and non-eligible.
	children, err := InspectRoot(context.Background(), hfHub, Options{
		HomeDir:      home,
		IncludeFiles: true,
		MinFileBytes: 1,
		AIEnv:        &env,
	}, nil, nil)
	if err != nil {
		t.Fatalf("InspectRoot(hfHub): %v", err)
	}
	if len(children) == 0 {
		t.Fatalf("expected child observations inside hfHub")
	}
	for _, child := range children {
		if child.Eligible || child.ActionMode != policy.ModeGuided {
			t.Errorf("HF child %q must never be eligible for quarantine, got mode=%q eligible=%v", child.Path, child.ActionMode, child.Eligible)
		}
	}
}
