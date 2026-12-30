package classify

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
)

func TestResolveAIRootsOverridesAndDeduplication(t *testing.T) {
	home := "/Users/alice"

	t.Run("default paths without env overrides", func(t *testing.T) {
		roots := ResolveAIRoots(home, AIEnvConfig{})
		gotPaths := make([]string, 0, len(roots))
		for _, r := range roots {
			gotPaths = append(gotPaths, r.Path)
		}
		want := []string{
			"/Users/alice/.ollama/models",
			"/Users/alice/.cache/huggingface/hub",
			"/Users/alice/.lmstudio/models",
			"/Users/alice/.cache/lm-studio",
			"/Users/alice/.cache/torch",
			"/Users/alice/.cache/mlx",
		}
		if !reflect.DeepEqual(gotPaths, want) {
			t.Fatalf("ResolveAIRoots = %v, want %v", gotPaths, want)
		}
	})

	t.Run("deduplicates TORCH_HOME and HF_HOME overlaps with HF_HUB_CACHE", func(t *testing.T) {
		env := AIEnvConfig{
			OllamaLaunchctlModels: "~/custom-ollama",
			OllamaModels:          "$HOME/custom-ollama", // identical after expansion -> deduplicated
			HFHubCache:            "/Volumes/AI/hf/hub",
			HFHome:                "/Volumes/AI/hf",     // HFHome/hub equals HFHubCache -> deduplicated
			TorchHome:             "/Volumes/AI/hf/hub", // overlaps HF -> deduplicated out
		}
		roots := ResolveAIRoots(home, env)

		var gotPaths []string
		var ollamaLaunchctlFlag bool
		for _, r := range roots {
			gotPaths = append(gotPaths, r.Path)
			if r.Path == "/Users/alice/custom-ollama" {
				ollamaLaunchctlFlag = r.LaunchctlOverridden && r.IsOverride
			}
		}

		if !ollamaLaunchctlFlag {
			t.Fatalf("expected custom Ollama root to preserve LaunchctlOverridden && IsOverride, got %+v", roots)
		}

		wantPrefix := []string{
			"/Users/alice/custom-ollama",
			"/Users/alice/.ollama/models",
			"/Volumes/AI/hf/hub",
			"/Users/alice/.cache/huggingface/hub",
			"/Users/alice/.lmstudio/models",
			"/Users/alice/.cache/lm-studio",
			"/Users/alice/.cache/torch",
			"/Users/alice/.cache/mlx",
		}
		if !reflect.DeepEqual(gotPaths, wantPrefix) {
			t.Fatalf("ResolveAIRoots = %v, want %v", gotPaths, wantPrefix)
		}
	})

	t.Run("deduplicates TORCH_HOME nested inside HF_HOME and ignores relative env paths", func(t *testing.T) {
		env := AIEnvConfig{
			HFHome:       "/Volumes/AI/hf-home",
			TorchHome:    "/Volumes/AI/hf-home/hub/torch-sub",
			OllamaModels: "relative/not-allowed",
			XDGCacheHome: "/Users/alice/.xdg-cache",
		}
		roots := ResolveAIRoots(home, env)
		for _, r := range roots {
			if r.Path == "/Volumes/AI/hf-home/hub/torch-sub" {
				t.Fatalf("expected overlapping TORCH_HOME inside HF_HOME to be deduplicated, got %+v", roots)
			}
			if r.Path == "relative/not-allowed" {
				t.Fatalf("expected relative OLLAMA_MODELS to be ignored, got %+v", roots)
			}
		}
		var foundXdgTorch bool
		for _, r := range roots {
			if r.Path == "/Users/alice/.xdg-cache/torch" {
				foundXdgTorch = true
			}
		}
		if !foundXdgTorch {
			t.Fatalf("expected XDG_CACHE_HOME/torch to be included, got %+v", roots)
		}
	})
}

func TestPathWithEnvClassifiesAIModelsAndPrecedence(t *testing.T) {
	home := "/Users/alice"

	t.Run("Hugging Face hub and descendants", func(t *testing.T) {
		paths := []string{
			"/Users/alice/.cache/huggingface/hub",
			"/Users/alice/.cache/huggingface/hub/models--meta-llama--Llama-3",
			"/Users/alice/.cache/huggingface/hub/models--meta-llama--Llama-3/blobs/sha256abc",
			"/Users/alice/.cache/huggingface/hub/models--meta-llama--Llama-3/snapshots/rev1/model.safetensors",
			"/Users/alice/.cache/huggingface",
		}
		for _, p := range paths {
			res := PathWithEnvConfig(p, home, EnvConfig{})
			if res.Category != AIModels {
				t.Errorf("Path(%q).Category = %q, want %q", p, res.Category, AIModels)
			}
			if res.HintKey != "hint.ai_huggingface" {
				t.Errorf("Path(%q).HintKey = %q, want hint.ai_huggingface", p, res.HintKey)
			}
			if res.GuidedCommand != "hf cache ls" {
				t.Errorf("Path(%q).GuidedCommand = %q, want hf cache ls", p, res.GuidedCommand)
			}
			wantCmds := []string{"hf cache ls", "hf cache rm --dry-run"}
			if !reflect.DeepEqual(res.GuidedCommands, wantCmds) {
				t.Errorf("Path(%q).GuidedCommands = %v, want %v", p, res.GuidedCommands, wantCmds)
			}
		}
	})

	t.Run("Ollama default vs launchctl override", func(t *testing.T) {
		defRes := PathWithEnvConfig("/Users/alice/.ollama/models/blobs/sha256-1", home, EnvConfig{})
		if defRes.Category != AIModels || defRes.HintKey != "hint.ai_ollama" {
			t.Fatalf("default Ollama = %+v", defRes)
		}
		wantDefaultCmds := []string{"ollama list", "ollama rm <model>"}
		if !reflect.DeepEqual(defRes.GuidedCommands, wantDefaultCmds) {
			t.Fatalf("default Ollama commands = %v, want %v", defRes.GuidedCommands, wantDefaultCmds)
		}

		overrideEnv := EnvConfig{AI: AIEnvConfig{OllamaLaunchctlModels: "/Volumes/Data/ollama-models"}}
		ovRes := PathWithEnvConfig("/Volumes/Data/ollama-models/manifests/registry", home, overrideEnv)
		if ovRes.Category != AIModels || ovRes.HintKey != "hint.ai_ollama_override" {
			t.Fatalf("override Ollama = %+v", ovRes)
		}
		wantOvCmds := []string{"ollama list", "ollama rm <model>", "launchctl getenv OLLAMA_MODELS"}
		if !reflect.DeepEqual(ovRes.GuidedCommands, wantOvCmds) {
			t.Fatalf("override Ollama commands = %v, want %v", ovRes.GuidedCommands, wantOvCmds)
		}

		// Default path should also surface override alert when launchctl points elsewhere.
		defaultWithLaunchctl := PathWithEnvConfig("/Users/alice/.ollama/models", home, overrideEnv)
		if defaultWithLaunchctl.HintKey != "hint.ai_ollama_override" {
			t.Fatalf("expected hint.ai_ollama_override when launchctl differs, got %+v", defaultWithLaunchctl)
		}
	})

	t.Run("LM Studio current and legacy", func(t *testing.T) {
		for _, p := range []string{
			"/Users/alice/.lmstudio/models/lmstudio-community/model.gguf",
			"/Users/alice/.cache/lm-studio/models/model.gguf",
		} {
			res := PathWithEnvConfig(p, home, EnvConfig{})
			if res.Category != AIModels || res.HintKey != "hint.ai_lmstudio" || res.GuidedCommand != "lms ls" {
				t.Fatalf("LM Studio path %q = %+v", p, res)
			}
		}
	})

	t.Run("PyTorch and MLX caches", func(t *testing.T) {
		torchRes := PathWithEnvConfig("/Users/alice/.cache/torch/hub/checkpoints/resnet.pth", home, EnvConfig{})
		if torchRes.Category != AIModels || torchRes.HintKey != "hint.ai_pytorch" {
			t.Fatalf("PyTorch default = %+v", torchRes)
		}

		customTorch := PathWithEnvConfig("/data/torch/hub", home, EnvConfig{AI: AIEnvConfig{TorchHome: "/data/torch"}})
		if customTorch.Category != AIModels || customTorch.HintKey != "hint.ai_pytorch" {
			t.Fatalf("TORCH_HOME override = %+v", customTorch)
		}

		// Overlapping TORCH_HOME == HF_HUB_CACHE must classify as Hugging Face (stricter protection).
		overlapRes := PathWithEnvConfig("/data/shared/models", home, EnvConfig{
			AI: AIEnvConfig{
				HFHubCache: "/data/shared",
				TorchHome:  "/data/shared",
			},
		})
		if overlapRes.HintKey != "hint.ai_huggingface" {
			t.Fatalf("expected HF precedence over TORCH_HOME overlap, got %+v", overlapRes)
		}

		mlxRes := PathWithEnvConfig("/Users/alice/.cache/mlx/model", home, EnvConfig{})
		if mlxRes.Category != AIModels || mlxRes.HintKey != "hint.ai_pytorch" || mlxRes.GuidedCommand != "hf cache ls" {
			t.Fatalf("MLX cache = %+v", mlxRes)
		}
	})

	t.Run("git metadata and system paths keep highest precedence", func(t *testing.T) {
		gitInHF := PathWithEnvConfig("/Users/alice/.cache/huggingface/hub/.git", home, EnvConfig{})
		if gitInHF.Category != RepositoryMetadata {
			t.Fatalf(".git must keep RepositoryMetadata precedence, got %+v", gitInHF)
		}
		sysOverride := PathWithEnvConfig("/System/Library/CoreServices", home, EnvConfig{AI: AIEnvConfig{OllamaModels: "/System"}})
		if sysOverride.Category != System {
			t.Fatalf("/System must keep System precedence, got %+v", sysOverride)
		}
	})
}

func TestResolveAIEnvReadsProcessEnvAndLaunchctlFn(t *testing.T) {
	home := t.TempDir()
	t.Setenv("OLLAMA_MODELS", "~/ollama-env")
	t.Setenv("HF_HOME", "$HOME/hf-home")
	t.Setenv("HF_HUB_CACHE", filepath.Join(home, "hf-hub"))
	t.Setenv("TORCH_HOME", filepath.Join(home, "torch-home"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "xdg"))

	proc := ResolveProcessAIEnv(home)
	if !proc.HasOverrides() {
		t.Fatalf("expected HasOverrides = true")
	}
	if proc.OllamaModels != filepath.Join(home, "ollama-env") {
		t.Fatalf("OllamaModels = %q", proc.OllamaModels)
	}
	if proc.HFHome != filepath.Join(home, "hf-home") {
		t.Fatalf("HFHome = %q", proc.HFHome)
	}

	env := ResolveAIEnv(context.Background(), home, func(_ context.Context, key string) string {
		if key == "OLLAMA_MODELS" {
			return filepath.Join(home, "ollama-launchctl")
		}
		return ""
	})
	if env.OllamaLaunchctlModels != filepath.Join(home, "ollama-launchctl") {
		t.Fatalf("OllamaLaunchctlModels = %q", env.OllamaLaunchctlModels)
	}

	unified := EnvConfig{
		AI: AIEnvConfig{
			OllamaModels: "${HOME}/ollama-env",
			TorchHome:    "relative/ignored",
		},
		Packages: PackageStoreEnvConfig{
			UVCacheDir: "~/uv-cache",
		},
	}.Normalize(home)
	if unified.AI.OllamaModels != filepath.Join(home, "ollama-env") || unified.AI.TorchHome != "" {
		t.Fatalf("EnvConfig.Normalize AI = %+v", unified.AI)
	}
	if unified.Packages.UVCacheDir != filepath.Join(home, "uv-cache") {
		t.Fatalf("EnvConfig.Normalize Packages = %+v", unified.Packages)
	}
	resolved := unified.ResolveSymlinks()
	if resolved.AI.OllamaModels == "" || resolved.Packages.UVCacheDir == "" {
		t.Fatalf("EnvConfig.ResolveSymlinks cleared non-existent paths: %+v", resolved)
	}
}
