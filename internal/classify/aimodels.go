package classify

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/envolvosystems/heap-sweeper/internal/safepath"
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

// Normalize expands home prefixes and drops non-absolute override paths.
func (e AIEnvConfig) Normalize(homeDir string) AIEnvConfig {
	cleanHome := cleanHomePath(homeDir)
	return AIEnvConfig{
		OllamaModels:          expandEnvAbsPath(e.OllamaModels, cleanHome),
		OllamaLaunchctlModels: expandEnvAbsPath(e.OllamaLaunchctlModels, cleanHome),
		HFHubCache:            expandEnvAbsPath(e.HFHubCache, cleanHome),
		HFHome:                expandEnvAbsPath(e.HFHome, cleanHome),
		XDGCacheHome:          expandEnvAbsPath(e.XDGCacheHome, cleanHome),
		TorchHome:             expandEnvAbsPath(e.TorchHome, cleanHome),
	}
}

// ResolveSymlinks canonicalizes any existing symlinked AI/LLM override paths.
func (e AIEnvConfig) ResolveSymlinks() AIEnvConfig {
	return AIEnvConfig{
		OllamaModels:          resolveSymlinkPath(e.OllamaModels),
		OllamaLaunchctlModels: resolveSymlinkPath(e.OllamaLaunchctlModels),
		HFHubCache:            resolveSymlinkPath(e.HFHubCache),
		HFHome:                resolveSymlinkPath(e.HFHome),
		XDGCacheHome:          resolveSymlinkPath(e.XDGCacheHome),
		TorchHome:             resolveSymlinkPath(e.TorchHome),
	}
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
	env = env.Normalize(cleanHome)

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
	for _, cand := range hfHubCandidates(cleanHome, env) {
		if hasOverlap(hfPaths, cand.path) {
			continue
		}
		hfPaths = append(hfPaths, cand.path)
		addUnique(AIRoot{
			Path:       cand.path,
			Provider:   AIProviderHuggingFace,
			IsOverride: cand.isOverride,
		})
	}

	// Keep HF home directories as overlap guards when deduplicating PyTorch/MLX.
	hfGuardPaths := append(append([]string(nil), hfPaths...), hfHomeCandidates(cleanHome, env)...)

	// 3. LM Studio (current ~/.lmstudio/models + legacy ~/.cache/lm-studio).
	for _, cand := range lmStudioCandidates(cleanHome, env) {
		addUnique(AIRoot{
			Path:       cand.path,
			Provider:   AIProviderLMStudio,
			IsOverride: cand.isOverride,
		})
	}

	// 4. PyTorch / MLX (deduplicating any overlap with Hugging Face roots/homes).
	pytorchPaths := make([]string, 0, 4)
	for _, cand := range append(pytorchCandidates(cleanHome, env), mlxCandidates(cleanHome, env)...) {
		if hasOverlap(hfGuardPaths, cand.path) || hasOverlap(pytorchPaths, cand.path) {
			continue
		}
		pytorchPaths = append(pytorchPaths, cand.path)
		addUnique(AIRoot{
			Path:       cand.path,
			Provider:   AIProviderPyTorchMLX,
			IsOverride: cand.isOverride,
		})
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
	env = env.Normalize(cleanHome)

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

type aiPathCandidate struct {
	path       string
	isOverride bool
}

func hfHubCandidates(cleanHome string, env AIEnvConfig) []aiPathCandidate {
	out := make([]aiPathCandidate, 0, 4)
	if env.HFHubCache != "" {
		out = append(out, aiPathCandidate{path: env.HFHubCache, isOverride: true})
	}
	if env.HFHome != "" {
		out = append(out, aiPathCandidate{path: filepath.Join(env.HFHome, "hub"), isOverride: true})
	}
	if env.XDGCacheHome != "" {
		out = append(out, aiPathCandidate{path: filepath.Join(env.XDGCacheHome, "huggingface", "hub"), isOverride: true})
	}
	if cleanHome != "" {
		out = append(out, aiPathCandidate{path: filepath.Join(cleanHome, ".cache", "huggingface", "hub")})
	}
	return out
}

func hfHomeCandidates(cleanHome string, env AIEnvConfig) []string {
	out := make([]string, 0, 3)
	if env.HFHome != "" {
		out = append(out, env.HFHome)
	}
	if env.XDGCacheHome != "" {
		out = append(out, filepath.Join(env.XDGCacheHome, "huggingface"))
	}
	if cleanHome != "" {
		out = append(out, filepath.Join(cleanHome, ".cache", "huggingface"))
	}
	return out
}

func lmStudioCandidates(cleanHome string, env AIEnvConfig) []aiPathCandidate {
	out := make([]aiPathCandidate, 0, 3)
	if cleanHome != "" {
		out = append(out, aiPathCandidate{path: filepath.Join(cleanHome, ".lmstudio", "models")})
	}
	if env.XDGCacheHome != "" {
		out = append(out, aiPathCandidate{path: filepath.Join(env.XDGCacheHome, "lm-studio"), isOverride: true})
	}
	if cleanHome != "" {
		out = append(out, aiPathCandidate{path: filepath.Join(cleanHome, ".cache", "lm-studio")})
	}
	return out
}

func pytorchCandidates(cleanHome string, env AIEnvConfig) []aiPathCandidate {
	out := make([]aiPathCandidate, 0, 3)
	if env.TorchHome != "" {
		out = append(out, aiPathCandidate{path: env.TorchHome, isOverride: true})
	}
	if env.XDGCacheHome != "" {
		out = append(out, aiPathCandidate{path: filepath.Join(env.XDGCacheHome, "torch"), isOverride: true})
	}
	if cleanHome != "" {
		out = append(out, aiPathCandidate{path: filepath.Join(cleanHome, ".cache", "torch")})
	}
	return out
}

func mlxCandidates(cleanHome string, env AIEnvConfig) []aiPathCandidate {
	out := make([]aiPathCandidate, 0, 2)
	if env.XDGCacheHome != "" {
		out = append(out, aiPathCandidate{path: filepath.Join(env.XDGCacheHome, "mlx"), isOverride: true})
	}
	if cleanHome != "" {
		out = append(out, aiPathCandidate{path: filepath.Join(cleanHome, ".cache", "mlx")})
	}
	return out
}

func matchesAnyAICandidate(cleanPath string, candidates []aiPathCandidate) bool {
	for _, cand := range candidates {
		if hasPrefixDir(cleanPath, cand.path) {
			return true
		}
	}
	return false
}

func hasOverlap(paths []string, target string) bool {
	for _, existing := range paths {
		if safepath.PathsOverlap(existing, target) {
			return true
		}
	}
	return false
}

func isHFHubPath(cleanPath, cleanHome string, env AIEnvConfig) bool {
	if matchesAnyAICandidate(cleanPath, hfHubCandidates(cleanHome, env)) {
		return true
	}
	return hasSegment(cleanPath, "huggingface/hub")
}

func isHFHomePath(cleanPath, cleanHome string, env AIEnvConfig) bool {
	for _, homeCandidate := range hfHomeCandidates(cleanHome, env) {
		if cleanPath == homeCandidate {
			return true
		}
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
	if matchesAnyAICandidate(cleanPath, lmStudioCandidates(cleanHome, env)) {
		return true
	}
	return hasSegment(cleanPath, ".lmstudio/models") || hasSegment(cleanPath, ".cache/lm-studio")
}

func isPyTorchPath(cleanPath, cleanHome string, env AIEnvConfig) bool {
	if matchesAnyAICandidate(cleanPath, pytorchCandidates(cleanHome, env)) {
		return true
	}
	return hasSegment(cleanPath, ".cache/torch")
}

func isMLXCachePath(cleanPath, cleanHome string, env AIEnvConfig) bool {
	if matchesAnyAICandidate(cleanPath, mlxCandidates(cleanHome, env)) {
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

func expandEnvAbsPath(raw, cleanHome string) string {
	p := safepath.ExpandHome(raw, cleanHome)
	if p == "" {
		return ""
	}
	clean := filepath.Clean(p)
	if !filepath.IsAbs(clean) {
		return ""
	}
	return clean
}

func resolveSymlinkPath(p string) string {
	if p == "" {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return resolved
	}
	return p
}
