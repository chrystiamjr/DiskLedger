package scanner

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/envolvosystems/heap-sweeper/internal/classify"
	"github.com/envolvosystems/heap-sweeper/internal/config"
	"github.com/envolvosystems/heap-sweeper/internal/policy"
	"github.com/envolvosystems/heap-sweeper/internal/safepath"
)

func writeBytes(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	buf := make([]byte, size)
	for i := range buf {
		buf[i] = byte((i % 251) + 1)
	}
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestInspectRootHardLinksSymlinksAndSparse(t *testing.T) {
	root := t.TempDir()

	// File A (2 MiB allocated) + hard link B -> A.
	const twoMiB = 2 * 1024 * 1024
	fileA := filepath.Join(root, "a_file.bin")
	fileB := filepath.Join(root, "b_hardlink.bin")
	writeBytes(t, fileA, twoMiB)
	if err := os.Link(fileA, fileB); err != nil {
		t.Fatalf("hard link %s -> %s: %v", fileB, fileA, err)
	}

	// Sparse file (4 MiB logical, 0 bytes written).
	const fourMiB = 4 * 1024 * 1024
	sparsePath := filepath.Join(root, "c_sparse.bin")
	sf, err := os.Create(sparsePath)
	if err != nil {
		t.Fatalf("create sparse file: %v", err)
	}
	if err := sf.Truncate(fourMiB); err != nil {
		sf.Close()
		t.Fatalf("truncate sparse file: %v", err)
	}
	if err := sf.Close(); err != nil {
		t.Fatalf("close sparse file: %v", err)
	}

	// Symlink C -> /etc (must never be followed).
	symlinkPath := filepath.Join(root, "d_symlink")
	if err := os.Symlink("/etc", symlinkPath); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	// Subdirectory D containing a 1 MiB file + an internal hard link to verify
	// measureDir deduplicates hard links within a directory.
	const oneMiB = 1 * 1024 * 1024
	subDir := filepath.Join(root, "e_subdir")
	subFile1 := filepath.Join(subDir, "data1.bin")
	subFile2 := filepath.Join(subDir, "data2_link.bin")
	writeBytes(t, subFile1, oneMiB)
	if err := os.Link(subFile1, subFile2); err != nil {
		t.Fatalf("subdir hard link: %v", err)
	}

	var streamed []Observation
	obs, err := InspectRoot(context.Background(), root, Options{HomeDir: root}, func(o Observation) {
		streamed = append(streamed, o)
	}, nil)
	if err != nil {
		t.Fatalf("InspectRoot returned error: %v", err)
	}
	if len(streamed) != len(obs) {
		t.Fatalf("streamed count %d != returned count %d", len(streamed), len(obs))
	}

	byPath := make(map[string]Observation, len(obs))
	for _, o := range obs {
		byPath[o.Path] = o
	}

	// Verify file A.
	obsA, ok := byPath[fileA]
	if !ok {
		t.Fatalf("missing observation for %s", fileA)
	}
	if obsA.Status != StatusComplete {
		t.Errorf("file A status = %q, want %q", obsA.Status, StatusComplete)
	}
	if obsA.Kind != "file" {
		t.Errorf("file A kind = %q, want %q", obsA.Kind, "file")
	}
	if obsA.AllocatedBytes == nil || *obsA.AllocatedBytes <= 0 {
		t.Errorf("file A allocatedBytes = %v, want > 0", obsA.AllocatedBytes)
	}
	if obsA.LogicalBytes == nil || *obsA.LogicalBytes != twoMiB {
		t.Errorf("file A logicalBytes = %v, want %d", obsA.LogicalBytes, twoMiB)
	}
	if obsA.HardLinks != 2 {
		t.Errorf("file A hardLinks = %d, want 2", obsA.HardLinks)
	}
	if obsA.CanDrill {
		t.Errorf("file A canDrill = true, want false")
	}

	// Verify hard link B (must not double count allocated bytes).
	obsB, ok := byPath[fileB]
	if !ok {
		t.Fatalf("missing observation for %s", fileB)
	}
	if obsB.Status != StatusDuplicateHardlink {
		t.Errorf("file B status = %q, want %q", obsB.Status, StatusDuplicateHardlink)
	}
	if obsB.AllocatedBytes != nil {
		t.Errorf("file B allocatedBytes = %d, want nil", *obsB.AllocatedBytes)
	}
	if obsB.LogicalBytes == nil || *obsB.LogicalBytes != twoMiB {
		t.Errorf("file B logicalBytes = %v, want %d", obsB.LogicalBytes, twoMiB)
	}
	if obsB.HardLinks != 2 {
		t.Errorf("file B hardLinks = %d, want 2", obsB.HardLinks)
	}

	// Verify sparse file: logical == 4 MiB, allocated < logical.
	obsSparse, ok := byPath[sparsePath]
	if !ok {
		t.Fatalf("missing observation for %s", sparsePath)
	}
	if obsSparse.Status != StatusComplete {
		t.Errorf("sparse status = %q, want %q", obsSparse.Status, StatusComplete)
	}
	if obsSparse.LogicalBytes == nil || *obsSparse.LogicalBytes != fourMiB {
		t.Errorf("sparse logicalBytes = %v, want %d", obsSparse.LogicalBytes, fourMiB)
	}
	if obsSparse.AllocatedBytes == nil || *obsSparse.AllocatedBytes >= *obsSparse.LogicalBytes {
		t.Errorf("sparse allocatedBytes = %v, want < logical (%d)", obsSparse.AllocatedBytes, fourMiB)
	}

	// Verify symlink C.
	obsSym, ok := byPath[symlinkPath]
	if !ok {
		t.Fatalf("missing observation for %s", symlinkPath)
	}
	if obsSym.Kind != "symlink" {
		t.Errorf("symlink kind = %q, want %q", obsSym.Kind, "symlink")
	}
	if obsSym.Status != StatusSkippedSymlink {
		t.Errorf("symlink status = %q, want %q", obsSym.Status, StatusSkippedSymlink)
	}
	if obsSym.AllocatedBytes != nil {
		t.Errorf("symlink allocatedBytes = %d, want nil", *obsSym.AllocatedBytes)
	}
	if obsSym.Eligible || obsSym.ActionMode != policy.ModeReadOnly {
		t.Errorf("symlink policy = (%q, %v), want (%q, false)", obsSym.ActionMode, obsSym.Eligible, policy.ModeReadOnly)
	}
	if obsSym.CanDrill {
		t.Errorf("symlink canDrill = true, want false")
	}

	// Verify subdirectory D (measured as directory, CanDrill==true, hardlink not double counted).
	obsDir, ok := byPath[subDir]
	if !ok {
		t.Fatalf("missing observation for %s", subDir)
	}
	if obsDir.Kind != "directory" {
		t.Errorf("subdir kind = %q, want %q", obsDir.Kind, "directory")
	}
	if obsDir.Status != StatusComplete {
		t.Errorf("subdir status = %q, want %q", obsDir.Status, StatusComplete)
	}
	if !obsDir.CanDrill {
		t.Errorf("subdir canDrill = false, want true")
	}
	if obsDir.AllocatedBytes == nil || *obsDir.AllocatedBytes < oneMiB {
		t.Errorf("subdir allocatedBytes = %v, want >= %d", obsDir.AllocatedBytes, oneMiB)
	}
	if *obsDir.AllocatedBytes >= 2*oneMiB {
		t.Errorf("subdir allocatedBytes = %d, hardlink inside subdir was double-counted", *obsDir.AllocatedBytes)
	}
}

func TestOverviewPermissionDeniedDistinctFromTimeout(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("skipping permission test when running as root")
	}

	base := t.TempDir()
	lockedDir := filepath.Join(base, "locked-root")
	if err := os.Mkdir(lockedDir, 0o700); err != nil {
		t.Fatalf("mkdir lockedDir: %v", err)
	}
	writeBytes(t, filepath.Join(lockedDir, "secret.bin"), 4096)
	if err := os.Chmod(lockedDir, 0o000); err != nil {
		t.Fatalf("chmod 0000 lockedDir: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(lockedDir, 0o700)
	})

	// Also test a readable root with a nested chmod 0000 dir -> StatusPartial.
	partialRoot := filepath.Join(base, "partial-root")
	writeBytes(t, filepath.Join(partialRoot, "visible.bin"), 64*1024)
	nestedLocked := filepath.Join(partialRoot, "nested-locked")
	if err := os.Mkdir(nestedLocked, 0o700); err != nil {
		t.Fatalf("mkdir nestedLocked: %v", err)
	}
	if err := os.Chmod(nestedLocked, 0o000); err != nil {
		t.Fatalf("chmod 0000 nestedLocked: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(nestedLocked, 0o700)
	})

	obs, err := Overview(context.Background(), []string{lockedDir, partialRoot}, Options{
		Workers: 2,
		Timeout: 5 * time.Second,
		Budget:  10 * time.Second,
		HomeDir: base,
	}, nil, nil)
	if err != nil {
		t.Fatalf("Overview error: %v", err)
	}

	byPath := make(map[string]Observation, len(obs))
	for _, o := range obs {
		byPath[o.Path] = o
	}

	lockedObs, ok := byPath[lockedDir]
	if !ok {
		t.Fatalf("missing observation for lockedDir")
	}
	if lockedObs.Status != StatusPermissionDenied {
		t.Errorf("lockedDir status = %q, want %q (not complete, not timeout)", lockedObs.Status, StatusPermissionDenied)
	}
	if lockedObs.AllocatedBytes != nil {
		t.Errorf("lockedDir allocatedBytes = %d, want nil", *lockedObs.AllocatedBytes)
	}
	if lockedObs.CanDrill {
		t.Errorf("lockedDir canDrill = true, want false")
	}
	if lockedObs.Eligible || lockedObs.ActionMode != policy.ModeReadOnly {
		t.Errorf("lockedDir policy = (%q, %v), want (%q, false)", lockedObs.ActionMode, lockedObs.Eligible, policy.ModeReadOnly)
	}

	partialObs, ok := byPath[partialRoot]
	if !ok {
		t.Fatalf("missing observation for partialRoot")
	}
	if partialObs.Status != StatusPartial {
		t.Errorf("partialRoot status = %q, want %q", partialObs.Status, StatusPartial)
	}
	if partialObs.AllocatedBytes == nil || *partialObs.AllocatedBytes <= 0 {
		t.Errorf("partialRoot allocatedBytes = %v, want > 0", partialObs.AllocatedBytes)
	}
	if !strings.Contains(strings.ToLower(partialObs.Detail), "permission") &&
		!strings.Contains(strings.ToLower(partialObs.Detail), "unreadable") {
		t.Errorf("partialRoot detail = %q, expected unreadable/permission note", partialObs.Detail)
	}
}

func TestOverviewTimeoutStatus(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "slow-area")
	for i := 0; i < 20; i++ {
		writeBytes(t, filepath.Join(root, "sub", filepath.Base(t.Name()), string(rune('a'+i))+".bin"), 4096)
	}

	// A 1ns per-area timeout with a generous budget guarantees DeadlineExceeded inside the area.
	obs, err := Overview(context.Background(), []string{root}, Options{
		Workers: 1,
		Timeout: 1 * time.Nanosecond,
		Budget:  5 * time.Second,
		HomeDir: base,
	}, nil, nil)
	if err != nil {
		t.Fatalf("Overview error: %v", err)
	}
	if len(obs) != 1 {
		t.Fatalf("len(obs) = %d, want 1", len(obs))
	}
	if obs[0].Status != StatusTimeout {
		t.Errorf("status = %q, want %q", obs[0].Status, StatusTimeout)
	}
	if obs[0].AllocatedBytes != nil {
		t.Errorf("timeout allocatedBytes = %d, want nil", *obs[0].AllocatedBytes)
	}
}

func TestOverviewCancellationPreservesCompletedResults(t *testing.T) {
	base := t.TempDir()
	roots := make([]string, 4)
	for i := range roots {
		roots[i] = filepath.Join(base, "area-"+string(rune('1'+i)))
		writeBytes(t, filepath.Join(roots[i], "payload.bin"), 32*1024)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var (
		mu       sync.Mutex
		streamed []Observation
		progress []ProgressEvent
	)
	obs, err := Overview(ctx, roots, Options{
		Workers: 1,
		Timeout: 5 * time.Second,
		Budget:  10 * time.Second,
		HomeDir: base,
	}, func(o Observation) {
		mu.Lock()
		streamed = append(streamed, o)
		mu.Unlock()
		if o.Status == StatusComplete {
			cancel()
		}
	}, func(p ProgressEvent) {
		mu.Lock()
		progress = append(progress, p)
		mu.Unlock()
	})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Overview err = %v, want context.Canceled", err)
	}
	if len(obs) != len(roots) {
		t.Fatalf("len(obs) = %d, want %d", len(obs), len(roots))
	}

	completedCount := 0
	cancelledOrUnscanned := 0
	for _, o := range obs {
		switch o.Status {
		case StatusComplete:
			completedCount++
			if o.AllocatedBytes == nil || *o.AllocatedBytes <= 0 {
				t.Errorf("completed root %s missing allocatedBytes", o.Path)
			}
		case StatusCancelled, StatusNotScanned:
			cancelledOrUnscanned++
			if o.AllocatedBytes != nil {
				t.Errorf("cancelled root %s allocatedBytes = %d, want nil", o.Path, *o.AllocatedBytes)
			}
		default:
			t.Errorf("unexpected status %q for %s", o.Status, o.Path)
		}
	}

	if completedCount < 1 {
		t.Errorf("expected at least 1 completed root preserved, got %d", completedCount)
	}
	if cancelledOrUnscanned < 1 {
		t.Errorf("expected unfinished roots marked cancelled/not_scanned, got %d", cancelledOrUnscanned)
	}
	if len(streamed) != len(roots) {
		t.Errorf("streamed observations = %d, want %d", len(streamed), len(roots))
	}
	if len(progress) == 0 {
		t.Errorf("expected at least one ProgressEvent")
	}
}

func TestScanDumpsFiltersAgeSizeExcludedAndDetectsApp(t *testing.T) {
	home := t.TempDir()
	oldTime := time.Now().Add(-10 * 24 * time.Hour)
	newTime := time.Now().Add(-1 * time.Hour)

	const twoMiB = 2 * 1024 * 1024
	const halfMiB = 512 * 1024

	// 1. Old, large Android Studio dump -> MUST match.
	goodDump := filepath.Join(home, "java_error_in_studio_1.hprof")
	writeBytes(t, goodDump, twoMiB)
	if err := os.Chtimes(goodDump, oldTime, oldTime); err != nil {
		t.Fatalf("chtimes goodDump: %v", err)
	}

	// 2. Old, small dump below MinSizeMB -> MUST be skipped.
	smallDump := filepath.Join(home, "java_error_in_pycharm_2.hprof")
	writeBytes(t, smallDump, halfMiB)
	if err := os.Chtimes(smallDump, oldTime, oldTime); err != nil {
		t.Fatalf("chtimes smallDump: %v", err)
	}

	// 3. Recent, large dump below MinAgeDays -> MUST be skipped.
	recentDump := filepath.Join(home, "java_error_in_idea_3.hprof")
	writeBytes(t, recentDump, twoMiB)
	if err := os.Chtimes(recentDump, newTime, newTime); err != nil {
		t.Fatalf("chtimes recentDump: %v", err)
	}

	// 4. Old, large dump inside excluded node_modules/ -> MUST be skipped.
	excludedDump := filepath.Join(home, "project", "node_modules", "pkg", "java_error_in_webstorm_4.hprof")
	writeBytes(t, excludedDump, twoMiB)
	if err := os.Chtimes(excludedDump, oldTime, oldTime); err != nil {
		t.Fatalf("chtimes excludedDump: %v", err)
	}

	// 5. Symlink to goodDump -> MUST be skipped.
	symlinkDump := filepath.Join(home, "symlink_studio.hprof")
	if err := os.Symlink(goodDump, symlinkDump); err != nil {
		t.Fatalf("symlink dump: %v", err)
	}

	cfg := config.Config{
		ScanFolders:      []string{home},
		MinAgeDays:       7,
		MinSizeMB:        1,
		ExcludedPatterns: []string{"node_modules", ".git"},
		AppDetection:     true,
	}

	var streamed []Observation
	obs, err := ScanDumps(context.Background(), cfg, home, func(o Observation) {
		streamed = append(streamed, o)
	})
	if err != nil {
		t.Fatalf("ScanDumps error: %v", err)
	}

	if len(obs) != 1 {
		t.Fatalf("len(obs) = %d, want 1; got %+v", len(obs), obs)
	}
	if len(streamed) != 1 {
		t.Fatalf("len(streamed) = %d, want 1", len(streamed))
	}

	got := obs[0]
	if got.Path != goodDump {
		t.Errorf("path = %q, want %q", got.Path, goodDump)
	}
	if got.App != "Android Studio" {
		t.Errorf("app = %q, want %q", got.App, "Android Studio")
	}
	if got.Category != classify.PossibleDump {
		t.Errorf("category = %q, want %q", got.Category, classify.PossibleDump)
	}
	if got.Status != StatusComplete {
		t.Errorf("status = %q, want %q", got.Status, StatusComplete)
	}
	if got.AllocatedBytes == nil || *got.AllocatedBytes <= 0 {
		t.Errorf("allocatedBytes = %v, want > 0", got.AllocatedBytes)
	}
	if got.LogicalBytes == nil || *got.LogicalBytes != twoMiB {
		t.Errorf("logicalBytes = %v, want %d", got.LogicalBytes, twoMiB)
	}
	if !got.Eligible || got.ActionMode != policy.ModeQuarantine {
		t.Errorf("policy = (%q, %v), want (%q, true)", got.ActionMode, got.Eligible, policy.ModeQuarantine)
	}

	// Verify nil callback is safe.
	if _, err := ScanDumps(context.Background(), cfg, home, nil); err != nil {
		t.Fatalf("ScanDumps with nil callback error: %v", err)
	}
}

func TestInspectRootIncludeFilesAndCategoryPriority(t *testing.T) {
	root := t.TempDir()

	// Create 2 unknown dirs and 1 technical cache dir (.cache), cap MaxChildren=2
	// so .cache (priority 0) must beat unknown dirs (priority 2).
	writeBytes(t, filepath.Join(root, "aaa_unknown", "small.bin"), 4096)
	writeBytes(t, filepath.Join(root, "zzz_unknown", "nested", "large.bin"), 256*1024)
	writeBytes(t, filepath.Join(root, ".cache", "cached.bin"), 8192)

	var progressEvents []ProgressEvent
	obs, err := InspectRoot(context.Background(), root, Options{
		Workers:      2,
		IncludeFiles: true,
		MinFileBytes: 128 * 1024,
		MaxChildren:  2,
		MaxFiles:     10,
		HomeDir:      root,
	}, nil, func(p ProgressEvent) {
		progressEvents = append(progressEvents, p)
	})
	if err != nil {
		t.Fatalf("InspectRoot error: %v", err)
	}
	if len(progressEvents) == 0 {
		t.Fatalf("expected progress events")
	}
	for _, p := range progressEvents {
		if p.Completed > p.Total {
			t.Errorf("progress completed (%d) > total (%d)", p.Completed, p.Total)
		}
	}

	foundCacheDir := false
	foundLargeFile := false
	for _, o := range obs {
		if o.Path == filepath.Join(root, ".cache") && o.Kind == "directory" {
			foundCacheDir = true
		}
		if o.Path == filepath.Join(root, "zzz_unknown", "nested", "large.bin") && o.Kind == "file" {
			foundLargeFile = true
		}
	}
	if !foundCacheDir {
		t.Errorf("expected technical category .cache to be prioritized within MaxChildren=2; got %+v", obs)
	}
	if !foundLargeFile {
		t.Errorf("expected recursive large.bin (>= 128 KiB) when IncludeFiles=true; got %+v", obs)
	}
}

func TestVolumeSnapshotAndJSONCamelCase(t *testing.T) {
	vol, err := VolumeSnapshot(t.TempDir())
	if err != nil {
		t.Fatalf("VolumeSnapshot error: %v", err)
	}
	if vol.TotalBytes == 0 {
		t.Errorf("expected TotalBytes > 0")
	}
	if vol.AvailableBytes > vol.TotalBytes {
		t.Errorf("AvailableBytes (%d) > TotalBytes (%d)", vol.AvailableBytes, vol.TotalBytes)
	}

	volJSON, err := json.Marshal(vol)
	if err != nil {
		t.Fatalf("marshal VolumeInfo: %v", err)
	}
	for _, key := range []string{`"path"`, `"totalBytes"`, `"usedBytes"`, `"availableBytes"`} {
		if !strings.Contains(string(volJSON), key) {
			t.Errorf("VolumeInfo JSON missing %s: %s", key, string(volJSON))
		}
	}

	alloc := int64(4096)
	logical := int64(1024)
	obs := Observation{
		ID:             "file:/tmp/test",
		Path:           "/tmp/test",
		DisplayPath:    "/tmp/test",
		Kind:           "file",
		Status:         StatusComplete,
		Category:       classify.Unknown,
		Risk:           classify.RiskHigh,
		ReviewPriority: 2,
		ActionMode:     policy.ModeQuarantine,
		Eligible:       true,
		AllocatedBytes: &alloc,
		LogicalBytes:   &logical,
		HardLinks:      1,
		ModTimeUnix:    1700000000,
		CanDrill:       false,
	}
	obsJSON, err := json.Marshal(obs)
	if err != nil {
		t.Fatalf("marshal Observation: %v", err)
	}
	for _, key := range []string{
		`"id"`, `"path"`, `"displayPath"`, `"kind"`, `"status"`,
		`"category"`, `"risk"`, `"reviewPriority"`, `"actionMode"`,
		`"eligible"`, `"hint"`, `"guidedCommand"`, `"detail"`,
		`"allocatedBytes"`, `"logicalBytes"`, `"hardLinks"`,
		`"app"`, `"modTimeUnix"`, `"canDrill"`,
	} {
		if !strings.Contains(string(obsJSON), key) {
			t.Errorf("Observation JSON missing %s: %s", key, string(obsJSON))
		}
	}

	progJSON, err := json.Marshal(ProgressEvent{Completed: 1, Total: 4, CurrentPath: "/tmp", ElapsedMs: 42})
	if err != nil {
		t.Fatalf("marshal ProgressEvent: %v", err)
	}
	for _, key := range []string{`"completed"`, `"total"`, `"currentPath"`, `"elapsedMs"`} {
		if !strings.Contains(string(progJSON), key) {
			t.Errorf("ProgressEvent JSON missing %s: %s", key, string(progJSON))
		}
	}
}

func TestDefaultMacRootsFiltersExistingNonSymlinks(t *testing.T) {
	home := t.TempDir()
	gradleCaches := filepath.Join(home, ".gradle", "caches")
	downloads := filepath.Join(home, "Downloads")
	if err := os.MkdirAll(gradleCaches, 0o755); err != nil {
		t.Fatalf("mkdir gradleCaches: %v", err)
	}
	if err := os.MkdirAll(downloads, 0o755); err != nil {
		t.Fatalf("mkdir downloads: %v", err)
	}
	// Symlink .yarn must be ignored.
	yarnLink := filepath.Join(home, ".yarn")
	if err := os.Symlink(downloads, yarnLink); err != nil {
		t.Fatalf("symlink .yarn: %v", err)
	}

	roots := DefaultMacRoots(home)
	has := func(target string) bool {
		for _, r := range roots {
			if r == target {
				return true
			}
		}
		return false
	}

	if !has(gradleCaches) {
		t.Errorf("expected %s in DefaultMacRoots, got %v", gradleCaches, roots)
	}
	if !has(downloads) {
		t.Errorf("expected %s in DefaultMacRoots, got %v", downloads, roots)
	}
	if has(yarnLink) {
		t.Errorf("did not expect symlink %s in DefaultMacRoots", yarnLink)
	}
}

func TestActionModeNormalizedForPermissionDeniedAndMissing(t *testing.T) {
	home := t.TempDir()

	// 1. Permission-denied observation on an otherwise quarantine-eligible cache dir
	// must normalize ActionMode to ModeReadOnly (not ModeQuarantine).
	cachePath := filepath.Join(home, ".cache", "locked-pkg")
	deniedObs := newEvalScope(Options{HomeDir: home}).buildObservation(cachePath, "directory", StatusPermissionDenied, nil, nil, 0, 0, "", "permission denied")
	if deniedObs.Eligible {
		t.Errorf("permission_denied eligible = true, want false")
	}
	if deniedObs.CanDrill {
		t.Errorf("permission_denied canDrill = true, want false")
	}
	if deniedObs.ActionMode != policy.ModeReadOnly {
		t.Errorf("permission_denied actionMode = %q, want %q", deniedObs.ActionMode, policy.ModeReadOnly)
	}

	// 2. Non-existent root in Overview must have CanDrill=false, Eligible=false, ActionMode=ModeReadOnly.
	missingPath := filepath.Join(home, ".cache", "does-not-exist")
	obs, err := Overview(context.Background(), []string{missingPath}, Options{
		Workers: 1,
		HomeDir: home,
	}, nil, nil)
	if err != nil {
		t.Fatalf("Overview error: %v", err)
	}
	if len(obs) != 1 {
		t.Fatalf("len(obs) = %d, want 1", len(obs))
	}
	if obs[0].Status != StatusNotScanned {
		t.Errorf("missing overview status = %q, want %q", obs[0].Status, StatusNotScanned)
	}
	if obs[0].CanDrill || obs[0].Eligible || obs[0].ActionMode != policy.ModeReadOnly {
		t.Errorf("missing overview = (canDrill=%v, eligible=%v, actionMode=%q), want (false, false, %q)",
			obs[0].CanDrill, obs[0].Eligible, obs[0].ActionMode, policy.ModeReadOnly)
	}

	// 3. Vanished child directory measured via measureDir + obsFromDirResult (InspectRoot worker path)
	// must also clear CanDrill, Eligible, and normalize ActionMode to ModeReadOnly.
	vanishedPath := filepath.Join(home, ".cache", "vanished-child")
	ctx := context.Background()
	res := measureDir(ctx, ctx, ctx, vanishedPath, nil)
	if !res.missing {
		t.Errorf("measureDir on vanished path: missing = false, want true")
	}
	vanishedObs := newEvalScope(Options{HomeDir: home}).obsFromDirResult(vanishedPath, res)
	if vanishedObs.Status != StatusNotScanned {
		t.Errorf("vanished obs status = %q, want %q", vanishedObs.Status, StatusNotScanned)
	}
	if vanishedObs.CanDrill || vanishedObs.Eligible || vanishedObs.ActionMode != policy.ModeReadOnly {
		t.Errorf("vanished obs = (canDrill=%v, eligible=%v, actionMode=%q), want (false, false, %q)",
			vanishedObs.CanDrill, vanishedObs.Eligible, vanishedObs.ActionMode, policy.ModeReadOnly)
	}
}

func TestScanDumpsSkipsArbitraryTopLevelSymlink(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real-dumps")
	oldTime := time.Now().Add(-10 * 24 * time.Hour)
	dumpPath := filepath.Join(realDir, "java_error_in_studio_99.hprof")
	writeBytes(t, dumpPath, 2*1024*1024)
	if err := os.Chtimes(dumpPath, oldTime, oldTime); err != nil {
		t.Fatalf("chtimes dumpPath: %v", err)
	}

	// Arbitrary user symlink pointing to realDir must NOT be followed by ScanDumps.
	userLink := filepath.Join(base, "symlink-scan-root")
	if err := os.Symlink(realDir, userLink); err != nil {
		t.Fatalf("symlink userLink: %v", err)
	}

	if safepath.IsMacOSRootSymlink(userLink) {
		t.Fatalf("safepath.IsMacOSRootSymlink(%q) = true, want false", userLink)
	}
	if info, err := os.Lstat("/tmp"); err == nil && info.Mode()&os.ModeSymlink != 0 {
		if !safepath.IsMacOSRootSymlink("/tmp") {
			t.Errorf("safepath.IsMacOSRootSymlink(/tmp) = false, want true on macOS")
		}
	}

	cfg := config.Config{
		ScanFolders:  []string{userLink},
		MinAgeDays:   7,
		MinSizeMB:    1,
		AppDetection: true,
	}
	obs, err := ScanDumps(context.Background(), cfg, base, nil)
	if err != nil {
		t.Fatalf("ScanDumps error: %v", err)
	}
	if len(obs) != 0 {
		t.Errorf("ScanDumps followed arbitrary top-level symlink and returned %d items: %+v", len(obs), obs)
	}
}

func TestMeasureDirPermissionDeniedNotMaskedByTimeout(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("skipping permission test when running as root")
	}

	base := t.TempDir()
	lockedDir := filepath.Join(base, "tcc-locked")
	if err := os.Mkdir(lockedDir, 0o700); err != nil {
		t.Fatalf("mkdir lockedDir: %v", err)
	}
	if err := os.Chmod(lockedDir, 0o000); err != nil {
		t.Fatalf("chmod 0000 lockedDir: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(lockedDir, 0o700)
	})

	parentCtx := context.Background()
	budgetCtx, cancelBudget := context.WithTimeout(parentCtx, 5*time.Second)
	defer cancelBudget()
	areaCtx, cancelArea := context.WithTimeout(budgetCtx, 50*time.Millisecond)
	defer cancelArea()

	res := measureDir(parentCtx, budgetCtx, areaCtx, lockedDir, nil)
	if res.status != StatusPermissionDenied {
		t.Errorf("measureDir status = %q, want %q", res.status, StatusPermissionDenied)
	}
	obs := newEvalScope(Options{HomeDir: base}).obsFromDirResult(lockedDir, res)
	if obs.ActionMode != policy.ModeReadOnly || obs.Eligible || obs.CanDrill {
		t.Errorf("lockedDir obs = (mode=%q, eligible=%v, canDrill=%v), want (%q, false, false)",
			obs.ActionMode, obs.Eligible, obs.CanDrill, policy.ModeReadOnly)
	}
}

func TestScanDumpsExcludesStateDirAndQuarantine(t *testing.T) {
	home := t.TempDir()
	oldTime := time.Now().Add(-10 * 24 * time.Hour)
	const twoMiB = 2 * 1024 * 1024

	// Active dump outside stateDir -> MUST be returned.
	activeDump := filepath.Join(home, "java_error_in_studio_active.hprof")
	writeBytes(t, activeDump, twoMiB)
	if err := os.Chtimes(activeDump, oldTime, oldTime); err != nil {
		t.Fatalf("chtimes activeDump: %v", err)
	}

	// Already-quarantined dump inside default ~/.local/state/heap-sweeper/quarantine/... -> MUST be skipped.
	defaultQuarantined := filepath.Join(home, ".local", "state", "heap-sweeper", "quarantine", "batch-1", "abc-java_error_in_idea.hprof")
	writeBytes(t, defaultQuarantined, twoMiB)
	if err := os.Chtimes(defaultQuarantined, oldTime, oldTime); err != nil {
		t.Fatalf("chtimes defaultQuarantined: %v", err)
	}

	// Already-quarantined dump inside custom excluded stateDir -> MUST be skipped.
	customStateDir := filepath.Join(home, "custom-state")
	customQuarantined := filepath.Join(customStateDir, "quarantine", "batch-2", "def-java_pid99.hprof")
	writeBytes(t, customQuarantined, twoMiB)
	if err := os.Chtimes(customQuarantined, oldTime, oldTime); err != nil {
		t.Fatalf("chtimes customQuarantined: %v", err)
	}

	cfg := config.Config{
		ScanFolders:  []string{home},
		MinAgeDays:   7,
		MinSizeMB:    1,
		AppDetection: true,
	}

	obs, err := ScanDumps(context.Background(), cfg, home, nil, customStateDir)
	if err != nil {
		t.Fatalf("ScanDumps error: %v", err)
	}
	if len(obs) != 1 {
		t.Fatalf("len(obs) = %d, want 1; got %+v", len(obs), obs)
	}
	if obs[0].Path != activeDump {
		t.Errorf("obs[0].Path = %q, want %q", obs[0].Path, activeDump)
	}
}

func TestInspectRootLargeFilesHonorsExcludedPatterns(t *testing.T) {
	root := t.TempDir()
	keptFile := filepath.Join(root, "builds", "artifact.bin")
	excludedDirFile := filepath.Join(root, "project", "node_modules", "pkg", "huge.bin")
	excludedNamedFile := filepath.Join(root, "builds", "ignored.bin")

	writeBytes(t, keptFile, 256*1024)
	writeBytes(t, excludedDirFile, 256*1024)
	writeBytes(t, excludedNamedFile, 256*1024)

	obs, err := InspectRoot(context.Background(), root, Options{
		Workers:          2,
		IncludeFiles:     true,
		MinFileBytes:     128 * 1024,
		MaxChildren:      20,
		MaxFiles:         20,
		HomeDir:          root,
		ExcludedPatterns: []string{"node_modules", "ignored.bin"},
	}, nil, nil)
	if err != nil {
		t.Fatalf("InspectRoot error: %v", err)
	}

	var sawKept, sawExcludedDir, sawExcludedNamed bool
	for _, o := range obs {
		switch o.Path {
		case keptFile:
			sawKept = true
		case excludedDirFile:
			sawExcludedDir = true
		case excludedNamedFile:
			sawExcludedNamed = true
		}
	}
	if !sawKept {
		t.Errorf("expected kept large file %s to be returned; got %+v", keptFile, obs)
	}
	if sawExcludedDir {
		t.Errorf("did not expect excluded dir file %s to be returned", excludedDirFile)
	}
	if sawExcludedNamed {
		t.Errorf("did not expect excluded named file %s to be returned", excludedNamedFile)
	}
}
