package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/envolvosystems/heap-sweeper/internal/bridge"
	"github.com/envolvosystems/heap-sweeper/internal/classify"
	"github.com/envolvosystems/heap-sweeper/internal/config"
	"github.com/envolvosystems/heap-sweeper/internal/policy"
	"github.com/envolvosystems/heap-sweeper/internal/quarantine"
	"github.com/envolvosystems/heap-sweeper/internal/scanner"
)

type captureEmitter struct {
	mu           sync.Mutex
	observations []scanner.Observation
	doneCh       chan bridge.ScanDoneEvent
}

func newCaptureEmitter() *captureEmitter {
	return &captureEmitter{doneCh: make(chan bridge.ScanDoneEvent, 4)}
}

func (e *captureEmitter) Emit(event string, data any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	switch event {
	case bridge.EventScanObservation:
		if obs, ok := data.(scanner.Observation); ok {
			e.observations = append(e.observations, obs)
		}
	case bridge.EventScanDone:
		if done, ok := data.(bridge.ScanDoneEvent); ok {
			select {
			case e.doneCh <- done:
			default:
			}
		}
	}
}

func (e *captureEmitter) waitDone(timeout time.Duration) (bridge.ScanDoneEvent, error) {
	select {
	case ev := <-e.doneCh:
		return ev, nil
	case <-time.After(timeout):
		return bridge.ScanDoneEvent{}, errors.New("timed out waiting for scan:done")
	}
}

func (e *captureEmitter) snapshotObservations() []scanner.Observation {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]scanner.Observation, len(e.observations))
	copy(out, e.observations)
	return out
}

type scenarioReport struct {
	ID       string         `json:"id"`
	Status   string         `json:"status"`
	Observed string         `json:"observed"`
	Checks   map[string]any `json:"checks"`
}

func sha256File(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

func copyFileOrEmpty(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return os.WriteFile(dst, []byte{}, 0o644)
		}
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}

func findAuditLog(stateDir string) string {
	matches, err := filepath.Glob(filepath.Join(stateDir, "cleanup-*.log"))
	if err != nil || len(matches) == 0 {
		return filepath.Join(stateDir, "cleanup-missing.log")
	}
	return matches[len(matches)-1]
}

func runHappyPath(outDir string) (scenarioReport, error) {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return scenarioReport{}, err
	}
	ws, err := os.MkdirTemp("", "diskledger-e2e-happy-*")
	if err != nil {
		return scenarioReport{}, err
	}
	defer func() { _ = os.RemoveAll(ws) }()

	home := filepath.Join(ws, "home")
	stateDir := filepath.Join(home, ".local", "state", "diskledger")
	settingsPath := filepath.Join(home, ".config", "diskledger", "settings.json")

	cachePkg := filepath.Join(home, ".gradle", "caches", "pkg-a")
	cacheFile := filepath.Join(cachePkg, "artifact.jar")
	dumpFile := filepath.Join(home, "java_error_in_idea_101.hprof")
	dockerRaw := filepath.Join(home, "Library", "Containers", "com.docker.docker", "Data", "vms", "0", "data", "Docker.raw")

	for _, dir := range []string{cachePkg, filepath.Dir(dockerRaw)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return scenarioReport{}, err
		}
	}
	payload := make([]byte, 128*1024)
	for i := range payload {
		payload[i] = byte(i % 251)
	}
	if err := os.WriteFile(cacheFile, payload, 0o644); err != nil {
		return scenarioReport{}, err
	}
	if err := os.WriteFile(dumpFile, payload[:64*1024], 0o644); err != nil {
		return scenarioReport{}, err
	}
	if err := os.WriteFile(dockerRaw, payload[:32*1024], 0o644); err != nil {
		return scenarioReport{}, err
	}
	origHash, err := sha256File(cacheFile)
	if err != nil {
		return scenarioReport{}, err
	}

	em := newCaptureEmitter()
	app := bridge.NewAppWithOptions(bridge.Options{
		HomeDir:      home,
		StateDir:     stateDir,
		SettingsPath: settingsPath,
		VolumePath:   home,
		Emitter:      em,
	})

	settings := config.DefaultSettings(home)
	settings.Presets = config.PresetToggles{
		Docker:      true,
		BuildCaches: true,
		HprofDumps:  true,
	}
	settings.DumpScanFolders = []string{home}
	settings.DumpMinSizeMB = 0
	settings.DumpMinAgeDays = 0
	if _, err := app.SaveSettings(settings); err != nil {
		return scenarioReport{}, err
	}

	if err := app.StartFullScan(); err != nil {
		return scenarioReport{}, err
	}
	done, err := em.waitDone(15 * time.Second)
	if err != nil {
		return scenarioReport{}, err
	}
	if done.Cancelled || done.Error != "" {
		return scenarioReport{}, fmt.Errorf("full scan failed: %+v", done)
	}

	observations := em.snapshotObservations()
	// Also append direct Docker.raw observation via InspectRoot so UI critical view has file-level row.
	inspectEm := newCaptureEmitter()
	inspectApp := bridge.NewAppWithOptions(bridge.Options{
		HomeDir:      home,
		StateDir:     stateDir,
		SettingsPath: settingsPath,
		VolumePath:   home,
		Emitter:      inspectEm,
	})
	if err := inspectApp.InspectRoot(filepath.Dir(dockerRaw), false, 1, 15); err == nil {
		if _, waitErr := inspectEm.waitDone(10 * time.Second); waitErr == nil {
			observations = append(observations, inspectEm.snapshotObservations()...)
		}
	}

	staged, err := app.StageToQuarantine([]string{cachePkg})
	if err != nil || len(staged) != 1 {
		return scenarioReport{}, fmt.Errorf("stage failed: len=%d err=%v", len(staged), err)
	}
	if _, statErr := os.Lstat(cachePkg); !errors.Is(statErr, os.ErrNotExist) {
		return scenarioReport{}, fmt.Errorf("expected cachePkg removed after stage, err=%v", statErr)
	}

	restored, err := app.RestoreFromQuarantine(staged[0].ID)
	if err != nil || restored.Status != quarantine.StatusRestored {
		return scenarioReport{}, fmt.Errorf("restore failed: entry=%+v err=%v", restored, err)
	}
	restoredHash, err := sha256File(cacheFile)
	if err != nil || restoredHash != origHash {
		return scenarioReport{}, fmt.Errorf("restored hash mismatch: got=%s want=%s err=%v", restoredHash, origHash, err)
	}

	staged2, err := app.StageToQuarantine([]string{cachePkg})
	if err != nil || len(staged2) != 1 {
		return scenarioReport{}, fmt.Errorf("second stage failed: %v", err)
	}
	purged, err := app.PurgeQuarantine([]string{staged2[0].ID})
	if err != nil || len(purged) != 1 || purged[0].Status != quarantine.StatusPurged {
		return scenarioReport{}, fmt.Errorf("purge failed: %+v err=%v", purged, err)
	}
	remaining, err := app.ListQuarantine()
	if err != nil || len(remaining) != 0 {
		return scenarioReport{}, fmt.Errorf("expected empty quarantine after purge, got=%d err=%v", len(remaining), err)
	}

	manifestSrc := filepath.Join(stateDir, "quarantine", "manifest.jsonl")
	if err := copyFileOrEmpty(manifestSrc, filepath.Join(outDir, "manifest.jsonl")); err != nil {
		return scenarioReport{}, err
	}
	if err := copyFileOrEmpty(findAuditLog(stateDir), filepath.Join(outDir, "audit.log")); err != nil {
		return scenarioReport{}, err
	}
	if err := writeJSON(filepath.Join(outDir, "observations.json"), map[string]any{
		"homeDir":      home,
		"observations": observations,
		"quarantine":   remaining,
	}); err != nil {
		return scenarioReport{}, err
	}
	if err := writeJSON(filepath.Join(outDir, "filesystem-state.json"), map[string]any{
		"cache_exists_after_purge": fileExists(cachePkg),
		"docker_raw_preserved":     fileExists(dockerRaw),
		"dump_preserved":           fileExists(dumpFile),
		"restored_sha256_match":    restoredHash == origHash,
		"remaining_quarantine":     len(remaining),
	}); err != nil {
		return scenarioReport{}, err
	}

	rep := scenarioReport{
		ID:       "happy-path",
		Status:   "passed",
		Observed: "success",
		Checks: map[string]any{
			"scan_observations":    len(observations),
			"restored_sha256":      restoredHash,
			"purged_count":         len(purged),
			"remaining_quarantine": len(remaining),
		},
	}
	if err := writeJSON(filepath.Join(outDir, "report.json"), rep); err != nil {
		return scenarioReport{}, err
	}
	return rep, nil
}

func runBadPath(outDir string) (scenarioReport, error) {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return scenarioReport{}, err
	}
	ws, err := os.MkdirTemp("", "diskledger-e2e-bad-*")
	if err != nil {
		return scenarioReport{}, err
	}
	defer func() { _ = os.RemoveAll(ws) }()

	home := filepath.Join(ws, "home")
	stateDir := filepath.Join(home, ".local", "state", "diskledger")
	settingsPath := filepath.Join(home, ".config", "diskledger", "settings.json")

	dockerRaw := filepath.Join(home, "Library", "Containers", "com.docker.docker", "Data", "vms", "0", "data", "Docker.raw")
	gitDir := filepath.Join(home, "Workspace", "repo", ".git")
	eligibleFile := filepath.Join(home, ".gradle", "caches", "pkg-b", "item.bin")
	symlinkFile := filepath.Join(home, ".gradle", "caches", "link-to-item.bin")

	// Synthetic local AI/LLM caches (no real Ollama/HF/LM Studio installation required).
	hfHubDir := filepath.Join(home, ".cache", "huggingface", "hub")
	hfModelDir := filepath.Join(hfHubDir, "models--demo--tiny-llm")
	hfBlobFile := filepath.Join(hfModelDir, "blobs", "sha256-deadbeef")
	ollamaOverrideDir := filepath.Join(home, "ollama-gui-override")
	ollamaBlobFile := filepath.Join(ollamaOverrideDir, "blobs", "sha256-ollama")
	lmStudioDir := filepath.Join(home, ".lmstudio", "models", "demo")
	lmStudioLegacyDir := filepath.Join(home, ".cache", "lm-studio")
	torchDir := filepath.Join(home, ".cache", "torch", "hub")

	// Synthetic container runtimes (OrbStack sparse data.img + ~/OrbStack mount, Colima diffdisk)
	// and Xcode (DerivedData + CoreSimulator) for ENV-53 guided detail verification.
	orbDataImg := filepath.Join(home, "Library", "Group Containers", "HUAQ24HBR6.dev.orbstack", "data", "data.img")
	orbMountDir := filepath.Join(home, "OrbStack")
	colimaDiffDisk := filepath.Join(home, ".colima", "_lima", "default", "diffdisk")
	xcodeDerivedProj := filepath.Join(home, "Library", "Developer", "Xcode", "DerivedData", "DemoApp-abc", "build.o")
	coreSimDevice := filepath.Join(home, "Library", "Developer", "CoreSimulator", "Devices", "sim-1", "device.plist")

	// Synthetic modern package stores and coding-agent git worktrees for ENV-54.
	bunCacheDir := filepath.Join(home, ".bun", "install", "cache")
	uvCacheDir := filepath.Join(home, "Library", "Caches", "uv")
	pnpmStoreDir := filepath.Join(home, "Library", "pnpm", "store")
	brewCacheDir := filepath.Join(home, "Library", "Caches", "Homebrew")
	rustTargetDir := filepath.Join(home, "Workspace", "demo-crate", "target")
	cleanWorktreeDir := filepath.Join(home, ".codex", "worktrees", "id1", "repo-clean")
	dirtyWorktreeDir := filepath.Join(home, "Workspace", "repo", ".claude", "worktrees", "wt-dirty")

	for _, dir := range []string{
		filepath.Dir(dockerRaw),
		gitDir,
		filepath.Dir(eligibleFile),
		filepath.Dir(hfBlobFile),
		filepath.Dir(ollamaBlobFile),
		lmStudioDir,
		lmStudioLegacyDir,
		torchDir,
		filepath.Dir(orbDataImg),
		filepath.Join(orbMountDir, "docker"),
		filepath.Dir(colimaDiffDisk),
		filepath.Dir(xcodeDerivedProj),
		filepath.Dir(coreSimDevice),
		bunCacheDir,
		uvCacheDir,
		pnpmStoreDir,
		brewCacheDir,
		rustTargetDir,
		cleanWorktreeDir,
		dirtyWorktreeDir,
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return scenarioReport{}, err
		}
	}
	for _, f := range []string{
		filepath.Join(bunCacheDir, "pkg.tgz"),
		filepath.Join(uvCacheDir, "wheel.whl"),
		filepath.Join(pnpmStoreDir, "pkg.bin"),
		filepath.Join(brewCacheDir, "bottle.tar.gz"),
		filepath.Join(rustTargetDir, "artifact.rlib"),
		filepath.Join(cleanWorktreeDir, "main.go"),
		filepath.Join(dirtyWorktreeDir, "wip.go"),
	} {
		if err := os.WriteFile(f, make([]byte, 16*1024), 0o644); err != nil {
			return scenarioReport{}, err
		}
	}
	if err := os.WriteFile(filepath.Join(home, "Workspace", "demo-crate", "Cargo.toml"), []byte("[package]\nname=\"demo\"\n"), 0o644); err != nil {
		return scenarioReport{}, err
	}
	for _, wt := range []string{cleanWorktreeDir, dirtyWorktreeDir} {
		if err := os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: /tmp/repo/.git/worktrees/e2e\n"), 0o644); err != nil {
			return scenarioReport{}, err
		}
	}
	// Backdate bunCacheDir and cleanWorktreeDir by 45 days so the E2E age filter (>= 30d) can verify filtering.
	oldTime := time.Now().Add(-45 * 24 * time.Hour)
	for _, aged := range []string{bunCacheDir, cleanWorktreeDir, dirtyWorktreeDir} {
		if err := os.Chtimes(aged, oldTime, oldTime); err != nil {
			return scenarioReport{}, err
		}
	}
	createSparseFile := func(path string, logicalBytes int64) error {
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		if _, err := f.Write([]byte("sparse-vm-disk-header")); err != nil {
			_ = f.Close()
			return err
		}
		if err := f.Truncate(logicalBytes); err != nil {
			_ = f.Close()
			return err
		}
		return f.Close()
	}
	if err := createSparseFile(dockerRaw, 16*1024*1024); err != nil {
		return scenarioReport{}, err
	}
	if err := createSparseFile(orbDataImg, 32*1024*1024); err != nil {
		return scenarioReport{}, err
	}
	if err := createSparseFile(colimaDiffDisk, 16*1024*1024); err != nil {
		return scenarioReport{}, err
	}
	if err := os.WriteFile(filepath.Join(orbMountDir, "docker", "live-mount-entry"), make([]byte, 16*1024), 0o644); err != nil {
		return scenarioReport{}, err
	}
	if err := os.WriteFile(xcodeDerivedProj, make([]byte, 24*1024), 0o644); err != nil {
		return scenarioReport{}, err
	}
	if err := os.WriteFile(coreSimDevice, make([]byte, 12*1024), 0o644); err != nil {
		return scenarioReport{}, err
	}
	if err := os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		return scenarioReport{}, err
	}
	if err := os.WriteFile(eligibleFile, []byte("original-staged-payload"), 0o644); err != nil {
		return scenarioReport{}, err
	}
	if err := os.Symlink(eligibleFile, symlinkFile); err != nil {
		return scenarioReport{}, err
	}
	for _, f := range []string{
		hfBlobFile,
		ollamaBlobFile,
		filepath.Join(lmStudioDir, "model.gguf"),
		filepath.Join(lmStudioLegacyDir, "legacy.gguf"),
		filepath.Join(torchDir, "weights.pt"),
	} {
		if err := os.WriteFile(f, make([]byte, 32*1024), 0o644); err != nil {
			return scenarioReport{}, err
		}
	}

	launchctlStub := func(_ context.Context, key string) string {
		if key == "OLLAMA_MODELS" {
			return ollamaOverrideDir
		}
		return ""
	}

	app := bridge.NewAppWithOptions(bridge.Options{
		HomeDir:           home,
		StateDir:          stateDir,
		SettingsPath:      settingsPath,
		VolumePath:        home,
		LaunchctlLookupFn: launchctlStub,
	})

	_, dockerErr := app.StageToQuarantine([]string{dockerRaw})
	_, orbErr := app.StageToQuarantine([]string{orbDataImg})
	_, orbMountErr := app.StageToQuarantine([]string{orbMountDir})
	_, colimaErr := app.StageToQuarantine([]string{colimaDiffDisk})
	_, derivedErr := app.StageToQuarantine([]string{filepath.Dir(xcodeDerivedProj)})
	_, bunErr := app.StageToQuarantine([]string{bunCacheDir})
	_, dirtyWTErr := app.StageToQuarantine([]string{dirtyWorktreeDir})
	_, cleanWTErr := app.StageToQuarantine([]string{cleanWorktreeDir})
	_, gitErr := app.StageToQuarantine([]string{gitDir})
	_, symlinkErr := app.StageToQuarantine([]string{symlinkFile})
	_, hfBlobErr := app.StageToQuarantine([]string{hfBlobFile})
	_, hfModelErr := app.StageToQuarantine([]string{hfModelDir})
	_, dotCacheErr := app.StageToQuarantine([]string{filepath.Join(home, ".cache")})

	if !errors.Is(dockerErr, quarantine.ErrNotEligible) {
		return scenarioReport{}, fmt.Errorf("expected ErrNotEligible for Docker.raw, got %v", dockerErr)
	}
	if !errors.Is(orbErr, quarantine.ErrNotEligible) {
		return scenarioReport{}, fmt.Errorf("expected ErrNotEligible for OrbStack data.img, got %v", orbErr)
	}
	if !errors.Is(orbMountErr, quarantine.ErrNotEligible) {
		return scenarioReport{}, fmt.Errorf("expected ErrNotEligible for ~/OrbStack mount, got %v", orbMountErr)
	}
	if !errors.Is(colimaErr, quarantine.ErrNotEligible) {
		return scenarioReport{}, fmt.Errorf("expected ErrNotEligible for Colima diffdisk, got %v", colimaErr)
	}
	if !errors.Is(derivedErr, quarantine.ErrNotEligible) {
		return scenarioReport{}, fmt.Errorf("expected ErrNotEligible for Xcode DerivedData, got %v", derivedErr)
	}
	if !errors.Is(bunErr, quarantine.ErrNotEligible) {
		return scenarioReport{}, fmt.Errorf("expected ErrNotEligible for Bun cache, got %v", bunErr)
	}
	if !errors.Is(dirtyWTErr, quarantine.ErrNotEligible) {
		return scenarioReport{}, fmt.Errorf("expected ErrNotEligible for dirty worktree, got %v", dirtyWTErr)
	}
	if !errors.Is(cleanWTErr, quarantine.ErrNotEligible) {
		return scenarioReport{}, fmt.Errorf("expected ErrNotEligible for clean worktree, got %v", cleanWTErr)
	}
	if !errors.Is(gitErr, quarantine.ErrNotEligible) {
		return scenarioReport{}, fmt.Errorf("expected ErrNotEligible for .git, got %v", gitErr)
	}
	if !errors.Is(symlinkErr, quarantine.ErrNotEligible) {
		return scenarioReport{}, fmt.Errorf("expected ErrNotEligible for symlink, got %v", symlinkErr)
	}
	if !errors.Is(hfBlobErr, quarantine.ErrNotEligible) {
		return scenarioReport{}, fmt.Errorf("expected ErrNotEligible for HF Hub blob file, got %v", hfBlobErr)
	}
	if !errors.Is(hfModelErr, quarantine.ErrNotEligible) {
		return scenarioReport{}, fmt.Errorf("expected ErrNotEligible for HF Hub nested model dir, got %v", hfModelErr)
	}
	if !errors.Is(dotCacheErr, quarantine.ErrNotEligible) {
		return scenarioReport{}, fmt.Errorf("expected ErrNotEligible for parent .cache containing HF Hub, got %v", dotCacheErr)
	}

	// Verify full scan discovers synthetic AI/LLM caches strictly as guided/non-eligible.
	aiEm := newCaptureEmitter()
	aiApp := bridge.NewAppWithOptions(bridge.Options{
		HomeDir:           home,
		StateDir:          stateDir,
		SettingsPath:      settingsPath,
		VolumePath:        home,
		Emitter:           aiEm,
		LaunchctlLookupFn: launchctlStub,
	})
	aiSettings := config.DefaultSettings(home)
	aiSettings.Presets = config.PresetToggles{AIModels: true}
	if _, err := aiApp.SaveSettings(aiSettings); err != nil {
		return scenarioReport{}, err
	}
	if err := aiApp.StartFullScan(); err != nil {
		return scenarioReport{}, err
	}
	aiDone, err := aiEm.waitDone(15 * time.Second)
	if err != nil || aiDone.Error != "" || aiDone.Cancelled {
		return scenarioReport{}, fmt.Errorf("AI radar full scan failed: done=%+v err=%v", aiDone, err)
	}
	aiObservations := aiEm.snapshotObservations()
	if len(aiObservations) < 5 {
		return scenarioReport{}, fmt.Errorf("expected >=5 AI observations, got %d", len(aiObservations))
	}
	for _, obs := range aiObservations {
		if obs.Category != classify.AIModels || obs.ActionMode != policy.ModeGuided || obs.Eligible {
			return scenarioReport{}, fmt.Errorf("AI observation violated read-only/guided guardrail: %+v", obs)
		}
	}

	// Verify drill-down inside HF Hub keeps nested children guided/non-eligible.
	hfDrillEm := newCaptureEmitter()
	hfDrillApp := bridge.NewAppWithOptions(bridge.Options{
		HomeDir:           home,
		StateDir:          stateDir,
		SettingsPath:      settingsPath,
		VolumePath:        home,
		Emitter:           hfDrillEm,
		LaunchctlLookupFn: launchctlStub,
	})
	if err := hfDrillApp.InspectRoot(hfHubDir, true, 1, 15); err != nil {
		return scenarioReport{}, err
	}
	if _, err := hfDrillEm.waitDone(10 * time.Second); err != nil {
		return scenarioReport{}, err
	}
	hfDrillObservations := hfDrillEm.snapshotObservations()
	if len(hfDrillObservations) == 0 {
		return scenarioReport{}, errors.New("expected non-empty HF Hub drill-down observations")
	}
	for _, child := range hfDrillObservations {
		if child.ActionMode != policy.ModeGuided || child.Eligible {
			return scenarioReport{}, fmt.Errorf("HF Hub child violated no-partial-quarantine guardrail: %+v", child)
		}
	}

	// Verify full scan discovers synthetic container runtimes (Docker, OrbStack, ~/OrbStack 0-byte mount, Colima)
	// and Xcode (CoreSimulator, DerivedData) strictly read-only / guided with sparse logical vs allocated metrics.
	runtimeEm := newCaptureEmitter()
	runtimeApp := bridge.NewAppWithOptions(bridge.Options{
		HomeDir:      home,
		StateDir:     stateDir,
		SettingsPath: settingsPath,
		VolumePath:   home,
		Emitter:      runtimeEm,
	})
	runtimeSettings := config.DefaultSettings(home)
	runtimeSettings.Presets = config.PresetToggles{Docker: true, Simulators: true}
	if _, err := runtimeApp.SaveSettings(runtimeSettings); err != nil {
		return scenarioReport{}, err
	}
	if err := runtimeApp.StartFullScan(); err != nil {
		return scenarioReport{}, err
	}
	runtimeDone, err := runtimeEm.waitDone(15 * time.Second)
	if err != nil || runtimeDone.Error != "" || runtimeDone.Cancelled {
		return scenarioReport{}, fmt.Errorf("container/xcode scan failed: done=%+v err=%v", runtimeDone, err)
	}
	runtimeObservations := runtimeEm.snapshotObservations()
	foundOrbMountZero := false
	foundOrbSparse := false
	for _, obs := range runtimeObservations {
		if obs.Eligible {
			return scenarioReport{}, fmt.Errorf("container/xcode observation unexpectedly eligible: %+v", obs)
		}
		if obs.HintKey == "hint.orbstack_mount" {
			if obs.Kind != "mount" || obs.Status != scanner.StatusSkippedMount || obs.AllocatedBytes == nil || *obs.AllocatedBytes != 0 {
				return scenarioReport{}, fmt.Errorf("~/OrbStack observation violated 0-byte mount contract: %+v", obs)
			}
			foundOrbMountZero = true
		}
		if obs.HintKey == "hint.orbstack_disk" {
			if obs.LogicalBytes == nil || obs.AllocatedBytes == nil || *obs.LogicalBytes <= *obs.AllocatedBytes {
				return scenarioReport{}, fmt.Errorf("OrbStack disk expected logical > allocated: %+v", obs)
			}
			foundOrbSparse = true
		}
	}
	if !foundOrbMountZero || !foundOrbSparse {
		return scenarioReport{}, fmt.Errorf("missing expected OrbStack observations: mount=%v sparse=%v", foundOrbMountZero, foundOrbSparse)
	}

	// Verify full scan discovers ENV-54 modern package stores + clean/dirty agent worktrees safely.
	pkgEm := newCaptureEmitter()
	pkgApp := bridge.NewAppWithOptions(bridge.Options{
		HomeDir:      home,
		StateDir:     stateDir,
		SettingsPath: settingsPath,
		VolumePath:   home,
		Emitter:      pkgEm,
		WorktreeStatusFn: func(_ context.Context, dir string) classify.WorktreeState {
			if dir == cleanWorktreeDir {
				return classify.WorktreeClean
			}
			if dir == dirtyWorktreeDir {
				return classify.WorktreeDirty
			}
			return classify.WorktreeUnknown
		},
	})
	pkgSettings := config.DefaultSettings(home)
	pkgSettings.Presets = config.PresetToggles{PackageStores: true, AgentWorktrees: true}
	if _, err := pkgApp.SaveSettings(pkgSettings); err != nil {
		return scenarioReport{}, err
	}
	if err := pkgApp.StartFullScan(); err != nil {
		return scenarioReport{}, err
	}
	pkgDone, err := pkgEm.waitDone(15 * time.Second)
	if err != nil || pkgDone.Error != "" || pkgDone.Cancelled {
		return scenarioReport{}, fmt.Errorf("package stores/worktrees scan failed: done=%+v err=%v", pkgDone, err)
	}
	pkgObservations := pkgEm.snapshotObservations()
	foundDirtyWT := false
	foundCleanWT := false
	foundBun := false
	for _, obs := range pkgObservations {
		if obs.Eligible {
			return scenarioReport{}, fmt.Errorf("ENV-54 observation unexpectedly eligible: %+v", obs)
		}
		if obs.HintKey == "hint.pkg_bun" {
			foundBun = true
		}
		if obs.HintKey == "hint.worktree_dirty" {
			if obs.ActionMode != policy.ModeReadOnly || len(obs.GuidedCommands) != 0 {
				return scenarioReport{}, fmt.Errorf("dirty worktree violated fail-closed guardrail: %+v", obs)
			}
			foundDirtyWT = true
		}
		if obs.HintKey == "hint.worktree_clean" {
			if obs.ActionMode != policy.ModeGuided || len(obs.GuidedCommands) == 0 {
				return scenarioReport{}, fmt.Errorf("clean worktree missing guided commands: %+v", obs)
			}
			foundCleanWT = true
		}
	}
	if !foundBun || !foundDirtyWT || !foundCleanWT {
		return scenarioReport{}, fmt.Errorf("missing ENV-54 observations: bun=%v dirty=%v clean=%v", foundBun, foundDirtyWT, foundCleanWT)
	}

	// Stage eligible file, recreate original path with new content, and verify Restore refuses overwrite.
	staged, err := app.StageToQuarantine([]string{eligibleFile})
	if err != nil || len(staged) != 1 {
		return scenarioReport{}, fmt.Errorf("stage eligibleFile failed: %v", err)
	}
	if err := os.WriteFile(eligibleFile, []byte("new-conflicting-content"), 0o644); err != nil {
		return scenarioReport{}, err
	}
	_, collisionErr := app.RestoreFromQuarantine(staged[0].ID)
	if !errors.Is(collisionErr, quarantine.ErrDestinationExists) {
		return scenarioReport{}, fmt.Errorf("expected ErrDestinationExists on restore collision, got %v", collisionErr)
	}

	conflictBody, err := os.ReadFile(eligibleFile)
	if err != nil || string(conflictBody) != "new-conflicting-content" {
		return scenarioReport{}, fmt.Errorf("conflicting destination was altered: %q err=%v", string(conflictBody), err)
	}
	remaining, err := app.ListQuarantine()
	if err != nil || len(remaining) != 1 || remaining[0].Status != quarantine.StatusStaged {
		return scenarioReport{}, fmt.Errorf("staged entry should remain safe after collision: %+v err=%v", remaining, err)
	}

	inspectEm := newCaptureEmitter()
	inspectApp := bridge.NewAppWithOptions(bridge.Options{
		HomeDir:      home,
		StateDir:     stateDir,
		SettingsPath: settingsPath,
		VolumePath:   home,
		Emitter:      inspectEm,
	})
	if err := inspectApp.InspectRoot(filepath.Dir(dockerRaw), false, 1, 15); err == nil {
		_, _ = inspectEm.waitDone(10 * time.Second)
	}
	observations := inspectEm.snapshotObservations()

	manifestSrc := filepath.Join(stateDir, "quarantine", "manifest.jsonl")
	if err := copyFileOrEmpty(manifestSrc, filepath.Join(outDir, "manifest.jsonl")); err != nil {
		return scenarioReport{}, err
	}
	if err := copyFileOrEmpty(findAuditLog(stateDir), filepath.Join(outDir, "audit.log")); err != nil {
		return scenarioReport{}, err
	}
	if err := writeJSON(filepath.Join(outDir, "observations.json"), map[string]any{
		"homeDir":             home,
		"observations":        observations,
		"aiObservations":      aiObservations,
		"runtimeObservations": runtimeObservations,
		"pkgObservations":     pkgObservations,
		"hfDrillPath":         hfHubDir,
		"hfDrillObservations": hfDrillObservations,
		"quarantine":          remaining,
	}); err != nil {
		return scenarioReport{}, err
	}
	if err := writeJSON(filepath.Join(outDir, "filesystem-state.json"), map[string]any{
		"docker_raw_intact":         fileExists(dockerRaw),
		"orbstack_data_intact":      fileExists(orbDataImg),
		"colima_diffdisk_intact":    fileExists(colimaDiffDisk),
		"xcode_derived_intact":      fileExists(xcodeDerivedProj),
		"bun_cache_intact":          fileExists(bunCacheDir),
		"dirty_worktree_intact":     fileExists(dirtyWorktreeDir),
		"git_dir_intact":            fileExists(filepath.Join(gitDir, "HEAD")),
		"symlink_intact":            fileExists(symlinkFile),
		"hf_blob_intact":            fileExists(hfBlobFile),
		"ollama_override_intact":    fileExists(ollamaBlobFile),
		"destination_not_overwrite": string(conflictBody) == "new-conflicting-content",
		"staged_item_preserved":     len(remaining) == 1,
	}); err != nil {
		return scenarioReport{}, err
	}

	rep := scenarioReport{
		ID:       "bad-path",
		Status:   "passed",
		Observed: "rejected_protected",
		Checks: map[string]any{
			"docker_rejected":             errors.Is(dockerErr, quarantine.ErrNotEligible),
			"orbstack_disk_rejected":      errors.Is(orbErr, quarantine.ErrNotEligible),
			"orbstack_mount_rejected":     errors.Is(orbMountErr, quarantine.ErrNotEligible),
			"colima_diffdisk_rejected":    errors.Is(colimaErr, quarantine.ErrNotEligible),
			"xcode_derived_rejected":      errors.Is(derivedErr, quarantine.ErrNotEligible),
			"bun_cache_rejected":          errors.Is(bunErr, quarantine.ErrNotEligible),
			"dirty_worktree_rejected":     errors.Is(dirtyWTErr, quarantine.ErrNotEligible),
			"clean_worktree_rejected":     errors.Is(cleanWTErr, quarantine.ErrNotEligible),
			"git_rejected":                errors.Is(gitErr, quarantine.ErrNotEligible),
			"symlink_rejected":            errors.Is(symlinkErr, quarantine.ErrNotEligible),
			"hf_hub_partial_rejected":     errors.Is(hfBlobErr, quarantine.ErrNotEligible) && errors.Is(hfModelErr, quarantine.ErrNotEligible),
			"hf_hub_parent_rejected":      errors.Is(dotCacheErr, quarantine.ErrNotEligible),
			"ai_radar_observations":       len(aiObservations),
			"runtime_guided_observations": len(runtimeObservations),
			"pkg_worktree_observations":   len(pkgObservations),
			"restore_collision_rejected":  errors.Is(collisionErr, quarantine.ErrDestinationExists),
		},
	}
	if err := writeJSON(filepath.Join(outDir, "report.json"), rep); err != nil {
		return scenarioReport{}, err
	}
	return rep, nil
}

func fileExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func main() {
	outDir := flag.String("out", "", "Output directory for scenario evidence")
	flag.Parse()
	if *outDir == "" {
		fmt.Fprintln(os.Stderr, "Usage: go run ./cmd/e2e-driver --out <dir>")
		os.Exit(2)
	}

	happy, err := runHappyPath(filepath.Join(*outDir, "scenarios", "happy-path"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "happy-path failed: %v\n", err)
		os.Exit(1)
	}
	bad, err := runBadPath(filepath.Join(*outDir, "scenarios", "bad-path"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "bad-path failed: %v\n", err)
		os.Exit(1)
	}

	summary := map[string]any{
		"status": "passed",
		"cases":  []scenarioReport{happy, bad},
	}
	if err := writeJSON(filepath.Join(*outDir, "driver-summary.json"), summary); err != nil {
		fmt.Fprintf(os.Stderr, "write driver summary: %v\n", err)
		os.Exit(1)
	}
}
