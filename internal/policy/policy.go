package policy

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/envolvosystems/heap-sweeper/internal/classify"
	"github.com/envolvosystems/heap-sweeper/internal/safepath"
)

// ActionMode defines what action the UI and backend permit for a path.
type ActionMode string

const (
	ModeQuarantine ActionMode = "quarantine"
	ModeGuided     ActionMode = "guided"
	ModeReadOnly   ActionMode = "readonly"
)

// Decision is the backend safety authority verdict for a filesystem path.
type Decision struct {
	Mode              ActionMode `json:"mode"`
	Eligible          bool       `json:"eligible"`
	Reason            string     `json:"reason"`
	GuidedCommand     string     `json:"guidedCommand"`
	GuidedCommands    []string   `json:"guidedCommands,omitempty"`
	CriticalProtected bool       `json:"criticalProtected,omitempty"`
	IsVirtualDisk     bool       `json:"isVirtualDisk,omitempty"`
	NoticeKey         string     `json:"noticeKey,omitempty"`
	NoticeSeverity    string     `json:"noticeSeverity,omitempty"`
}

const (
	maxDescendantDepth   = 4
	maxDescendantEntries = 10000
)

var protectedSystemPrefixes = []string{
	"/System",
	"/private/var/vm",
	"/var/vm",
	"/proc",
	"/sys",
	"/dev",
}

var protectedTopLevelHomeDirs = []string{
	"Downloads",
	"Documents",
	"Desktop",
	"Movies",
	"Pictures",
	"Music",
	"Workspace",
	"Library",
	"Library/Caches",
	".local",
}

// Evaluate performs a fast metadata/path-only safety check for UI display.
// GuidedCommand and GuidedCommands are propagated strictly when Mode == ModeGuided.
func Evaluate(path, kind, homeDir string) Decision {
	return EvaluateWithEnvConfig(path, kind, homeDir, classify.ResolveProcessEnv(homeDir))
}

// EvaluateWithEnv performs a fast metadata/path-only safety check using explicit AI/LLM env overrides.
func EvaluateWithEnv(path, kind, homeDir string, aiEnv classify.AIEnvConfig) Decision {
	return EvaluateWithEnvConfig(path, kind, homeDir, classify.EnvConfig{
		AI:       aiEnv,
		Packages: classify.ResolveProcessPackageStoreEnv(homeDir),
	})
}

// EvaluateWithEnvConfig performs a single-pass metadata/path safety check using unified ecosystem overrides.
func EvaluateWithEnvConfig(path, kind, homeDir string, env classify.EnvConfig) Decision {
	cleanPath, cleanHome, deny := normalizeAndValidate(path, homeDir)
	if deny != nil {
		return *deny
	}
	cls := classify.PathWithEnvConfig(cleanPath, cleanHome, env)
	return EvaluateClassified(cleanPath, kind, cleanHome, cls)
}

// EvaluateClassified produces the backend safety decision from a pre-computed classify.Result
// without re-running ecosystem path matchers.
func EvaluateClassified(path, kind, homeDir string, cls classify.Result) Decision {
	cleanPath, cleanHome, deny := normalizeAndValidate(path, homeDir)
	if deny != nil {
		return *deny
	}

	if kind == "symlink" {
		return denyReadOnly("symlinks are not eligible for quarantine")
	}
	if kind == "mount" && cls.Guided != nil && cls.Guided.IsVirtualMount {
		return denyContainerOrXcode(*cls.Guided)
	}
	if kind != "file" && kind != "directory" {
		return denyReadOnly(fmt.Sprintf("unsupported entry kind %q is not eligible for quarantine", kind))
	}

	if cleanPath == "/" {
		return denyReadOnly("filesystem root cannot be modified")
	}
	if isVolumeRoot(cleanPath) {
		return denyReadOnly("volume root cannot be modified")
	}
	if cleanHome != "" && cleanPath == cleanHome {
		return denyReadOnly("home directory cannot be modified")
	}

	segments := pathSegments(cleanPath)

	// Highest precedence: repository metadata (.git) is strictly read-only.
	if hasExactSegment(segments, ".git") || cls.Category == classify.RepositoryMetadata {
		d := denyReadOnly("repository metadata (.git) is protected")
		d.CriticalProtected = true
		d.NoticeKey = "warn.git"
		d.NoticeSeverity = "danger"
		return d
	}

	// OS-critical system paths are strictly read-only with no guided command.
	if matchesAnyPrefixDir(cleanPath, protectedSystemPrefixes) || cls.Category == classify.System {
		d := denyReadOnly("system path is protected")
		d.CriticalProtected = true
		d.NoticeKey = "warn.system"
		d.NoticeSeverity = "danger"
		return d
	}

	// External-tool-managed areas: block direct quarantine and offer guided inspection.
	if cls.Guided != nil {
		return denyContainerOrXcode(*cls.Guided)
	}
	if hasQcow2Marker(segments) || cls.Category == classify.VirtualDisk {
		d := denyGuided("virtual disk image (.qcow2) must be managed in its VM tool", "")
		d.CriticalProtected = true
		d.IsVirtualDisk = true
		d.NoticeKey = "warn.vm"
		d.NoticeSeverity = "danger"
		return d
	}
	if hasBackupMarker(segments) || cls.Category == classify.Backups {
		d := denyGuided("backup data must be managed in its backup tool", "")
		d.CriticalProtected = true
		d.NoticeKey = "warn.backups"
		d.NoticeSeverity = "danger"
		return d
	}
	if cls.AI != nil || cls.Category == classify.AIModels {
		var aiMatch classify.AIMatch
		if cls.AI != nil {
			aiMatch = *cls.AI
		}
		return denyAIModel(aiMatch, cls)
	}
	if cls.PackageStore != nil {
		return denyPackageStoreOrWorktree(*cls.PackageStore)
	}

	// System /Library (excluding /Library/Developer/CoreSimulator handled above) is read-only.
	if hasPrefixDir(cleanPath, "/Library") {
		return denyReadOnly("system /Library path is protected")
	}

	// Applications are guided-only.
	if hasPrefixDir(cleanPath, "/Applications") || cls.Category == classify.Applications {
		return denyGuided("applications must be managed outside quarantine", "open /Applications")
	}

	// Top-level user roots cannot be quarantined as whole directories.
	if kind == "directory" && cleanHome != "" && isProtectedTopLevelRoot(cleanPath, cleanHome) {
		return denyReadOnly("top-level root directory cannot be quarantined as a whole; drill down to select specific items")
	}

	switch kind {
	case "file":
		return allowQuarantine("eligible individual file")
	case "directory":
		return allowQuarantine("eligible cache or artifact directory")
	default:
		return denyReadOnly(fmt.Sprintf("unsupported entry kind %q is not eligible for quarantine", kind))
	}
}

// EvaluateForStage performs filesystem-verified safety checks before moving any
// path into quarantine: Lstat without following symlinks, symlinked-ancestor
// detection, canonical path re-evaluation, and bounded descendant inspection.
func EvaluateForStage(path, homeDir string) (Decision, error) {
	return EvaluateForStageWithEnvConfig(path, homeDir, classify.ResolveEnv(context.Background(), homeDir, nil))
}

// EvaluateForStageWithEnv performs filesystem-verified safety checks using explicit AI/LLM env overrides.
func EvaluateForStageWithEnv(path, homeDir string, aiEnv classify.AIEnvConfig) (Decision, error) {
	return EvaluateForStageWithEnvConfig(path, homeDir, classify.EnvConfig{
		AI:       aiEnv,
		Packages: classify.ResolveProcessPackageStoreEnv(homeDir),
	})
}

// EvaluateForStageWithEnvConfig performs filesystem-verified safety checks using unified ecosystem overrides.
func EvaluateForStageWithEnvConfig(path, homeDir string, env classify.EnvConfig) (Decision, error) {
	cleanPath, cleanHome, deny := normalizeAndValidate(path, homeDir)
	if deny != nil {
		return *deny, nil
	}

	// Inspect the target itself without following symlinks.
	info, err := os.Lstat(cleanPath)
	if err != nil {
		return denyReadOnly(fmt.Sprintf("cannot inspect path: %v", err)), err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return denyReadOnly("symlinks are not eligible for quarantine"), nil
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return denyReadOnly("special filesystem entries are not eligible for quarantine"), nil
	}

	// Detect any symlinked ancestor without following the target itself.
	parentDir := filepath.Dir(cleanPath)
	hasSymAncestor, err := hasSymlinkedAncestor(parentDir)
	if err != nil {
		return denyReadOnly(fmt.Sprintf("cannot verify ancestor directories: %v", err)), err
	}
	if hasSymAncestor {
		return denyReadOnly("path traverses a symlinked ancestor"), nil
	}

	resolvedParent, err := filepath.EvalSymlinks(parentDir)
	if err != nil {
		return denyReadOnly(fmt.Sprintf("cannot resolve parent directory: %v", err)), err
	}
	resolvedPath := filepath.Join(resolvedParent, filepath.Base(cleanPath))

	resolvedHome := cleanHome
	if cleanHome != "" {
		if rh, err := filepath.EvalSymlinks(cleanHome); err == nil {
			resolvedHome = rh
		}
	}

	resolvedEnv := resolveEnvSymlinks(env)

	kind := "file"
	if info.IsDir() {
		kind = "directory"
	}

	if dec := EvaluateWithEnvConfig(cleanPath, kind, cleanHome, env); !dec.Eligible {
		return dec, nil
	}
	dec := EvaluateWithEnvConfig(resolvedPath, kind, resolvedHome, resolvedEnv)
	if !dec.Eligible {
		return dec, nil
	}

	if info.IsDir() {
		if blocked := checkProtectedDescendants(resolvedPath, resolvedHome, resolvedEnv); blocked != nil {
			return *blocked, nil
		}
	}

	return dec, nil
}

func allowQuarantine(reason string) Decision {
	return Decision{
		Mode:     ModeQuarantine,
		Eligible: true,
		Reason:   reason,
	}
}

func denyReadOnly(reason string) Decision {
	return Decision{
		Mode:     ModeReadOnly,
		Eligible: false,
		Reason:   reason,
	}
}

func denyGuided(reason, guidedCommand string, guidedCommands ...string) Decision {
	var cmds []string
	if len(guidedCommands) > 0 {
		cmds = append([]string(nil), guidedCommands...)
	} else if guidedCommand != "" {
		cmds = []string{guidedCommand}
	}
	return Decision{
		Mode:           ModeGuided,
		Eligible:       false,
		Reason:         reason,
		GuidedCommand:  guidedCommand,
		GuidedCommands: cmds,
	}
}

func denyContainerOrXcode(gm classify.GuidedMatch) Decision {
	switch gm.Runtime {
	case classify.RuntimeOrbStackMount:
		d := denyReadOnly("OrbStack virtual mount (~/OrbStack) is a 0-byte live filesystem mount and cannot be quarantined")
		d.NoticeKey = "warn.orbstack_mount"
		d.NoticeSeverity = "warn"
		return d
	case classify.RuntimeDocker:
		d := denyGuided("Docker data and virtual disk (Docker.raw) must be managed in Docker", gm.GuidedCommand, gm.GuidedCommands...)
		d.CriticalProtected = true
		d.IsVirtualDisk = true
		d.NoticeKey = "warn.docker"
		d.NoticeSeverity = "danger"
		return d
	case classify.RuntimeOrbStack:
		d := denyGuided("OrbStack virtual disk (data.img) must be managed in OrbStack or Docker CLI", gm.GuidedCommand, gm.GuidedCommands...)
		d.CriticalProtected = true
		d.IsVirtualDisk = true
		d.NoticeKey = "warn.orbstack"
		d.NoticeSeverity = "danger"
		return d
	case classify.RuntimeColima:
		d := denyGuided("Colima/Lima virtual disk (diffdisk) must be managed via Colima or Docker CLI", gm.GuidedCommand, gm.GuidedCommands...)
		d.CriticalProtected = true
		d.IsVirtualDisk = true
		d.NoticeKey = "warn.colima"
		d.NoticeSeverity = "danger"
		return d
	case classify.RuntimeLima:
		d := denyGuided("Lima virtual disk (diffdisk) must be managed via limactl", gm.GuidedCommand, gm.GuidedCommands...)
		d.CriticalProtected = true
		d.IsVirtualDisk = true
		d.NoticeKey = "warn.colima"
		d.NoticeSeverity = "danger"
		return d
	case classify.RuntimeCoreSimulatorSystem, classify.RuntimeCoreSimulatorUser:
		d := denyGuided("Xcode CoreSimulator data must be managed with Xcode or simctl", gm.GuidedCommand, gm.GuidedCommands...)
		d.NoticeKey = "warn.xcode_simulators"
		d.NoticeSeverity = "info"
		return d
	case classify.RuntimeXcodeDerivedData:
		d := denyGuided("Xcode DerivedData is read-only here; inspect and clean via Xcode or copy-only Terminal command", gm.GuidedCommand, gm.GuidedCommands...)
		d.NoticeKey = "warn.xcode_derived"
		d.NoticeSeverity = "info"
		return d
	default:
		return denyGuided("tool-managed storage must be managed in its native runtime", gm.GuidedCommand, gm.GuidedCommands...)
	}
}

// EvaluateWorktree returns the backend safety authority decision for a git worktree
// given its verified cleanliness state. Only verified-clean worktrees receive copy-only
// guided removal commands; dirty or unknown worktrees remain strictly read-only.
func EvaluateWorktree(path string, state classify.WorktreeState) Decision {
	match := classify.WorktreeGuidedMatch(path, state)
	return denyPackageStoreOrWorktree(match)
}

func denyPackageStoreOrWorktree(match classify.PackageStoreMatch) Decision {
	if match.IsWorktree {
		if match.WorktreeState == classify.WorktreeClean {
			d := denyGuided(
				"git worktree shares repository metadata; inspect and remove via git worktree remove after review",
				match.GuidedCommand,
				match.GuidedCommands...,
			)
			d.NoticeKey = "warn.worktree_clean"
			d.NoticeSeverity = "info"
			return d
		}
		if match.WorktreeState == classify.WorktreeDirty {
			d := denyReadOnly("dirty git worktree has uncommitted changes and must not be modified or removed")
			d.NoticeKey = "warn.worktree_dirty"
			d.NoticeSeverity = "danger"
			return d
		}
		d := denyReadOnly("git worktree cleanliness could not be verified (fail-closed read-only)")
		d.NoticeKey = "warn.worktree_unknown"
		d.NoticeSeverity = "warn"
		return d
	}
	var d Decision
	switch match.Kind {
	case classify.StoreBun:
		d = denyGuided(
			"Bun cache must be pruned via bun pm cache prune (--dry-run / --max-age); avoid bun pm cache rm which breaks <cache>/links/",
			match.GuidedCommand,
			match.GuidedCommands...,
		)
		d.NoticeKey = "warn.bun_cache"
		d.NoticeSeverity = "danger"
		return d
	case classify.StorePnpm:
		d = denyGuided(
			"pnpm content-addressable store must be pruned via pnpm store prune to preserve hardlinks",
			match.GuidedCommand,
			match.GuidedCommands...,
		)
	case classify.StoreUV:
		d = denyGuided(
			"uv package cache must be pruned via uv cache prune",
			match.GuidedCommand,
			match.GuidedCommands...,
		)
	case classify.StoreCargo, classify.StoreCargoTarget:
		d = denyGuided(
			"Rust Cargo cache/target artifacts must be inspected and cleaned with Cargo CLI",
			match.GuidedCommand,
			match.GuidedCommands...,
		)
	case classify.StoreGoCache, classify.StoreGoModCache:
		d = denyGuided(
			"Go build/module caches must be inspected and cleaned with go clean",
			match.GuidedCommand,
			match.GuidedCommands...,
		)
	case classify.StorePlaywright:
		d = denyGuided(
			"Playwright browser cache (ms-playwright) must be managed via Playwright CLI",
			match.GuidedCommand,
			match.GuidedCommands...,
		)
	case classify.StoreHomebrew:
		d = denyGuided(
			"Homebrew download cache must be cleaned via brew cleanup",
			match.GuidedCommand,
			match.GuidedCommands...,
		)
	default:
		d = denyGuided("modern package store must be cleaned via its native CLI", match.GuidedCommand, match.GuidedCommands...)
	}
	d.NoticeKey = "warn.pkg_store"
	d.NoticeSeverity = "info"
	return d
}

func denyAIModel(match classify.AIMatch, cls classify.Result) Decision {
	primary := match.GuidedCommand
	cmds := match.GuidedCommands
	if primary == "" {
		primary = cls.GuidedCommand
	}
	if len(cmds) == 0 {
		cmds = cls.GuidedCommands
	}

	switch match.Provider {
	case classify.AIProviderHuggingFace:
		d := denyGuided(
			"Hugging Face Hub cache cannot be partially quarantined (breaks blobs/symlinks layout); use guided hf cache commands",
			primary,
			cmds...,
		)
		d.NoticeKey = "warn.hf_hub"
		d.NoticeSeverity = "danger"
		return d
	case classify.AIProviderOllama:
		d := denyGuided(
			"Ollama models must be managed via Ollama CLI (ollama list / ollama rm); check launchctl setenv OLLAMA_MODELS if Ollama GUI overrides the directory",
			primary,
			cmds...,
		)
		if cls.HintKey == "hint.ai_ollama_override" || match.HintKey == "hint.ai_ollama_override" {
			d.NoticeKey = "warn.ollama_override"
		} else {
			d.NoticeKey = "warn.ollama_gui"
		}
		d.NoticeSeverity = "warn"
		return d
	case classify.AIProviderLMStudio:
		return denyGuided(
			"LM Studio models are read-only here and must be managed inside LM Studio or lms CLI",
			primary,
			cmds...,
		)
	default:
		return denyGuided(
			"local AI/LLM model caches are read-only and must be inspected with guided commands",
			primary,
			cmds...,
		)
	}
}

func resolveEnvSymlinks(env classify.EnvConfig) classify.EnvConfig {
	resolve := func(p string) string {
		if p == "" {
			return ""
		}
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			return resolved
		}
		return p
	}
	return classify.EnvConfig{
		AI: classify.AIEnvConfig{
			OllamaModels:          resolve(env.AI.OllamaModels),
			OllamaLaunchctlModels: resolve(env.AI.OllamaLaunchctlModels),
			HFHubCache:            resolve(env.AI.HFHubCache),
			HFHome:                resolve(env.AI.HFHome),
			XDGCacheHome:          resolve(env.AI.XDGCacheHome),
			TorchHome:             resolve(env.AI.TorchHome),
		},
		Packages: classify.PackageStoreEnvConfig{
			UVCacheDir:             resolve(env.Packages.UVCacheDir),
			PnpmStoreDir:           resolve(env.Packages.PnpmStoreDir),
			BunCacheDir:            resolve(env.Packages.BunCacheDir),
			CargoHome:              resolve(env.Packages.CargoHome),
			GoCache:                resolve(env.Packages.GoCache),
			GoModCache:             resolve(env.Packages.GoModCache),
			GoPath:                 resolve(env.Packages.GoPath),
			PlaywrightBrowsersPath: resolve(env.Packages.PlaywrightBrowsersPath),
			HomebrewCache:          resolve(env.Packages.HomebrewCache),
			XDGCacheHome:           resolve(env.Packages.XDGCacheHome),
			XDGDataHome:            resolve(env.Packages.XDGDataHome),
		},
	}
}

func normalizeAndValidate(path, homeDir string) (string, string, *Decision) {
	if strings.TrimSpace(path) == "" {
		d := denyReadOnly("path is empty")
		return "", "", &d
	}
	if hasParentTraversal(path) {
		d := denyReadOnly("path contains parent directory traversal (..)")
		return "", "", &d
	}

	cleanPath := filepath.Clean(path)
	if !filepath.IsAbs(cleanPath) {
		d := denyReadOnly("path must be absolute")
		return "", "", &d
	}

	cleanHome := ""
	if strings.TrimSpace(homeDir) != "" {
		cleanHome = filepath.Clean(homeDir)
	}
	return cleanPath, cleanHome, nil
}

func hasParentTraversal(rawPath string) bool {
	return safepath.HasParentTraversal(rawPath)
}

func pathSegments(cleanPath string) []string {
	trimmed := strings.TrimPrefix(filepath.ToSlash(cleanPath), "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}

func hasExactSegment(segments []string, target string) bool {
	for _, seg := range segments {
		if seg == target {
			return true
		}
	}
	return false
}

func hasQcow2Marker(segments []string) bool {
	for _, seg := range segments {
		if strings.HasSuffix(strings.ToLower(seg), ".qcow2") {
			return true
		}
	}
	return false
}

func hasBackupMarker(segments []string) bool {
	for _, seg := range segments {
		lower := strings.ToLower(seg)
		if strings.HasPrefix(lower, "backups") ||
			strings.HasSuffix(lower, ".backupbundle") ||
			strings.HasSuffix(lower, ".sparsebundle") {
			return true
		}
	}
	return false
}

func hasPrefixDir(cleanPath, dir string) bool {
	return safepath.HasPrefixDir(cleanPath, dir)
}

func matchesAnyPrefixDir(cleanPath string, dirs []string) bool {
	for _, dir := range dirs {
		if hasPrefixDir(cleanPath, dir) {
			return true
		}
	}
	return false
}

func isVolumeRoot(cleanPath string) bool {
	if cleanPath == "/Volumes" {
		return true
	}
	if strings.HasPrefix(cleanPath, "/Volumes/") {
		rest := strings.TrimPrefix(cleanPath, "/Volumes/")
		return rest != "" && !strings.Contains(rest, "/")
	}
	return false
}

func isProtectedTopLevelRoot(cleanPath, cleanHome string) bool {
	for _, sub := range protectedTopLevelHomeDirs {
		if cleanPath == filepath.Join(cleanHome, sub) {
			return true
		}
	}
	return false
}

func hasSymlinkedAncestor(dir string) (bool, error) {
	return safepath.HasSymlinkedAncestor(dir)
}

type walkItem struct {
	dir   string
	depth int
}

// checkProtectedDescendants performs a bounded BFS (depth <= 4, entries <= 10,000)
// to prevent quarantining directories that contain protected markers or unreadable subtrees.
func checkProtectedDescendants(rootDir, homeDir string, env classify.EnvConfig) *Decision {
	queue := []walkItem{{dir: rootDir, depth: 0}}
	visited := 0

	for len(queue) > 0 && visited < maxDescendantEntries {
		cur := queue[0]
		queue = queue[1:]

		entries, err := os.ReadDir(cur.dir)
		if err != nil {
			d := denyReadOnly(fmt.Sprintf("directory contains unreadable entry at %s: %v", cur.dir, err))
			return &d
		}

		for _, entry := range entries {
			visited++
			name := entry.Name()
			entryPath := filepath.Join(cur.dir, name)

			if blocked := matchProtectedDescendant(name, entryPath, homeDir, env); blocked != nil {
				return blocked
			}

			if visited >= maxDescendantEntries {
				return nil
			}

			// Never follow symlinks during descendant inspection.
			if entry.Type()&os.ModeSymlink != 0 {
				continue
			}
			if entry.IsDir() && cur.depth+1 < maxDescendantDepth {
				queue = append(queue, walkItem{dir: entryPath, depth: cur.depth + 1})
			}
		}
	}

	return nil
}

func matchProtectedDescendant(name, fullPath, homeDir string, env classify.EnvConfig) *Decision {
	lower := strings.ToLower(name)
	switch {
	case name == ".git":
		d := denyReadOnly("directory contains protected .git repository metadata")
		d.CriticalProtected = true
		d.NoticeKey = "warn.git"
		d.NoticeSeverity = "danger"
		return &d
	case strings.HasSuffix(lower, ".qcow2"):
		d := denyGuided("directory contains protected .qcow2 virtual disk", "")
		d.CriticalProtected = true
		d.IsVirtualDisk = true
		d.NoticeKey = "warn.vm"
		d.NoticeSeverity = "danger"
		return &d
	case strings.HasSuffix(lower, ".backupbundle"), strings.HasSuffix(lower, ".sparsebundle"):
		d := denyGuided("directory contains protected backup bundle", "")
		d.CriticalProtected = true
		d.NoticeKey = "warn.backups"
		d.NoticeSeverity = "danger"
		return &d
	default:
		cls := classify.PathWithEnvConfig(fullPath, homeDir, env)
		if cls.Guided != nil {
			d := denyContainerOrXcode(*cls.Guided)
			return &d
		}
		if cls.AI != nil {
			d := denyAIModel(*cls.AI, cls)
			return &d
		}
		if cls.PackageStore != nil {
			d := denyPackageStoreOrWorktree(*cls.PackageStore)
			return &d
		}
		return nil
	}
}
