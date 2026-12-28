package classify

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// AIProvider identifies the local AI/LLM runtime or model cache ecosystem.
type AIProvider string

const (
	AIProviderNone        AIProvider = ""
	AIProviderOllama      AIProvider = "ollama"
	AIProviderHuggingFace AIProvider = "huggingface"
	AIProviderLMStudio    AIProvider = "lmstudio"
	AIProviderPyTorchMLX  AIProvider = "pytorch_mlx"

	launchctlLookupTimeout = 500 * time.Millisecond
)

// AIEnvConfig holds normalized absolute environment overrides for local AI/LLM caches.
type AIEnvConfig struct {
	OllamaModels          string
	OllamaLaunchctlModels string
	HFHubCache            string
	HFHome                string
	XDGCacheHome          string
	TorchHome             string
}

// HasOverrides reports whether any environment or launchctl override is populated.
func (e AIEnvConfig) HasOverrides() bool {
	return e.OllamaModels != "" ||
		e.OllamaLaunchctlModels != "" ||
		e.HFHubCache != "" ||
		e.HFHome != "" ||
		e.XDGCacheHome != "" ||
		e.TorchHome != ""
}

// AIRoot describes a discovered local AI/LLM storage path candidate.
type AIRoot struct {
	Path                string
	Provider            AIProvider
	IsOverride          bool
	LaunchctlOverridden bool
}

// AIMatch describes a path classification match for a local AI/LLM model or cache store.
type AIMatch struct {
	Provider            AIProvider
	IsHuggingFaceHub    bool
	IsOllamaOverride    bool
	LaunchctlOverridden bool
	Hint                string
	HintKey             string
	GuidedCommand       string
	GuidedCommands      []string
}

// LaunchctlLookupFunc queries a macOS launchd environment variable in read-only mode.
type LaunchctlLookupFunc func(ctx context.Context, key string) string

// ResolveProcessAIEnv reads AI/LLM directory overrides from the current process environment
// without spawning any subprocesses.
func ResolveProcessAIEnv(homeDir string) AIEnvConfig {
	return resolveAIEnvFromLookup(homeDir, os.Getenv, "")
}

// ResolveAIEnv reads AI/LLM directory overrides from the process environment and,
// on macOS, checks `launchctl getenv OLLAMA_MODELS` using launchctlFn (or defaultLaunchctlGetenv).
func ResolveAIEnv(ctx context.Context, homeDir string, launchctlFn LaunchctlLookupFunc) AIEnvConfig {
	if launchctlFn == nil {
		launchctlFn = defaultLaunchctlGetenv
	}
	launchctlOllama := launchctlFn(ctx, "OLLAMA_MODELS")
	return resolveAIEnvFromLookup(homeDir, os.Getenv, launchctlOllama)
}

func resolveAIEnvFromLookup(homeDir string, getenv func(string) string, launchctlOllama string) AIEnvConfig {
	cleanHome := cleanHomePath(homeDir)
	return AIEnvConfig{
		OllamaModels:          expandEnvAbsPath(getenv("OLLAMA_MODELS"), cleanHome),
		OllamaLaunchctlModels: expandEnvAbsPath(launchctlOllama, cleanHome),
		HFHubCache:            expandEnvAbsPath(getenv("HF_HUB_CACHE"), cleanHome),
		HFHome:                expandEnvAbsPath(getenv("HF_HOME"), cleanHome),
		XDGCacheHome:          expandEnvAbsPath(getenv("XDG_CACHE_HOME"), cleanHome),
		TorchHome:             expandEnvAbsPath(getenv("TORCH_HOME"), cleanHome),
	}
}

func defaultLaunchctlGetenv(ctx context.Context, key string) string {
	if runtime.GOOS != "darwin" || strings.TrimSpace(key) == "" {
		return ""
	}
	if ctx == nil {
		ctx = context.Background()
	}
	lookupCtx, cancel := context.WithTimeout(ctx, launchctlLookupTimeout)
	defer cancel()
	out, err := exec.CommandContext(lookupCtx, "launchctl", "getenv", key).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// ResolveAIRoots returns ordered, deduplicated candidate directories for local AI/LLM
// models and caches (Ollama, Hugging Face, LM Studio, and PyTorch/MLX).
// PyTorch/MLX candidates that overlap Hugging Face paths are deduplicated out so
// shared HF/MLX caches are never listed twice.
func ResolveAIRoots(homeDir string, env AIEnvConfig) []AIRoot {
	cleanHome := cleanHomePath(homeDir)
	env = normalizeAIEnv(env, cleanHome)

	seen := make(map[string]struct{})
	out := make([]AIRoot, 0, 8)
	addUnique := func(root AIRoot) {
		if root.Path == "" {
			return
		}
		if _, dup := seen[root.Path]; dup {
			return
		}
		seen[root.Path] = struct{}{}
		out = append(out, root)
	}

	// 1. Ollama (launchctl GUI override, shell env override, and default ~/.ollama/models).
	defaultOllama := ""
	if cleanHome != "" {
		defaultOllama = filepath.Join(cleanHome, ".ollama", "models")
	}
	if env.OllamaLaunchctlModels != "" {
		addUnique(AIRoot{
			Path:                env.OllamaLaunchctlModels,
			Provider:            AIProviderOllama,
			IsOverride:          defaultOllama == "" || env.OllamaLaunchctlModels != defaultOllama,
			LaunchctlOverridden: true,
		})
	}
	if env.OllamaModels != "" {
		addUnique(AIRoot{
			Path:       env.OllamaModels,
			Provider:   AIProviderOllama,
			IsOverride: defaultOllama == "" || env.OllamaModels != defaultOllama,
		})
	}
	if defaultOllama != "" {
		addUnique(AIRoot{
			Path:                defaultOllama,
			Provider:            AIProviderOllama,
			LaunchctlOverridden: env.OllamaLaunchctlModels != "" && env.OllamaLaunchctlModels != defaultOllama,
		})
	}

	// 2. Hugging Face Hub (also hosts MLX models by default).
	hfPaths := make([]string, 0, 4)
	addHF := func(path string, isOverride bool) {
		if path == "" {
			return
		}
		for _, existing := range hfPaths {
			if pathsOverlap(existing, path) {
				return
			}
		}
		hfPaths = append(hfPaths, path)
		addUnique(AIRoot{
			Path:       path,
			Provider:   AIProviderHuggingFace,
			IsOverride: isOverride,
		})
	}
	if env.HFHubCache != "" {
		addHF(env.HFHubCache, true)
	}
	if env.HFHome != "" {
		addHF(filepath.Join(env.HFHome, "hub"), true)
	}
	if env.XDGCacheHome != "" {
		addHF(filepath.Join(env.XDGCacheHome, "huggingface", "hub"), true)
	}
	if cleanHome != "" {
		addHF(filepath.Join(cleanHome, ".cache", "huggingface", "hub"), false)
	}

	// Keep HF home directories as overlap guards when deduplicating PyTorch/MLX.
	hfGuardPaths := append([]string(nil), hfPaths...)
	if env.HFHome != "" {
		hfGuardPaths = append(hfGuardPaths, env.HFHome)
	}
	if env.XDGCacheHome != "" {
		hfGuardPaths = append(hfGuardPaths, filepath.Join(env.XDGCacheHome, "huggingface"))
	}
	if cleanHome != "" {
		hfGuardPaths = append(hfGuardPaths, filepath.Join(cleanHome, ".cache", "huggingface"))
	}

	// 3. LM Studio (current ~/.lmstudio/models + legacy ~/.cache/lm-studio).
	if cleanHome != "" {
		addUnique(AIRoot{
			Path:     filepath.Join(cleanHome, ".lmstudio", "models"),
			Provider: AIProviderLMStudio,
		})
	}
	if env.XDGCacheHome != "" {
		addUnique(AIRoot{
			Path:       filepath.Join(env.XDGCacheHome, "lm-studio"),
			Provider:   AIProviderLMStudio,
			IsOverride: true,
		})
	}
	if cleanHome != "" {
		addUnique(AIRoot{
			Path:     filepath.Join(cleanHome, ".cache", "lm-studio"),
			Provider: AIProviderLMStudio,
		})
	}

	// 4. PyTorch / MLX (deduplicating any overlap with Hugging Face roots/homes).
	pytorchPaths := make([]string, 0, 4)
	addPyTorchMLX := func(path string, isOverride bool) {
		if path == "" {
			return
		}
		for _, hf := range hfGuardPaths {
			if pathsOverlap(hf, path) {
				return
			}
		}
		for _, existing := range pytorchPaths {
			if pathsOverlap(existing, path) {
				return
			}
		}
		pytorchPaths = append(pytorchPaths, path)
		addUnique(AIRoot{
			Path:       path,
			Provider:   AIProviderPyTorchMLX,
			IsOverride: isOverride,
		})
	}
	if env.TorchHome != "" {
		addPyTorchMLX(env.TorchHome, true)
	}
	if env.XDGCacheHome != "" {
		addPyTorchMLX(filepath.Join(env.XDGCacheHome, "torch"), true)
	}
	if cleanHome != "" {
		addPyTorchMLX(filepath.Join(cleanHome, ".cache", "torch"), false)
	}
	if env.XDGCacheHome != "" {
		addPyTorchMLX(filepath.Join(env.XDGCacheHome, "mlx"), true)
	}
	if cleanHome != "" {
		addPyTorchMLX(filepath.Join(cleanHome, ".cache", "mlx"), false)
	}

	return out
}

// MatchAIPath classifies a path against local AI/LLM stores using the current process environment.
func MatchAIPath(path, homeDir string) (AIMatch, bool) {
	return MatchAIPathWithEnv(path, homeDir, ResolveProcessAIEnv(homeDir))
}

// MatchAIPathWithEnv classifies a path against local AI/LLM stores using explicit env overrides.
func MatchAIPathWithEnv(path, homeDir string, env AIEnvConfig) (AIMatch, bool) {
	cleanPath := filepath.Clean(path)
	cleanHome := cleanHomePath(homeDir)
	env = normalizeAIEnv(env, cleanHome)

	// 1. Hugging Face Hub / Home (checked before PyTorch/MLX so shared caches always
	// receive Hugging Face's strict no-partial-quarantine protection).
	if isHFHubPath(cleanPath, cleanHome, env) {
		return huggingFaceMatch(true), true
	}
	if isHFHomePath(cleanPath, cleanHome, env) {
		return huggingFaceMatch(false), true
	}

	// 2. Ollama (launchctl override, env override, or ~/.ollama/models).
	if match, ok := matchOllamaPath(cleanPath, cleanHome, env); ok {
		return match, true
	}

	// 3. LM Studio (current ~/.lmstudio/models + legacy ~/.cache/lm-studio).
	if isLMStudioPath(cleanPath, cleanHome, env) {
		return AIMatch{
			Provider:       AIProviderLMStudio,
			Hint:           "Inspect local models in LM Studio (read-only)",
			HintKey:        "hint.ai_lmstudio",
			GuidedCommand:  "lms ls",
			GuidedCommands: []string{"lms ls"},
		}, true
	}

	// 4. PyTorch / MLX caches (non-overlapping with HF).
	if isMLXCachePath(cleanPath, cleanHome, env) {
		return AIMatch{
			Provider:       AIProviderPyTorchMLX,
			Hint:           "Inspect local PyTorch/MLX caches (read-only; MLX models also share Hugging Face Hub)",
			HintKey:        "hint.ai_pytorch",
			GuidedCommand:  "hf cache ls",
			GuidedCommands: []string{"hf cache ls", "hf cache rm --dry-run"},
		}, true
	}
	if isPyTorchPath(cleanPath, cleanHome, env) {
		cmd := `du -sh "${TORCH_HOME:-$HOME/.cache/torch}"`
		return AIMatch{
			Provider:       AIProviderPyTorchMLX,
			Hint:           "Inspect local PyTorch/MLX caches (read-only; MLX models also share Hugging Face Hub)",
			HintKey:        "hint.ai_pytorch",
			GuidedCommand:  cmd,
			GuidedCommands: []string{cmd},
		}, true
	}

	return AIMatch{}, false
}

func huggingFaceMatch(isHub bool) AIMatch {
	return AIMatch{
		Provider:         AIProviderHuggingFace,
		IsHuggingFaceHub: isHub,
		Hint:             "Inspect Hugging Face / MLX cache with hf cache ls; never partially quarantine inside hub (breaks blobs/symlinks)",
		HintKey:          "hint.ai_huggingface",
		GuidedCommand:    "hf cache ls",
		GuidedCommands:   []string{"hf cache ls", "hf cache rm --dry-run"},
	}
}

func isHFHubPath(cleanPath, cleanHome string, env AIEnvConfig) bool {
	if env.HFHubCache != "" && hasPrefixDir(cleanPath, env.HFHubCache) {
		return true
	}
	if env.HFHome != "" && hasPrefixDir(cleanPath, filepath.Join(env.HFHome, "hub")) {
		return true
	}
	if env.XDGCacheHome != "" && hasPrefixDir(cleanPath, filepath.Join(env.XDGCacheHome, "huggingface", "hub")) {
		return true
	}
	if cleanHome != "" && hasPrefixDir(cleanPath, filepath.Join(cleanHome, ".cache", "huggingface", "hub")) {
		return true
	}
	return hasSegment(cleanPath, "huggingface/hub")
}

func isHFHomePath(cleanPath, cleanHome string, env AIEnvConfig) bool {
	if env.HFHome != "" && cleanPath == env.HFHome {
		return true
	}
	if env.XDGCacheHome != "" && cleanPath == filepath.Join(env.XDGCacheHome, "huggingface") {
		return true
	}
	if cleanHome != "" && cleanPath == filepath.Join(cleanHome, ".cache", "huggingface") {
		return true
	}
	return strings.HasSuffix(cleanPath, "/.cache/huggingface")
}

func matchOllamaPath(cleanPath, cleanHome string, env AIEnvConfig) (AIMatch, bool) {
	defaultOllama := ""
	if cleanHome != "" {
		defaultOllama = filepath.Join(cleanHome, ".ollama", "models")
	}

	launchctlDiffers := env.OllamaLaunchctlModels != "" && (defaultOllama == "" || env.OllamaLaunchctlModels != defaultOllama)
	envDiffers := env.OllamaModels != "" && (defaultOllama == "" || env.OllamaModels != defaultOllama)

	matched := false
	isOverride := false
	launchctlOverridden := false

	switch {
	case env.OllamaLaunchctlModels != "" && hasPrefixDir(cleanPath, env.OllamaLaunchctlModels):
		matched = true
		isOverride = launchctlDiffers
		launchctlOverridden = launchctlDiffers
	case env.OllamaModels != "" && hasPrefixDir(cleanPath, env.OllamaModels):
		matched = true
		isOverride = envDiffers
		launchctlOverridden = launchctlDiffers
	case defaultOllama != "" && hasPrefixDir(cleanPath, defaultOllama):
		matched = true
		launchctlOverridden = launchctlDiffers
	case hasSegment(cleanPath, ".ollama/models"):
		matched = true
		launchctlOverridden = launchctlDiffers
	}

	if !matched {
		return AIMatch{}, false
	}

	if isOverride || launchctlOverridden {
		return AIMatch{
			Provider:            AIProviderOllama,
			IsOllamaOverride:    isOverride,
			LaunchctlOverridden: launchctlOverridden,
			Hint:                "Custom OLLAMA_MODELS directory detected; check launchctl setenv OLLAMA_MODELS for Ollama GUI and manage models with ollama rm",
			HintKey:             "hint.ai_ollama_override",
			GuidedCommand:       "ollama list",
			GuidedCommands:      []string{"ollama list", "ollama rm <model>", "launchctl getenv OLLAMA_MODELS"},
		}, true
	}

	return AIMatch{
		Provider:       AIProviderOllama,
		Hint:           "Inspect Ollama models with ollama list / ollama rm; check launchctl setenv OLLAMA_MODELS if Ollama GUI uses a custom directory",
		HintKey:        "hint.ai_ollama",
		GuidedCommand:  "ollama list",
		GuidedCommands: []string{"ollama list", "ollama rm <model>"},
	}, true
}

func isLMStudioPath(cleanPath, cleanHome string, env AIEnvConfig) bool {
	if cleanHome != "" {
		if hasPrefixDir(cleanPath, filepath.Join(cleanHome, ".lmstudio", "models")) {
			return true
		}
		if hasPrefixDir(cleanPath, filepath.Join(cleanHome, ".cache", "lm-studio")) {
			return true
		}
	}
	if env.XDGCacheHome != "" && hasPrefixDir(cleanPath, filepath.Join(env.XDGCacheHome, "lm-studio")) {
		return true
	}
	return hasSegment(cleanPath, ".lmstudio/models") || hasSegment(cleanPath, ".cache/lm-studio")
}

func isPyTorchPath(cleanPath, cleanHome string, env AIEnvConfig) bool {
	if env.TorchHome != "" && hasPrefixDir(cleanPath, env.TorchHome) {
		return true
	}
	if env.XDGCacheHome != "" && hasPrefixDir(cleanPath, filepath.Join(env.XDGCacheHome, "torch")) {
		return true
	}
	if cleanHome != "" && hasPrefixDir(cleanPath, filepath.Join(cleanHome, ".cache", "torch")) {
		return true
	}
	return hasSegment(cleanPath, ".cache/torch")
}

func isMLXCachePath(cleanPath, cleanHome string, env AIEnvConfig) bool {
	if env.XDGCacheHome != "" && hasPrefixDir(cleanPath, filepath.Join(env.XDGCacheHome, "mlx")) {
		return true
	}
	if cleanHome != "" && hasPrefixDir(cleanPath, filepath.Join(cleanHome, ".cache", "mlx")) {
		return true
	}
	return hasSegment(cleanPath, ".cache/mlx")
}

func cleanHomePath(homeDir string) string {
	trimmed := strings.TrimSpace(homeDir)
	if trimmed == "" {
		return ""
	}
	return filepath.Clean(trimmed)
}

func normalizeAIEnv(env AIEnvConfig, cleanHome string) AIEnvConfig {
	return AIEnvConfig{
		OllamaModels:          expandEnvAbsPath(env.OllamaModels, cleanHome),
		OllamaLaunchctlModels: expandEnvAbsPath(env.OllamaLaunchctlModels, cleanHome),
		HFHubCache:            expandEnvAbsPath(env.HFHubCache, cleanHome),
		HFHome:                expandEnvAbsPath(env.HFHome, cleanHome),
		XDGCacheHome:          expandEnvAbsPath(env.XDGCacheHome, cleanHome),
		TorchHome:             expandEnvAbsPath(env.TorchHome, cleanHome),
	}
}

func expandEnvAbsPath(raw, cleanHome string) string {
	p := strings.TrimSpace(raw)
	if p == "" {
		return ""
	}
	if cleanHome != "" {
		switch {
		case p == "~":
			p = cleanHome
		case strings.HasPrefix(p, "~/"):
			p = filepath.Join(cleanHome, p[2:])
		}
		p = strings.ReplaceAll(p, "$HOME", cleanHome)
	}
	clean := filepath.Clean(p)
	if !filepath.IsAbs(clean) {
		return ""
	}
	return clean
}

func pathsOverlap(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return hasPrefixDir(a, b) || hasPrefixDir(b, a)
}
