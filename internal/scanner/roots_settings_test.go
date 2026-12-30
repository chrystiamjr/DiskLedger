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

	roots := RootsForSettingsWithEnv(home, s, classify.EnvConfig{})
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

	env := classify.EnvConfig{
		AI: classify.AIEnvConfig{
			OllamaLaunchctlModels: ollamaOverride,
			TorchHome:             hfHub, // overlaps HF hub -> deduplicated out
		},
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
		Env:     &env,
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
		Env:          &env,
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

func TestContainerRuntimesSparseLogicalVsAllocatedAndOrbStackMount(t *testing.T) {
	home := t.TempDir()

	dockerDir := filepath.Join(home, "Library", "Containers", "com.docker.docker")
	dockerRaw := filepath.Join(dockerDir, "Data", "vms", "0", "data", "Docker.raw")
	orbDir := filepath.Join(home, "Library", "Group Containers", "HUAQ24HBR6.dev.orbstack")
	orbDataImg := filepath.Join(orbDir, "data", "data.img")
	orbMount := filepath.Join(home, "OrbStack")
	colimaDir := filepath.Join(home, ".colima")
	colimaDiff := filepath.Join(colimaDir, "_lima", "default", "diffdisk")
	limaDir := filepath.Join(home, ".lima")
	limaDiff := filepath.Join(limaDir, "ubuntu", "diffdisk")
	derivedDir := filepath.Join(home, "Library", "Developer", "Xcode", "DerivedData")
	derivedProj := filepath.Join(derivedDir, "App-xyz", "build.o")

	for _, p := range []string{dockerRaw, orbDataImg, colimaDiff, limaDiff, derivedProj} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Put a real file inside ~/OrbStack to prove the scanner never traverses it and always reports 0 B mount.
	if err := os.MkdirAll(filepath.Join(orbMount, "docker"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(orbMount, "docker", "should-not-scan.hprof"), make([]byte, 32*1024), 0o600); err != nil {
		t.Fatal(err)
	}

	// Create sparse virtual disk images (large logical limit, small allocated blocks).
	createSparse := func(path string, logicalSize int64) {
		t.Helper()
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte("header")); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		if err := f.Truncate(logicalSize); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	const sparseLogical = 16 * 1024 * 1024 // 16 MiB sparse logical limit
	createSparse(dockerRaw, sparseLogical)
	createSparse(orbDataImg, sparseLogical*2)
	createSparse(colimaDiff, sparseLogical)
	createSparse(limaDiff, sparseLogical)
	if err := os.WriteFile(derivedProj, make([]byte, 8192), 0o600); err != nil {
		t.Fatal(err)
	}

	s := config.DefaultSettings(home)
	s.Presets = config.PresetToggles{Docker: true, Simulators: true}
	roots := RootsForSettingsWithEnv(home, s, classify.EnvConfig{})

	rootSet := make(map[string]bool, len(roots))
	for _, r := range roots {
		rootSet[r] = true
	}
	for _, expected := range []string{dockerDir, orbDir, orbMount, colimaDir, limaDir, derivedDir} {
		if !rootSet[expected] {
			t.Fatalf("expected root %q in %v", expected, roots)
		}
	}

	obs, err := Overview(context.Background(), []string{dockerDir, orbDir, orbMount, colimaDir, limaDir, derivedDir}, Options{HomeDir: home}, nil, nil)
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	byPath := make(map[string]Observation, len(obs))
	for _, item := range obs {
		byPath[item.Path] = item
	}

	// Verify OrbStack data dir shows sparse logical limit > allocated blocks, guided mode, never eligible.
	orbObs := byPath[orbDir]
	if orbObs.ActionMode != policy.ModeGuided || orbObs.Eligible {
		t.Fatalf("orbDir must be guided & non-eligible: %+v", orbObs)
	}
	if orbObs.HintKey != "hint.orbstack_disk" {
		t.Errorf("orbDir HintKey = %q, want hint.orbstack_disk", orbObs.HintKey)
	}
	if orbObs.LogicalBytes == nil || *orbObs.LogicalBytes != sparseLogical*2 {
		t.Errorf("orbDir LogicalBytes = %v, want %d", orbObs.LogicalBytes, sparseLogical*2)
	}
	if orbObs.AllocatedBytes == nil || *orbObs.AllocatedBytes >= *orbObs.LogicalBytes {
		t.Errorf("orbDir AllocatedBytes = %v should be < LogicalBytes (%d)", orbObs.AllocatedBytes, sparseLogical*2)
	}

	// Verify ~/OrbStack is marked as a 0-byte skipped mount, never traversed, never eligible, cannot drill.
	mountObs := byPath[orbMount]
	if mountObs.Kind != "mount" || mountObs.Status != StatusSkippedMount {
		t.Fatalf("orbMount = %+v, want kind=mount status=skipped_mount", mountObs)
	}
	if mountObs.AllocatedBytes == nil || *mountObs.AllocatedBytes != 0 {
		t.Errorf("orbMount AllocatedBytes = %v, want 0", mountObs.AllocatedBytes)
	}
	if mountObs.LogicalBytes == nil || *mountObs.LogicalBytes != 0 {
		t.Errorf("orbMount LogicalBytes = %v, want 0", mountObs.LogicalBytes)
	}
	if mountObs.Eligible || mountObs.CanDrill || mountObs.ActionMode != policy.ModeReadOnly {
		t.Errorf("orbMount must be readonly, non-eligible, non-drillable: %+v", mountObs)
	}

	// Verify InspectRoot on ~/OrbStack also short-circuits as 0-byte mount without walking.
	inspMount, err := InspectRoot(context.Background(), orbMount, Options{HomeDir: home, IncludeFiles: true, MinFileBytes: 1}, nil, nil)
	if err != nil {
		t.Fatalf("InspectRoot(orbMount): %v", err)
	}
	if len(inspMount) != 1 || inspMount[0].Kind != "mount" || inspMount[0].Status != StatusSkippedMount {
		t.Fatalf("InspectRoot(orbMount) = %+v, want single 0-byte mount observation", inspMount)
	}

	// Verify InspectRoot on home directory marks ~/OrbStack child as 0-byte mount and skips it in large file walk.
	homeChildren, err := InspectRoot(context.Background(), home, Options{HomeDir: home, IncludeFiles: true, MinFileBytes: 1}, nil, nil)
	if err != nil {
		t.Fatalf("InspectRoot(home): %v", err)
	}
	foundHomeMount := false
	for _, child := range homeChildren {
		if child.Path == orbMount {
			foundHomeMount = true
			if child.Kind != "mount" || child.Status != StatusSkippedMount || child.AllocatedBytes == nil || *child.AllocatedBytes != 0 {
				t.Errorf("home child orbMount = %+v, want 0-byte mount", child)
			}
		}
		if filepath.Dir(child.Path) == filepath.Join(orbMount, "docker") {
			t.Errorf("InspectRoot unexpectedly traversed into ~/OrbStack: %q", child.Path)
		}
	}
	if !foundHomeMount {
		t.Errorf("expected ~/OrbStack in InspectRoot(home) children")
	}

	// Verify ScanDumps never descends into ~/OrbStack.
	dumps, err := ScanDumps(context.Background(), config.Config{ScanFolders: []string{home}}, home, nil)
	if err != nil {
		t.Fatalf("ScanDumps: %v", err)
	}
	for _, d := range dumps {
		if classify.IsOrbStackMountPath(d.Path, home) {
			t.Fatalf("ScanDumps traversed ~/OrbStack: %q", d.Path)
		}
	}

	// Verify Colima, Lima, and Xcode DerivedData observations are guided and non-eligible.
	for _, p := range []string{dockerDir, colimaDir, limaDir, derivedDir} {
		item := byPath[p]
		if item.ActionMode != policy.ModeGuided || item.Eligible {
			t.Errorf("%q must be guided & non-eligible: %+v", p, item)
		}
		if len(item.GuidedCommands) < 2 {
			t.Errorf("%q GuidedCommands = %v, want multiple copy-only commands", p, item.GuidedCommands)
		}
	}
}

func TestPackageStoresAndAgentWorktreesOverviewGuardrails(t *testing.T) {
	home := t.TempDir()

	uvDir := filepath.Join(home, "Library", "Caches", "uv")
	pnpmDir := filepath.Join(home, "Library", "pnpm", "store")
	bunDir := filepath.Join(home, ".bun", "install", "cache")
	cargoReg := filepath.Join(home, ".cargo", "registry")
	rustTarget := filepath.Join(home, "Workspace", "my-crate", "target")
	goCache := filepath.Join(home, "Library", "Caches", "go-build")
	goMod := filepath.Join(home, "go", "pkg", "mod")
	pwDir := filepath.Join(home, "Library", "Caches", "ms-playwright")
	brewDir := filepath.Join(home, "Library", "Caches", "Homebrew")
	cleanWT := filepath.Join(home, ".codex", "worktrees", "id1", "repo-clean")
	dirtyWT := filepath.Join(home, "Workspace", "app", ".claude", "worktrees", "wt-dirty")

	for _, dir := range []string{uvDir, pnpmDir, bunDir, cargoReg, rustTarget, goCache, goMod, pwDir, brewDir, cleanWT, dirtyWT} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "entry.dat"), make([]byte, 8192), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, "Workspace", "my-crate", "Cargo.toml"), []byte("[package]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Mark linked git worktree files (regular .git file referencing /worktrees/).
	for _, wt := range []string{cleanWT, dirtyWT} {
		if err := os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: /tmp/repo/.git/worktrees/sample\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	s := config.DefaultSettings(home)
	s.Presets = config.PresetToggles{PackageStores: true, AgentWorktrees: true}
	roots := RootsForSettingsWithEnv(home, s, classify.EnvConfig{})

	rootSet := make(map[string]bool, len(roots))
	for _, r := range roots {
		rootSet[r] = true
	}
	expectedRoots := []string{uvDir, pnpmDir, bunDir, cargoReg, rustTarget, goCache, goMod, pwDir, brewDir, cleanWT, dirtyWT}
	for _, want := range expectedRoots {
		if !rootSet[want] {
			t.Fatalf("expected root %q in %v", want, roots)
		}
	}

	wtStub := func(_ context.Context, dir string) classify.WorktreeState {
		if dir == cleanWT {
			return classify.WorktreeClean
		}
		if dir == dirtyWT {
			return classify.WorktreeDirty
		}
		return classify.WorktreeUnknown
	}

	obs, err := Overview(context.Background(), expectedRoots, Options{
		HomeDir:          home,
		WorktreeStatusFn: wtStub,
	}, nil, nil)
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	byPath := make(map[string]Observation, len(obs))
	for _, item := range obs {
		byPath[item.Path] = item
		if item.Eligible {
			t.Errorf("%q must never be directly eligible for quarantine", item.Path)
		}
	}

	if got := byPath[bunDir]; got.ActionMode != policy.ModeGuided || got.HintKey != "hint.pkg_bun" {
		t.Errorf("bunDir = %+v, want guided hint.pkg_bun", got)
	}
	if got := byPath[cleanWT]; got.ActionMode != policy.ModeGuided || got.HintKey != "hint.worktree_clean" || len(got.GuidedCommands) != 3 {
		t.Errorf("cleanWT = %+v, want guided hint.worktree_clean with 3 commands", got)
	}
	if got := byPath[dirtyWT]; got.ActionMode != policy.ModeReadOnly || got.HintKey != "hint.worktree_dirty" || len(got.GuidedCommands) != 0 {
		t.Errorf("dirtyWT = %+v, want readonly hint.worktree_dirty with zero commands", got)
	}
}
