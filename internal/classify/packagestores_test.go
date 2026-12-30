package classify

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestResolvePackageStoreRootsAndOverrides(t *testing.T) {
	home := "/Users/dev"
	env := PackageStoreEnvConfig{
		UVCacheDir:             "~/custom-uv",
		PnpmStoreDir:           "/Volumes/Fast/pnpm-store",
		BunCacheDir:            "$HOME/custom-bun",
		CargoHome:              "/Volumes/Fast/cargo",
		GoCache:                "/Volumes/Fast/go-build",
		GoModCache:             "/Volumes/Fast/go-mod",
		GoPath:                 "/Volumes/Fast/gopath",
		PlaywrightBrowsersPath: "/Volumes/Fast/playwright",
		HomebrewCache:          "/Volumes/Fast/brew-cache",
		XDGCacheHome:           "/Users/dev/.xdg-cache",
		XDGDataHome:            "/Users/dev/.xdg-data",
	}

	roots := ResolvePackageStoreRoots(home, env)
	wantPresent := []string{
		"/Users/dev/custom-uv",
		"/Users/dev/Library/Caches/uv",
		"/Users/dev/.xdg-cache/uv",
		"/Users/dev/.cache/uv",
		"/Volumes/Fast/pnpm-store",
		"/Users/dev/Library/pnpm/store",
		"/Users/dev/.xdg-data/pnpm/store",
		"/Users/dev/.local/share/pnpm/store",
		"/Users/dev/custom-bun",
		"/Users/dev/.bun/install/cache",
		"/Volumes/Fast/cargo/registry",
		"/Volumes/Fast/cargo/git",
		"/Users/dev/.cargo/registry",
		"/Users/dev/.cargo/git",
		"/Volumes/Fast/go-build",
		"/Users/dev/Library/Caches/go-build",
		"/Volumes/Fast/go-mod",
		"/Volumes/Fast/gopath/pkg/mod",
		"/Users/dev/go/pkg/mod",
		"/Volumes/Fast/playwright",
		"/Users/dev/Library/Caches/ms-playwright",
		"/Users/dev/.xdg-cache/ms-playwright",
		"/Users/dev/.cache/ms-playwright",
		"/Volumes/Fast/brew-cache",
		"/Users/dev/Library/Caches/Homebrew",
	}
	if !reflect.DeepEqual(roots, wantPresent) {
		t.Fatalf("ResolvePackageStoreRoots mismatch:\ngot:  %v\nwant: %v", roots, wantPresent)
	}

	if got := ResolvePackageStoreRoots("", PackageStoreEnvConfig{}); len(got) != 0 {
		t.Fatalf("expected empty roots for empty home & env, got %v", got)
	}

	// Verify env lookup helper reads process env keys cleanly.
	procEnv := resolvePackageStoreEnvFromLookup(home, func(k string) string {
		if k == "UV_CACHE_DIR" {
			return "~/uv-override"
		}
		return ""
	})
	if procEnv.UVCacheDir != "/Users/dev/uv-override" {
		t.Fatalf("UVCacheDir = %q, want /Users/dev/uv-override", procEnv.UVCacheDir)
	}
}

func TestDiscoverCargoTargets(t *testing.T) {
	ws := t.TempDir()

	rustProj := filepath.Join(ws, "my-crate")
	rustTarget := filepath.Join(rustProj, "target")
	if err := os.MkdirAll(rustTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rustProj, "Cargo.toml"), []byte("[package]\nname=\"demo\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Non-Rust target/ (e.g. Maven) without Cargo.toml must NOT be matched as Cargo target.
	mavenTarget := filepath.Join(ws, "java-app", "target")
	if err := os.MkdirAll(mavenTarget, 0o755); err != nil {
		t.Fatal(err)
	}

	// Symlinked project must never be followed.
	linkProj := filepath.Join(ws, "link-crate")
	if err := os.Symlink(rustProj, linkProj); err != nil {
		t.Fatal(err)
	}

	found := DiscoverCargoTargets([]string{"", ws, filepath.Join(ws, "missing")}, 0, 0)
	if !reflect.DeepEqual(found, []string{rustTarget}) {
		t.Fatalf("DiscoverCargoTargets = %v, want [%s]", found, rustTarget)
	}
}

func TestDiscoverAndCheckRealGitWorktrees(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}

	home := t.TempDir()
	mainRepo := filepath.Join(home, "Workspace", "demo-repo")
	if err := os.MkdirAll(mainRepo, 0o755); err != nil {
		t.Fatal(err)
	}

	runGit := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}

	runGit(mainRepo, "init", "-b", "main")
	if err := os.WriteFile(filepath.Join(mainRepo, "README.md"), []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(mainRepo, "add", "README.md")
	runGit(mainRepo, "commit", "-m", "init")

	cleanWT := filepath.Join(home, ".codex", "worktrees", "abc123", "demo-repo")
	dirtyWT := filepath.Join(mainRepo, ".claude", "worktrees", "feat-wip")
	cursorWT := filepath.Join(home, ".cursor", "worktrees", "demo-repo", "run-1")
	for _, parent := range []string{filepath.Dir(cleanWT), filepath.Dir(dirtyWT), filepath.Dir(cursorWT)} {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	runGit(mainRepo, "worktree", "add", "-b", "wt-clean", cleanWT)
	runGit(mainRepo, "worktree", "add", "-b", "wt-dirty", dirtyWT)
	runGit(mainRepo, "worktree", "add", "-b", "wt-cursor", cursorWT)

	// Make dirtyWT have uncommitted changes.
	if err := os.WriteFile(filepath.Join(dirtyWT, "untracked.txt"), []byte("wip"), 0o600); err != nil {
		t.Fatal(err)
	}

	if IsGitWorktreeDir(mainRepo) {
		t.Fatalf("mainRepo (.git dir) should not be treated as linked worktree")
	}
	for _, wt := range []string{cleanWT, dirtyWT, cursorWT} {
		if !IsGitWorktreeDir(wt) {
			t.Fatalf("expected %q to be detected as linked git worktree", wt)
		}
	}
	if IsGitWorktreeDir("") || IsGitWorktreeDir(filepath.Join(home, "missing")) {
		t.Fatalf("unexpected IsGitWorktreeDir match on empty/missing dir")
	}

	discovered := DiscoverAgentWorktrees(home, []string{filepath.Join(home, "Workspace")}, 0, 0)
	gotSet := make(map[string]bool, len(discovered))
	for _, p := range discovered {
		gotSet[p] = true
	}
	for _, want := range []string{cleanWT, dirtyWT, cursorWT} {
		if !gotSet[want] {
			t.Errorf("DiscoverAgentWorktrees missing %q (got %v)", want, discovered)
		}
	}

	if st := DefaultCheckWorktreeStatus(context.Background(), cleanWT); st != WorktreeClean {
		t.Errorf("DefaultCheckWorktreeStatus(cleanWT) = %q, want clean", st)
	}
	if st := DefaultCheckWorktreeStatus(context.Background(), dirtyWT); st != WorktreeDirty {
		t.Errorf("DefaultCheckWorktreeStatus(dirtyWT) = %q, want dirty", st)
	}
	if st := DefaultCheckWorktreeStatus(context.Background(), mainRepo); st != WorktreeUnknown {
		t.Errorf("DefaultCheckWorktreeStatus(mainRepo) = %q, want unknown", st)
	}
}

func TestMatchPackageStorePathAndGuardrails(t *testing.T) {
	home := "/Users/dev"
	tmp := t.TempDir()
	rustTarget := filepath.Join(tmp, "crate-a", "target")
	if err := os.MkdirAll(rustTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "crate-a", "Cargo.toml"), []byte("[package]\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name        string
		path        string
		wantKind    PackageStoreKind
		wantHintKey string
		wantPrimary string
	}{
		{
			name:        "uv cache",
			path:        "/Users/dev/Library/Caches/uv",
			wantKind:    StoreUV,
			wantHintKey: "hint.pkg_uv",
			wantPrimary: "uv cache size --human",
		},
		{
			name:        "pnpm store",
			path:        "/Users/dev/Library/pnpm/store",
			wantKind:    StorePnpm,
			wantHintKey: "hint.pkg_pnpm",
			wantPrimary: "pnpm store path",
		},
		{
			name:        "bun install cache",
			path:        "/Users/dev/.bun/install/cache",
			wantKind:    StoreBun,
			wantHintKey: "hint.pkg_bun",
			wantPrimary: "bun pm cache prune --dry-run",
		},
		{
			name:        "cargo registry cache",
			path:        "/Users/dev/.cargo/registry",
			wantKind:    StoreCargo,
			wantHintKey: "hint.pkg_cargo",
			wantPrimary: `du -sh "${CARGO_HOME:-$HOME/.cargo}"/{registry,git}`,
		},
		{
			name:        "rust project target with Cargo.toml",
			path:        rustTarget,
			wantKind:    StoreCargoTarget,
			wantHintKey: "hint.pkg_cargo_target",
			wantPrimary: "cargo clean --dry-run --manifest-path " + `"` + filepath.Join(tmp, "crate-a", "Cargo.toml") + `"`,
		},
		{
			name:        "go build cache",
			path:        "/Users/dev/Library/Caches/go-build",
			wantKind:    StoreGoCache,
			wantHintKey: "hint.pkg_go_cache",
			wantPrimary: "go clean -n -cache",
		},
		{
			name:        "go mod cache",
			path:        "/Users/dev/go/pkg/mod",
			wantKind:    StoreGoModCache,
			wantHintKey: "hint.pkg_go_modcache",
			wantPrimary: "go clean -n -modcache",
		},
		{
			name:        "ms-playwright browsers",
			path:        "/Users/dev/Library/Caches/ms-playwright",
			wantKind:    StorePlaywright,
			wantHintKey: "hint.pkg_playwright",
			wantPrimary: `ls -lh "${PLAYWRIGHT_BROWSERS_PATH:-$HOME/Library/Caches/ms-playwright}"`,
		},
		{
			name:        "homebrew cache",
			path:        "/Users/dev/Library/Caches/Homebrew",
			wantKind:    StoreHomebrew,
			wantHintKey: "hint.pkg_homebrew",
			wantPrimary: "brew cleanup --dry-run",
		},
		{
			name:        "agent worktree defaults fail-closed unknown",
			path:        "/Users/dev/.codex/worktrees/id1/repo",
			wantKind:    StoreAgentWorktree,
			wantHintKey: "hint.worktree_unknown",
			wantPrimary: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, ok := MatchPackageStorePathWithEnv(tc.path, home, PackageStoreEnvConfig{})
			if !ok {
				t.Fatalf("MatchPackageStorePathWithEnv(%q) = false, want true", tc.path)
			}
			if m.Kind != tc.wantKind {
				t.Errorf("Kind = %q, want %q", m.Kind, tc.wantKind)
			}
			if m.HintKey != tc.wantHintKey {
				t.Errorf("HintKey = %q, want %q", m.HintKey, tc.wantHintKey)
			}
			if m.GuidedCommand != tc.wantPrimary {
				t.Errorf("GuidedCommand = %q, want %q", m.GuidedCommand, tc.wantPrimary)
			}

			// Guardrail: NEVER emit `bun pm cache rm` in guided commands.
			for _, cmd := range append([]string{m.GuidedCommand}, m.GuidedCommands...) {
				if strings.Contains(strings.ToLower(cmd), "bun pm cache rm") {
					t.Fatalf("unsafe bun pm cache rm emitted: %q", cmd)
				}
			}
		})
	}

	// Verify WorktreeGuidedMatch guardrails: dirty and unknown emit ZERO commands.
	for _, st := range []WorktreeState{WorktreeDirty, WorktreeUnknown} {
		wm := WorktreeGuidedMatch("/Users/dev/.claude/worktrees/wt-1", st)
		if wm.GuidedCommand != "" || len(wm.GuidedCommands) != 0 {
			t.Fatalf("state=%q leaked removal/guided commands: %+v", st, wm)
		}
	}
	cleanWM := WorktreeGuidedMatch("/Users/dev/.claude/worktrees/wt-1", WorktreeClean)
	if cleanWM.HintKey != "hint.worktree_clean" || len(cleanWM.GuidedCommands) != 3 {
		t.Fatalf("unexpected clean worktree match: %+v", cleanWM)
	}
	if !IsAgentWorktreeCandidate("/Users/dev/.cursor/worktrees/app/w1", home) {
		t.Fatalf("expected cursor worktree path to be candidate")
	}
}
