package classify

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// PackageStoreKind identifies a modern developer package store, build cache,
// or coding-agent git worktree ecosystem.
type PackageStoreKind string

const (
	StoreNone          PackageStoreKind = ""
	StoreUV            PackageStoreKind = "uv"
	StorePnpm          PackageStoreKind = "pnpm"
	StoreBun           PackageStoreKind = "bun"
	StoreCargo         PackageStoreKind = "cargo"
	StoreCargoTarget   PackageStoreKind = "cargo_target"
	StoreGoCache       PackageStoreKind = "go_cache"
	StoreGoModCache    PackageStoreKind = "go_mod_cache"
	StorePlaywright    PackageStoreKind = "playwright"
	StoreHomebrew      PackageStoreKind = "homebrew"
	StoreAgentWorktree PackageStoreKind = "agent_worktree"

	gitStatusLookupTimeout = 1500 * time.Millisecond
)

// WorktreeState represents the fail-closed cleanliness verdict of a git worktree.
type WorktreeState string

const (
	WorktreeNone    WorktreeState = ""
	WorktreeClean   WorktreeState = "clean"
	WorktreeDirty   WorktreeState = "dirty"
	WorktreeUnknown WorktreeState = "unknown"
)

// WorktreeStatusFunc inspects a git worktree directory in strictly read-only mode
// and reports whether it is clean, dirty, or unverifiable (unknown -> fail-closed).
type WorktreeStatusFunc func(ctx context.Context, dir string) WorktreeState

// PackageStoreEnvConfig holds normalized absolute environment overrides for modern package stores.
type PackageStoreEnvConfig struct {
	UVCacheDir             string
	PnpmStoreDir           string
	BunCacheDir            string
	CargoHome              string
	GoCache                string
	GoModCache             string
	GoPath                 string
	PlaywrightBrowsersPath string
	HomebrewCache          string
	XDGCacheHome           string
	XDGDataHome            string
}

// PackageStoreMatch describes a matched modern package store or coding-agent git worktree.
type PackageStoreMatch struct {
	Kind           PackageStoreKind
	Category       Category
	Risk           Risk
	IsWorktree     bool
	WorktreeState  WorktreeState
	Hint           string
	HintKey        string
	GuidedCommand  string
	GuidedCommands []string
}

// ResolveProcessPackageStoreEnv reads modern package store directory overrides from the
// current process environment without spawning subprocesses.
func ResolveProcessPackageStoreEnv(homeDir string) PackageStoreEnvConfig {
	return resolvePackageStoreEnvFromLookup(homeDir, os.Getenv)
}

func resolvePackageStoreEnvFromLookup(homeDir string, getenv func(string) string) PackageStoreEnvConfig {
	cleanHome := cleanHomePath(homeDir)
	return PackageStoreEnvConfig{
		UVCacheDir:             expandEnvAbsPath(getenv("UV_CACHE_DIR"), cleanHome),
		PnpmStoreDir:           expandEnvAbsPath(getenv("PNPM_STORE_DIR"), cleanHome),
		BunCacheDir:            expandEnvAbsPath(getenv("BUN_INSTALL_CACHE_DIR"), cleanHome),
		CargoHome:              expandEnvAbsPath(getenv("CARGO_HOME"), cleanHome),
		GoCache:                expandEnvAbsPath(getenv("GOCACHE"), cleanHome),
		GoModCache:             expandEnvAbsPath(getenv("GOMODCACHE"), cleanHome),
		GoPath:                 expandEnvAbsPath(getenv("GOPATH"), cleanHome),
		PlaywrightBrowsersPath: expandEnvAbsPath(getenv("PLAYWRIGHT_BROWSERS_PATH"), cleanHome),
		HomebrewCache:          expandEnvAbsPath(getenv("HOMEBREW_CACHE"), cleanHome),
		XDGCacheHome:           expandEnvAbsPath(getenv("XDG_CACHE_HOME"), cleanHome),
		XDGDataHome:            expandEnvAbsPath(getenv("XDG_DATA_HOME"), cleanHome),
	}
}

func normalizePackageStoreEnv(env PackageStoreEnvConfig, cleanHome string) PackageStoreEnvConfig {
	return PackageStoreEnvConfig{
		UVCacheDir:             expandEnvAbsPath(env.UVCacheDir, cleanHome),
		PnpmStoreDir:           expandEnvAbsPath(env.PnpmStoreDir, cleanHome),
		BunCacheDir:            expandEnvAbsPath(env.BunCacheDir, cleanHome),
		CargoHome:              expandEnvAbsPath(env.CargoHome, cleanHome),
		GoCache:                expandEnvAbsPath(env.GoCache, cleanHome),
		GoModCache:             expandEnvAbsPath(env.GoModCache, cleanHome),
		GoPath:                 expandEnvAbsPath(env.GoPath, cleanHome),
		PlaywrightBrowsersPath: expandEnvAbsPath(env.PlaywrightBrowsersPath, cleanHome),
		HomebrewCache:          expandEnvAbsPath(env.HomebrewCache, cleanHome),
		XDGCacheHome:           expandEnvAbsPath(env.XDGCacheHome, cleanHome),
		XDGDataHome:            expandEnvAbsPath(env.XDGDataHome, cleanHome),
	}
}

// ResolvePackageStoreRoots returns ordered, deduplicated candidate directories for
// uv, pnpm, bun, cargo, go (GOCACHE/GOMODCACHE), ms-playwright, and Homebrew cache.
func ResolvePackageStoreRoots(homeDir string, env PackageStoreEnvConfig) []string {
	cleanHome := cleanHomePath(homeDir)
	env = normalizePackageStoreEnv(env, cleanHome)

	seen := make(map[string]struct{}, 16)
	out := make([]string, 0, 16)
	add := func(p string) {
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

	// 1. uv (Python)
	add(env.UVCacheDir)
	if cleanHome != "" {
		add(filepath.Join(cleanHome, "Library", "Caches", "uv"))
	}
	if env.XDGCacheHome != "" {
		add(filepath.Join(env.XDGCacheHome, "uv"))
	}
	if cleanHome != "" {
		add(filepath.Join(cleanHome, ".cache", "uv"))
	}

	// 2. pnpm store
	add(env.PnpmStoreDir)
	if cleanHome != "" {
		add(filepath.Join(cleanHome, "Library", "pnpm", "store"))
	}
	if env.XDGDataHome != "" {
		add(filepath.Join(env.XDGDataHome, "pnpm", "store"))
	}
	if cleanHome != "" {
		add(filepath.Join(cleanHome, ".local", "share", "pnpm", "store"))
	}

	// 3. bun install cache
	add(env.BunCacheDir)
	if cleanHome != "" {
		add(filepath.Join(cleanHome, ".bun", "install", "cache"))
	}

	// 4. cargo (CARGO_HOME registry & git caches)
	if env.CargoHome != "" {
		add(filepath.Join(env.CargoHome, "registry"))
		add(filepath.Join(env.CargoHome, "git"))
	}
	if cleanHome != "" {
		add(filepath.Join(cleanHome, ".cargo", "registry"))
		add(filepath.Join(cleanHome, ".cargo", "git"))
	}

	// 5. Go (GOCACHE & GOMODCACHE)
	add(env.GoCache)
	if cleanHome != "" {
		add(filepath.Join(cleanHome, "Library", "Caches", "go-build"))
	}
	add(env.GoModCache)
	if env.GoPath != "" {
		add(filepath.Join(env.GoPath, "pkg", "mod"))
	}
	if cleanHome != "" {
		add(filepath.Join(cleanHome, "go", "pkg", "mod"))
	}

	// 6. Playwright browsers (ms-playwright)
	add(env.PlaywrightBrowsersPath)
	if cleanHome != "" {
		add(filepath.Join(cleanHome, "Library", "Caches", "ms-playwright"))
	}
	if env.XDGCacheHome != "" {
		add(filepath.Join(env.XDGCacheHome, "ms-playwright"))
	}
	if cleanHome != "" {
		add(filepath.Join(cleanHome, ".cache", "ms-playwright"))
	}

	// 7. Homebrew download cache
	add(env.HomebrewCache)
	if cleanHome != "" {
		add(filepath.Join(cleanHome, "Library", "Caches", "Homebrew"))
	}

	return out
}

var skipBoundedDiscoveryDirs = map[string]struct{}{
	".git":         {},
	"node_modules": {},
	".venv":        {},
	"venv":         {},
	"target":       {},
	"build":        {},
	"dist":         {},
	"vendor":       {},
	"Library":      {},
	"OrbStack":     {},
}

// DiscoverCargoTargets performs a bounded non-symlink BFS over searchRoots looking for
// Rust project target/ directories paired with a sibling Cargo.toml regular file.
func DiscoverCargoTargets(searchRoots []string, maxDepth, maxResults int) []string {
	if maxDepth <= 0 {
		maxDepth = 3
	}
	if maxResults <= 0 {
		maxResults = 40
	}

	type queueItem struct {
		dir   string
		depth int
	}

	seen := make(map[string]struct{})
	var found []string
	queue := make([]queueItem, 0, len(searchRoots))

	for _, raw := range searchRoots {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		clean := filepath.Clean(trimmed)
		info, err := os.Lstat(clean)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		queue = append(queue, queueItem{dir: clean, depth: 0})
	}

	for len(queue) > 0 && len(found) < maxResults {
		cur := queue[0]
		queue = queue[1:]

		entries, err := os.ReadDir(cur.dir)
		if err != nil {
			continue
		}

		hasCargoToml := false
		hasTargetDir := false
		var subdirs []string

		for _, entry := range entries {
			if entry.Type()&os.ModeSymlink != 0 {
				continue
			}
			name := entry.Name()
			if name == "Cargo.toml" && !entry.IsDir() {
				hasCargoToml = true
				continue
			}
			if name == "target" && entry.IsDir() {
				hasTargetDir = true
				continue
			}
			if !entry.IsDir() {
				continue
			}
			if _, skip := skipBoundedDiscoveryDirs[name]; skip {
				continue
			}
			if strings.HasPrefix(name, ".") {
				continue
			}
			subdirs = append(subdirs, filepath.Join(cur.dir, name))
		}

		if hasCargoToml && hasTargetDir {
			targetPath := filepath.Join(cur.dir, "target")
			if _, dup := seen[targetPath]; !dup {
				seen[targetPath] = struct{}{}
				found = append(found, targetPath)
			}
		}

		if cur.depth < maxDepth {
			sort.Strings(subdirs)
			for _, sub := range subdirs {
				queue = append(queue, queueItem{dir: sub, depth: cur.depth + 1})
			}
		}
	}

	return found
}

// IsGitWorktreeDir reports whether dir is a linked Git worktree root — i.e., it
// contains a non-symlink regular `.git` file whose first line starts with `gitdir:`
// pointing into a `/worktrees/` metadata directory.
func IsGitWorktreeDir(dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return false
	}
	dotGit := filepath.Join(filepath.Clean(dir), ".git")
	info, err := os.Lstat(dotGit)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return false
	}
	// Linked worktree .git files are tiny (typically < 256 bytes); cap read safely.
	if info.Size() <= 0 || info.Size() > 4096 {
		return false
	}
	raw, err := os.ReadFile(dotGit)
	if err != nil {
		return false
	}
	line := strings.TrimSpace(string(bytes.SplitN(raw, []byte("\n"), 2)[0]))
	if !strings.HasPrefix(line, "gitdir:") {
		return false
	}
	gitDirRef := filepath.ToSlash(strings.TrimSpace(strings.TrimPrefix(line, "gitdir:")))
	return strings.Contains(gitDirRef, "/worktrees/")
}

// DiscoverAgentWorktrees finds linked git worktrees created by coding agents
// (Claude Code `.claude/worktrees`, Codex `~/.codex/worktrees`, Cursor `~/.cursor/worktrees`,
// and bounded `worktrees/` folders inside searchRoots) without following symlinks.
func DiscoverAgentWorktrees(homeDir string, searchRoots []string, maxDepth, maxResults int) []string {
	if maxDepth <= 0 {
		maxDepth = 3
	}
	if maxResults <= 0 {
		maxResults = 40
	}

	cleanHome := cleanHomePath(homeDir)
	seen := make(map[string]struct{})
	var found []string

	addWorktree := func(p string) {
		if len(found) >= maxResults {
			return
		}
		clean := filepath.Clean(p)
		if _, dup := seen[clean]; dup {
			return
		}
		seen[clean] = struct{}{}
		found = append(found, clean)
	}

	// Scan a worktrees container directory (e.g. ~/.codex/worktrees, ~/.cursor/worktrees,
	// ~/.claude/worktrees, or <repo>/.claude/worktrees) up to depth 3 for linked worktrees.
	scanWorktreeContainer := func(container string, depthLimit int) {
		type item struct {
			dir   string
			depth int
		}
		info, err := os.Lstat(container)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return
		}
		q := []item{{dir: filepath.Clean(container), depth: 0}}
		for len(q) > 0 && len(found) < maxResults {
			cur := q[0]
			q = q[1:]
			if cur.depth > 0 && IsGitWorktreeDir(cur.dir) {
				addWorktree(cur.dir)
				continue // Never descend inside a discovered worktree.
			}
			if cur.depth >= depthLimit {
				continue
			}
			entries, err := os.ReadDir(cur.dir)
			if err != nil {
				continue
			}
			for _, entry := range entries {
				if entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() {
					continue
				}
				name := entry.Name()
				if name == ".git" || name == "node_modules" {
					continue
				}
				q = append(q, item{dir: filepath.Join(cur.dir, name), depth: cur.depth + 1})
			}
		}
	}

	// 1. Global agent worktree roots (Codex, Cursor, Claude Code).
	if cleanHome != "" {
		scanWorktreeContainer(filepath.Join(cleanHome, ".codex", "worktrees"), 3)
		scanWorktreeContainer(filepath.Join(cleanHome, ".cursor", "worktrees"), 3)
		scanWorktreeContainer(filepath.Join(cleanHome, ".claude", "worktrees"), 2)
	}

	// 2. Project-local .claude/worktrees and workspace worktrees/ directories (bounded BFS).
	type wsItem struct {
		dir   string
		depth int
	}
	wsQueue := make([]wsItem, 0, len(searchRoots))
	for _, raw := range searchRoots {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		clean := filepath.Clean(trimmed)
		info, err := os.Lstat(clean)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		wsQueue = append(wsQueue, wsItem{dir: clean, depth: 0})
	}

	for len(wsQueue) > 0 && len(found) < maxResults {
		cur := wsQueue[0]
		wsQueue = wsQueue[1:]

		// Check <repo>/.claude/worktrees inside this directory.
		scanWorktreeContainer(filepath.Join(cur.dir, ".claude", "worktrees"), 2)

		if cur.depth > 0 && IsGitWorktreeDir(cur.dir) {
			addWorktree(cur.dir)
			continue
		}
		if cur.depth >= maxDepth {
			continue
		}

		entries, err := os.ReadDir(cur.dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() {
				continue
			}
			name := entry.Name()
			if name == "worktrees" {
				scanWorktreeContainer(filepath.Join(cur.dir, name), 3)
				continue
			}
			if _, skip := skipBoundedDiscoveryDirs[name]; skip || strings.HasPrefix(name, ".") {
				continue
			}
			wsQueue = append(wsQueue, wsItem{dir: filepath.Join(cur.dir, name), depth: cur.depth + 1})
		}
	}

	return found
}

// IsAgentWorktreeCandidate reports whether path is an agent worktree path
// (Codex/Cursor/Claude Code worktrees) or an on-disk linked git worktree root.
func IsAgentWorktreeCandidate(path, homeDir string) bool {
	cleanPath := filepath.Clean(path)
	if isAgentWorktreePathPattern(cleanPath, cleanHomePath(homeDir)) {
		return true
	}
	return IsGitWorktreeDir(cleanPath)
}

func isAgentWorktreePathPattern(cleanPath, cleanHome string) bool {
	slash := filepath.ToSlash(cleanPath)
	if strings.Contains(slash, "/.claude/worktrees/") ||
		strings.Contains(slash, "/.codex/worktrees/") ||
		strings.Contains(slash, "/.cursor/worktrees/") {
		return true
	}
	if cleanHome != "" {
		for _, base := range []string{
			filepath.Join(cleanHome, ".claude", "worktrees"),
			filepath.Join(cleanHome, ".codex", "worktrees"),
			filepath.Join(cleanHome, ".cursor", "worktrees"),
		} {
			if cleanPath == base {
				return true
			}
		}
	}
	return false
}

// DefaultCheckWorktreeStatus runs strictly read-only `git -C <dir> status --porcelain`
// with a short timeout. Any error, timeout, or non-empty output fails closed
// (`WorktreeDirty` or `WorktreeUnknown`), ensuring dirty worktrees are never suggested for removal.
func DefaultCheckWorktreeStatus(ctx context.Context, dir string) WorktreeState {
	cleanDir := filepath.Clean(dir)
	if !IsGitWorktreeDir(cleanDir) {
		return WorktreeUnknown
	}
	if ctx == nil {
		ctx = context.Background()
	}
	checkCtx, cancel := context.WithTimeout(ctx, gitStatusLookupTimeout)
	defer cancel()

	cmd := exec.CommandContext(checkCtx, "git", "-C", cleanDir, "status", "--porcelain")
	out, err := cmd.Output()
	if err != nil {
		return WorktreeUnknown
	}
	if strings.TrimSpace(string(out)) != "" {
		return WorktreeDirty
	}
	return WorktreeClean
}

// WorktreeGuidedMatch constructs the classification/hint/command metadata for a
// git worktree once its cleanliness state has been verified.
// Dirty or unknown worktrees NEVER receive removal commands.
func WorktreeGuidedMatch(path string, state WorktreeState) PackageStoreMatch {
	cleanPath := filepath.Clean(path)
	switch state {
	case WorktreeClean:
		statusCmd := fmt.Sprintf("git -C %q status", cleanPath)
		removeCmd := fmt.Sprintf("git worktree remove %q", cleanPath)
		return PackageStoreMatch{
			Kind:           StoreAgentWorktree,
			Category:       DevelopmentArtifacts,
			Risk:           RiskHigh,
			IsWorktree:     true,
			WorktreeState:  WorktreeClean,
			Hint:           "Clean git worktree (verified via git status); inspect and remove via copy-only git worktree remove",
			HintKey:        "hint.worktree_clean",
			GuidedCommand:  statusCmd,
			GuidedCommands: []string{statusCmd, "git worktree list", removeCmd},
		}
	case WorktreeDirty:
		return PackageStoreMatch{
			Kind:          StoreAgentWorktree,
			Category:      DevelopmentArtifacts,
			Risk:          RiskHigh,
			IsWorktree:    true,
			WorktreeState: WorktreeDirty,
			Hint:          "Dirty git worktree with uncommitted changes — protected read-only; never remove before committing or stashing",
			HintKey:       "hint.worktree_dirty",
		}
	default:
		return PackageStoreMatch{
			Kind:          StoreAgentWorktree,
			Category:      DevelopmentArtifacts,
			Risk:          RiskHigh,
			IsWorktree:    true,
			WorktreeState: WorktreeUnknown,
			Hint:          "Git worktree status could not be verified — protected read-only (fail-closed)",
			HintKey:       "hint.worktree_unknown",
		}
	}
}

// MatchPackageStorePath classifies modern package stores and coding-agent git worktrees
// using the current process environment.
func MatchPackageStorePath(path, homeDir string) (PackageStoreMatch, bool) {
	return MatchPackageStorePathWithEnv(path, homeDir, ResolveProcessPackageStoreEnv(homeDir))
}

// MatchPackageStorePathWithEnv classifies modern package stores (uv, pnpm, bun, cargo,
// go GOCACHE/GOMODCACHE, ms-playwright, Homebrew cache, Cargo target/) and coding-agent
// git worktrees using explicit env overrides.
// Guardrail: NEVER suggests `bun pm cache rm` in guided commands; worktrees default to
// fail-closed `WorktreeUnknown` until explicitly verified clean via `git status --porcelain`.
func MatchPackageStorePathWithEnv(path, homeDir string, env PackageStoreEnvConfig) (PackageStoreMatch, bool) {
	cleanPath := filepath.Clean(path)
	cleanHome := cleanHomePath(homeDir)
	env = normalizePackageStoreEnv(env, cleanHome)

	// 1. Coding-agent git worktrees (Claude Code, Codex, Cursor, or linked .git worktree).
	if isAgentWorktreePathPattern(cleanPath, cleanHome) || IsGitWorktreeDir(cleanPath) {
		return WorktreeGuidedMatch(cleanPath, WorktreeUnknown), true
	}

	// 2. Bun global install cache — NEVER suggest `bun pm cache rm` (breaks <cache>/links/).
	if isBunCachePath(cleanPath, cleanHome, env) {
		return PackageStoreMatch{
			Kind:          StoreBun,
			Category:      CacheLocation,
			Risk:          RiskHigh,
			Hint:          "Bun package cache: use bun pm cache prune --dry-run / --max-age; avoid bun pm cache rm (breaks <cache>/links/)",
			HintKey:       "hint.pkg_bun",
			GuidedCommand: "bun pm cache prune --dry-run",
			GuidedCommands: []string{
				"bun pm cache",
				"bun pm cache prune --dry-run",
				"bun pm cache prune --max-age 30",
			},
		}, true
	}

	// 3. uv (Python) cache
	if isUVCachePath(cleanPath, cleanHome, env) {
		return PackageStoreMatch{
			Kind:          StoreUV,
			Category:      CacheLocation,
			Risk:          RiskMedium,
			Hint:          "uv Python package cache: inspect size and prune unreferenced entries with uv cache prune",
			HintKey:       "hint.pkg_uv",
			GuidedCommand: "uv cache size --human",
			GuidedCommands: []string{
				"uv cache size --human",
				"uv cache dir",
				"uv cache prune",
			},
		}, true
	}

	// 4. pnpm content-addressable store
	if isPnpmStorePath(cleanPath, cleanHome, env) {
		return PackageStoreMatch{
			Kind:          StorePnpm,
			Category:      CacheLocation,
			Risk:          RiskHigh,
			Hint:          "pnpm global content-addressable store: prune unreferenced packages safely with pnpm store prune",
			HintKey:       "hint.pkg_pnpm",
			GuidedCommand: "pnpm store path",
			GuidedCommands: []string{
				"pnpm store path",
				"pnpm store prune",
			},
		}, true
	}

	// 5. Cargo registry/git caches
	if isCargoCachePath(cleanPath, cleanHome, env) {
		return PackageStoreMatch{
			Kind:          StoreCargo,
			Category:      CacheLocation,
			Risk:          RiskMedium,
			Hint:          "Rust Cargo cache (CARGO_HOME): inspect registry/git cache sizes before cleaning",
			HintKey:       "hint.pkg_cargo",
			GuidedCommand: `du -sh "${CARGO_HOME:-$HOME/.cargo}"/{registry,git}`,
			GuidedCommands: []string{
				`du -sh "${CARGO_HOME:-$HOME/.cargo}"/{registry,git}`,
				"cargo cache --autoclean --dry-run",
			},
		}, true
	}

	// 6. Rust project target/ directory (requires sibling Cargo.toml regular file)
	if isCargoTargetPath(cleanPath) {
		manifest := filepath.Join(filepath.Dir(cleanPath), "Cargo.toml")
		dryRun := fmt.Sprintf("cargo clean --dry-run --manifest-path %q", manifest)
		cleanCmd := fmt.Sprintf("cargo clean --manifest-path %q", manifest)
		return PackageStoreMatch{
			Kind:           StoreCargoTarget,
			Category:       DevelopmentArtifacts,
			Risk:           RiskMedium,
			Hint:           "Rust Cargo build target/ directory: preview reclaimable artifacts with cargo clean --dry-run",
			HintKey:        "hint.pkg_cargo_target",
			GuidedCommand:  dryRun,
			GuidedCommands: []string{dryRun, cleanCmd},
		}, true
	}

	// 7. Go build cache (GOCACHE)
	if isGoCachePath(cleanPath, cleanHome, env) {
		return PackageStoreMatch{
			Kind:          StoreGoCache,
			Category:      CacheLocation,
			Risk:          RiskMedium,
			Hint:          "Go build cache (GOCACHE): preview cleanup with go clean -n -cache",
			HintKey:       "hint.pkg_go_cache",
			GuidedCommand: "go clean -n -cache",
			GuidedCommands: []string{
				"go env GOCACHE",
				"go clean -n -cache",
				"go clean -cache",
			},
		}, true
	}

	// 8. Go module download cache (GOMODCACHE)
	if isGoModCachePath(cleanPath, cleanHome, env) {
		return PackageStoreMatch{
			Kind:          StoreGoModCache,
			Category:      CacheLocation,
			Risk:          RiskHigh,
			Hint:          "Go module cache (GOMODCACHE): read-only module tree; preview with go clean -n -modcache",
			HintKey:       "hint.pkg_go_modcache",
			GuidedCommand: "go clean -n -modcache",
			GuidedCommands: []string{
				"go env GOMODCACHE",
				"go clean -n -modcache",
				"go clean -modcache",
			},
		}, true
	}

	// 9. Playwright browser binaries (ms-playwright)
	if isPlaywrightPath(cleanPath, cleanHome, env) {
		cmd := `ls -lh "${PLAYWRIGHT_BROWSERS_PATH:-$HOME/Library/Caches/ms-playwright}"`
		return PackageStoreMatch{
			Kind:          StorePlaywright,
			Category:      CacheLocation,
			Risk:          RiskMedium,
			Hint:          "Playwright browser cache (ms-playwright): inspect installed browser revisions before removing",
			HintKey:       "hint.pkg_playwright",
			GuidedCommand: cmd,
			GuidedCommands: []string{
				cmd,
				"npx playwright uninstall --all",
			},
		}, true
	}

	// 10. Homebrew download cache (brew --cache)
	if isHomebrewCachePath(cleanPath, cleanHome, env) {
		return PackageStoreMatch{
			Kind:          StoreHomebrew,
			Category:      CacheLocation,
			Risk:          RiskMedium,
			Hint:          "Homebrew download cache: preview removable downloads with brew cleanup --dry-run",
			HintKey:       "hint.pkg_homebrew",
			GuidedCommand: "brew cleanup --dry-run",
			GuidedCommands: []string{
				"brew --cache",
				"brew cleanup --dry-run",
				"brew cleanup -s --prune=all",
			},
		}, true
	}

	return PackageStoreMatch{}, false
}

func isBunCachePath(cleanPath, cleanHome string, env PackageStoreEnvConfig) bool {
	if env.BunCacheDir != "" && hasPrefixDir(cleanPath, env.BunCacheDir) {
		return true
	}
	if cleanHome != "" && hasPrefixDir(cleanPath, filepath.Join(cleanHome, ".bun", "install", "cache")) {
		return true
	}
	return hasSegment(cleanPath, ".bun/install/cache")
}

func isUVCachePath(cleanPath, cleanHome string, env PackageStoreEnvConfig) bool {
	if env.UVCacheDir != "" && hasPrefixDir(cleanPath, env.UVCacheDir) {
		return true
	}
	if env.XDGCacheHome != "" && hasPrefixDir(cleanPath, filepath.Join(env.XDGCacheHome, "uv")) {
		return true
	}
	if cleanHome != "" {
		if hasPrefixDir(cleanPath, filepath.Join(cleanHome, "Library", "Caches", "uv")) ||
			hasPrefixDir(cleanPath, filepath.Join(cleanHome, ".cache", "uv")) {
			return true
		}
	}
	return hasSegment(cleanPath, "Library/Caches/uv") || hasSegment(cleanPath, ".cache/uv")
}

func isPnpmStorePath(cleanPath, cleanHome string, env PackageStoreEnvConfig) bool {
	if env.PnpmStoreDir != "" && hasPrefixDir(cleanPath, env.PnpmStoreDir) {
		return true
	}
	if env.XDGDataHome != "" && hasPrefixDir(cleanPath, filepath.Join(env.XDGDataHome, "pnpm", "store")) {
		return true
	}
	if cleanHome != "" {
		if hasPrefixDir(cleanPath, filepath.Join(cleanHome, "Library", "pnpm", "store")) ||
			hasPrefixDir(cleanPath, filepath.Join(cleanHome, ".local", "share", "pnpm", "store")) {
			return true
		}
	}
	return hasSegment(cleanPath, "Library/pnpm/store") || hasSegment(cleanPath, ".local/share/pnpm/store")
}

func isCargoCachePath(cleanPath, cleanHome string, env PackageStoreEnvConfig) bool {
	if env.CargoHome != "" {
		if hasPrefixDir(cleanPath, filepath.Join(env.CargoHome, "registry")) ||
			hasPrefixDir(cleanPath, filepath.Join(env.CargoHome, "git")) {
			return true
		}
	}
	if cleanHome != "" {
		if hasPrefixDir(cleanPath, filepath.Join(cleanHome, ".cargo", "registry")) ||
			hasPrefixDir(cleanPath, filepath.Join(cleanHome, ".cargo", "git")) {
			return true
		}
	}
	return hasSegment(cleanPath, ".cargo/registry") || hasSegment(cleanPath, ".cargo/git")
}

func isCargoTargetPath(cleanPath string) bool {
	if filepath.Base(cleanPath) != "target" {
		return false
	}
	manifest := filepath.Join(filepath.Dir(cleanPath), "Cargo.toml")
	info, err := os.Lstat(manifest)
	return err == nil && info.Mode().IsRegular()
}

func isGoCachePath(cleanPath, cleanHome string, env PackageStoreEnvConfig) bool {
	if env.GoCache != "" && hasPrefixDir(cleanPath, env.GoCache) {
		return true
	}
	if cleanHome != "" && hasPrefixDir(cleanPath, filepath.Join(cleanHome, "Library", "Caches", "go-build")) {
		return true
	}
	return hasSegment(cleanPath, "Library/Caches/go-build")
}

func isGoModCachePath(cleanPath, cleanHome string, env PackageStoreEnvConfig) bool {
	if env.GoModCache != "" && hasPrefixDir(cleanPath, env.GoModCache) {
		return true
	}
	if env.GoPath != "" && hasPrefixDir(cleanPath, filepath.Join(env.GoPath, "pkg", "mod")) {
		return true
	}
	if cleanHome != "" && hasPrefixDir(cleanPath, filepath.Join(cleanHome, "go", "pkg", "mod")) {
		return true
	}
	return hasSegment(cleanPath, "go/pkg/mod")
}

func isPlaywrightPath(cleanPath, cleanHome string, env PackageStoreEnvConfig) bool {
	if env.PlaywrightBrowsersPath != "" && hasPrefixDir(cleanPath, env.PlaywrightBrowsersPath) {
		return true
	}
	if env.XDGCacheHome != "" && hasPrefixDir(cleanPath, filepath.Join(env.XDGCacheHome, "ms-playwright")) {
		return true
	}
	if cleanHome != "" {
		if hasPrefixDir(cleanPath, filepath.Join(cleanHome, "Library", "Caches", "ms-playwright")) ||
			hasPrefixDir(cleanPath, filepath.Join(cleanHome, ".cache", "ms-playwright")) {
			return true
		}
	}
	return hasSegment(cleanPath, "ms-playwright")
}

func isHomebrewCachePath(cleanPath, cleanHome string, env PackageStoreEnvConfig) bool {
	if env.HomebrewCache != "" && hasPrefixDir(cleanPath, env.HomebrewCache) {
		return true
	}
	if cleanHome != "" && hasPrefixDir(cleanPath, filepath.Join(cleanHome, "Library", "Caches", "Homebrew")) {
		return true
	}
	return hasSegment(cleanPath, "Library/Caches/Homebrew")
}
