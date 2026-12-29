package scanner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/envolvosystems/heap-sweeper/internal/classify"
	"github.com/envolvosystems/heap-sweeper/internal/config"
	"github.com/envolvosystems/heap-sweeper/internal/policy"
)

const (
	defaultWorkers      = 4
	defaultTimeout      = 15 * time.Second
	defaultBudget       = 30 * time.Second
	defaultMinFileBytes = 100 * 1024 * 1024 // 100 MiB
	defaultMaxChildren  = 200
	defaultMaxFiles     = 200
)

type devInode struct {
	dev uint64
	ino uint64
}

type fileStat struct {
	dev             uint64
	ino             uint64
	allocatedBytes  int64
	logicalBytes    int64
	privateBytes    int64
	hasPrivateBytes bool
	hardLinks       int
	modTimeUnix     int64
	kind            string
	isMountPoint    bool
}

type dirMeasureResult struct {
	allocatedBytes *int64
	logicalBytes   *int64
	privateBytes   *int64
	status         Status
	detail         string
	modTimeUnix    int64
	kind           string
	missing        bool
}

// DefaultMacRoots returns the preset macOS developer storage areas
// that exist on disk as non-symlink directories (or are TCC-protected).
func DefaultMacRoots(homeDir string) []string {
	return RootsForSettings(homeDir, config.DefaultSettings(homeDir))
}

// RootsForSettings returns the deduplicated list of existing non-symlink (or TCC-protected)
// directories selected by the enabled presets and CustomRoots in s.
func RootsForSettings(homeDir string, s config.Settings) []string {
	return RootsForSettingsWithEnv(homeDir, s, classify.ResolveAIEnv(context.Background(), homeDir, nil))
}

// RootsForSettingsWithEnv returns the deduplicated list of existing non-symlink (or TCC-protected)
// directories selected by the enabled presets and CustomRoots in s using explicit AI/LLM env overrides.
func RootsForSettingsWithEnv(homeDir string, s config.Settings, aiEnv classify.AIEnvConfig) []string {
	if strings.TrimSpace(homeDir) == "" {
		if h, err := os.UserHomeDir(); err == nil {
			homeDir = h
		}
	}
	cleanHome := ""
	if strings.TrimSpace(homeDir) != "" {
		cleanHome = filepath.Clean(homeDir)
	}

	candidates := make([]string, 0, 24+len(s.CustomRoots))
	if s.Presets.Docker && cleanHome != "" {
		candidates = append(candidates, classify.ResolveContainerRoots(cleanHome)...)
	}
	if s.Presets.Simulators {
		candidates = append(candidates, classify.ResolveXcodeRoots(cleanHome)...)
	}
	if s.Presets.AIModels {
		for _, aiRoot := range classify.ResolveAIRoots(cleanHome, aiEnv) {
			candidates = append(candidates, aiRoot.Path)
		}
	}

	normalizedCustomRoots := make([]string, 0, len(s.CustomRoots))
	for _, custom := range s.CustomRoots {
		custom = strings.TrimSpace(custom)
		if custom == "" {
			continue
		}
		if cleanHome != "" {
			if custom == "~" {
				custom = cleanHome
			} else if strings.HasPrefix(custom, "~/") {
				custom = filepath.Join(cleanHome, custom[2:])
			}
			custom = strings.ReplaceAll(custom, "$HOME", cleanHome)
		}
		normalizedCustomRoots = append(normalizedCustomRoots, filepath.Clean(custom))
	}

	workspaceSearchRoots := make([]string, 0, 1+len(normalizedCustomRoots))
	if cleanHome != "" {
		workspaceSearchRoots = append(workspaceSearchRoots, filepath.Join(cleanHome, "Workspace"))
	}
	workspaceSearchRoots = append(workspaceSearchRoots, normalizedCustomRoots...)

	if s.Presets.PackageStores {
		pkgEnv := classify.ResolveProcessPackageStoreEnv(cleanHome)
		candidates = append(candidates, classify.ResolvePackageStoreRoots(cleanHome, pkgEnv)...)
		candidates = append(candidates, classify.DiscoverCargoTargets(workspaceSearchRoots, 3, 40)...)
	}
	if s.Presets.AgentWorktrees {
		candidates = append(candidates, classify.DiscoverAgentWorktrees(cleanHome, workspaceSearchRoots, 3, 40)...)
	}
	if s.Presets.BuildCaches && cleanHome != "" {
		candidates = append(candidates,
			filepath.Join(cleanHome, ".gradle/caches"),
			filepath.Join(cleanHome, ".gradle/wrapper/dists"),
			filepath.Join(cleanHome, ".npm/_cacache"),
			filepath.Join(cleanHome, ".npm/_npx"),
			filepath.Join(cleanHome, ".yarn"),
			filepath.Join(cleanHome, ".nvm"),
			filepath.Join(cleanHome, ".pub-cache"),
		)
	}
	if s.Presets.UserCaches && cleanHome != "" {
		candidates = append(candidates,
			filepath.Join(cleanHome, ".cache"),
			filepath.Join(cleanHome, ".local"),
			filepath.Join(cleanHome, "Library/Caches"),
		)
	}
	if s.Presets.PersonalFolders && cleanHome != "" {
		candidates = append(candidates,
			filepath.Join(cleanHome, "Downloads"),
			filepath.Join(cleanHome, "Workspace"),
		)
	}
	if s.Presets.Applications {
		candidates = append(candidates, "/Applications")
	}
	candidates = append(candidates, normalizedCustomRoots...)

	seen := make(map[string]struct{}, len(candidates))
	roots := make([]string, 0, len(candidates))
	for _, p := range candidates {
		if p == "" {
			continue
		}
		clean := filepath.Clean(p)
		if _, dup := seen[clean]; dup {
			continue
		}
		seen[clean] = struct{}{}
		info, err := os.Lstat(clean)
		if err != nil {
			if isPermissionErr(err) {
				roots = append(roots, clean)
			}
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if info.IsDir() {
			roots = append(roots, clean)
		}
	}

	if len(roots) == 0 && cleanHome != "" && len(s.CustomRoots) == 0 &&
		(s.Presets.Docker || s.Presets.Simulators || s.Presets.AIModels || s.Presets.PackageStores ||
			s.Presets.AgentWorktrees || s.Presets.Applications || s.Presets.BuildCaches ||
			s.Presets.UserCaches || s.Presets.PersonalFolders) {
		return []string{cleanHome}
	}
	return roots
}

// Overview measures each root concurrently using a bounded worker pool and time budget,
// streaming completed observations and progress events via the optional callbacks.
func Overview(
	ctx context.Context,
	roots []string,
	opts Options,
	onObs func(Observation),
	onProgress func(ProgressEvent),
) ([]Observation, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	opts = normalizeOptions(opts)
	if len(roots) == 0 {
		return []Observation{}, nil
	}

	start := time.Now()
	budgetCtx, cancelBudget := context.WithTimeout(ctx, opts.Budget)
	defer cancelBudget()

	type rootJob struct {
		index int
		path  string
	}

	jobs := make(chan rootJob, len(roots))
	for i, r := range roots {
		jobs <- rootJob{index: i, path: filepath.Clean(r)}
	}
	close(jobs)

	results := make([]Observation, len(roots))
	workers := opts.Workers
	if workers > len(roots) {
		workers = len(roots)
	}

	var (
		wg        sync.WaitGroup
		cbMu      sync.Mutex
		completed int
	)

	emit := func(obs Observation) {
		cbMu.Lock()
		completed++
		done := completed
		if onObs != nil {
			onObs(obs)
		}
		if onProgress != nil {
			onProgress(ProgressEvent{
				Completed:   done,
				Total:       len(roots),
				CurrentPath: obs.Path,
				ElapsedMs:   time.Since(start).Milliseconds(),
			})
		}
		cbMu.Unlock()
	}

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				var obs Observation
				switch {
				case ctx.Err() != nil:
					st, detail := statusBeforeStart(ctx, budgetCtx)
					obs = buildObservation(job.path, "directory", st, nil, nil, 0, 0, "", detail, opts.HomeDir)
				case budgetCtx.Err() != nil:
					obs = buildObservation(
						job.path,
						"directory",
						StatusNotScanned,
						nil,
						nil,
						0,
						0,
						"",
						"Search budget exhausted before measurement.",
						opts.HomeDir,
					)
				default:
					areaCtx, cancelArea := context.WithTimeout(budgetCtx, opts.Timeout)
					obs = measureRoot(ctx, budgetCtx, areaCtx, job.path, opts.HomeDir)
					cancelArea()
				}
				obs = applyAIEnvOverride(obs, opts.HomeDir, opts.AIEnv)
				obs = applyWorktreeStatus(budgetCtx, obs, opts.WorktreeStatusFn)
				results[job.index] = obs
				emit(obs)
			}
		}()
	}

	wg.Wait()

	if ctx.Err() != nil {
		return results, ctx.Err()
	}
	return results, nil
}

// InspectRoot lists immediate children of root (prioritizing technical categories up to
// MaxChildren), measures each child safely without following symlinks or crossing mounts,
// and optionally walks recursively for large files >= MinFileBytes.
func InspectRoot(
	ctx context.Context,
	root string,
	opts Options,
	onObs func(Observation),
	onProgress func(ProgressEvent),
) ([]Observation, error) {
	return inspectRootWithWalker(ctx, root, opts, defaultWalker(), onObs, onProgress)
}

func inspectRootWithWalker(
	ctx context.Context,
	root string,
	opts Options,
	walker fsWalker,
	onObs func(Observation),
	onProgress func(ProgressEvent),
) ([]Observation, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	opts = normalizeOptions(opts)
	cleanRoot := filepath.Clean(root)
	start := time.Now()

	budgetCtx, cancelBudget := context.WithTimeout(ctx, opts.Budget)
	defer cancelBudget()

	if classify.IsOrbStackMountPath(cleanRoot, opts.HomeDir) {
		obs := buildOrbStackMountObservation(cleanRoot, opts.HomeDir)
		if onObs != nil {
			onObs(obs)
		}
		return []Observation{obs}, nil
	}

	rootMeta, err := walker.statPath(cleanRoot)
	if err != nil {
		if isPermissionErr(err) {
			obs := buildObservation(
				cleanRoot,
				"directory",
				StatusPermissionDenied,
				nil,
				nil,
				0,
				0,
				"",
				"Permission denied reading path metadata; grant Full Disk Access in macOS Privacy & Security if needed.",
				opts.HomeDir,
			)
			if onObs != nil {
				onObs(obs)
			}
			return []Observation{obs}, nil
		}
		return nil, fmt.Errorf("lstat %q: %w", cleanRoot, err)
	}

	if rootMeta.kind == "symlink" {
		obs := buildObservation(
			cleanRoot,
			"symlink",
			StatusSkippedSymlink,
			nil,
			nil,
			rootMeta.hardLinks,
			rootMeta.modTimeUnix,
			"",
			"Symlink skipped; targets are not followed.",
			opts.HomeDir,
		)
		if onObs != nil {
			onObs(obs)
		}
		return []Observation{obs}, nil
	}
	if rootMeta.kind != "directory" {
		var allocPtr, logPtr, privPtr *int64
		if rootMeta.kind == "file" {
			allocPtr = ptrInt64(rootMeta.allocatedBytes)
			logPtr = ptrInt64(rootMeta.logicalBytes)
			privPtr = privatePtr(rootMeta)
		}
		obs := buildObservation(
			cleanRoot,
			rootMeta.kind,
			StatusComplete,
			allocPtr,
			logPtr,
			rootMeta.hardLinks,
			rootMeta.modTimeUnix,
			"",
			"Metadata snapshot; allocated bytes use 512-byte stat blocks.",
			opts.HomeDir,
		)
		obs.PrivateBytes = privPtr
		if onObs != nil {
			onObs(obs)
		}
		return []Observation{obs}, nil
	}

	entries, _, err := walker.readDir(budgetCtx, cleanRoot, nil)
	if err != nil {
		if isPermissionErr(err) {
			obs := buildObservation(
				cleanRoot,
				"directory",
				StatusPermissionDenied,
				nil,
				nil,
				0,
				rootMeta.modTimeUnix,
				"",
				"Permission denied reading directory; grant Full Disk Access in macOS Privacy & Security if needed.",
				opts.HomeDir,
			)
			if onObs != nil {
				onObs(obs)
			}
			return []Observation{obs}, nil
		}
		return nil, fmt.Errorf("readdir %q: %w", cleanRoot, err)
	}

	type childItem struct {
		path     string
		name     string
		priority int
		entry    dirEntry
	}
	children := make([]childItem, 0, len(entries))
	for _, entry := range entries {
		childPath := filepath.Join(cleanRoot, entry.name)
		var cls classify.Result
		if opts.AIEnv != nil {
			cls = classify.PathWithEnv(childPath, opts.HomeDir, *opts.AIEnv)
		} else {
			cls = classify.Path(childPath, opts.HomeDir)
		}
		children = append(children, childItem{
			path:     childPath,
			name:     entry.name,
			priority: cls.ReviewPriority,
			entry:    entry,
		})
	}
	sort.SliceStable(children, func(i, j int) bool {
		if children[i].priority != children[j].priority {
			return children[i].priority < children[j].priority
		}
		return children[i].name < children[j].name
	})
	if len(children) > opts.MaxChildren {
		children = children[:opts.MaxChildren]
	}

	var (
		cbMu      sync.Mutex
		results   []Observation
		completed int
		total     = len(children)
	)
	emit := func(obs Observation) {
		obs = applyAIEnvOverride(obs, opts.HomeDir, opts.AIEnv)
		obs = applyWorktreeStatus(budgetCtx, obs, opts.WorktreeStatusFn)
		cbMu.Lock()
		results = append(results, obs)
		completed++
		if completed > total {
			total = completed
		}
		done := completed
		curTotal := total
		if onObs != nil {
			onObs(obs)
		}
		if onProgress != nil {
			onProgress(ProgressEvent{
				Completed:   done,
				Total:       curTotal,
				CurrentPath: obs.Path,
				ElapsedMs:   time.Since(start).Milliseconds(),
			})
		}
		cbMu.Unlock()
	}

	seenFiles := make(map[devInode]string)
	emittedFiles := make(map[string]struct{})
	var dirTasks []string

	for _, child := range children {
		if ctx.Err() != nil {
			st, detail := statusBeforeStart(ctx, budgetCtx)
			emit(buildObservation(child.path, "directory", st, nil, nil, 0, 0, "", detail, opts.HomeDir))
			continue
		}
		if budgetCtx.Err() != nil {
			emit(buildObservation(child.path, "directory", StatusNotScanned, nil, nil, 0, 0, "", "Search budget exhausted before measurement.", opts.HomeDir))
			continue
		}

		if child.entry.entryErr != nil {
			if errors.Is(child.entry.entryErr, os.ErrNotExist) || errors.Is(child.entry.entryErr, syscall.ENOENT) {
				cbMu.Lock()
				if total > completed {
					total--
				}
				cbMu.Unlock()
				continue
			}
			if isPermissionErr(child.entry.entryErr) {
				emit(buildObservation(
					child.path,
					"directory",
					StatusPermissionDenied,
					nil,
					nil,
					0,
					0,
					"",
					"Permission denied reading entry metadata.",
					opts.HomeDir,
				))
			}
			continue
		}

		meta := child.entry.stat
		switch {
		case classify.IsOrbStackMountPath(child.path, opts.HomeDir):
			emit(buildOrbStackMountObservation(child.path, opts.HomeDir))
		case meta.kind == "symlink":
			emit(buildObservation(
				child.path,
				"symlink",
				StatusSkippedSymlink,
				nil,
				nil,
				meta.hardLinks,
				meta.modTimeUnix,
				"",
				"Symlink skipped; targets are not followed.",
				opts.HomeDir,
			))
		case meta.isMountPoint || meta.dev != rootMeta.dev:
			emit(buildObservation(
				child.path,
				"mount",
				StatusSkippedMount,
				nil,
				nil,
				meta.hardLinks,
				meta.modTimeUnix,
				"",
				"Different filesystem/mount point skipped.",
				opts.HomeDir,
			))
		case meta.kind == "directory":
			dirTasks = append(dirTasks, child.path)
		case meta.kind == "file":
			emittedFiles[child.path] = struct{}{}
			key := devInode{dev: meta.dev, ino: meta.ino}
			if _, exists := seenFiles[key]; exists {
				emit(buildObservation(
					child.path,
					"file",
					StatusDuplicateHardlink,
					nil,
					ptrInt64(meta.logicalBytes),
					meta.hardLinks,
					meta.modTimeUnix,
					"",
					"Same device/inode as an already listed file; not additional usage.",
					opts.HomeDir,
				))
			} else {
				seenFiles[key] = child.path
				obs := buildObservation(
					child.path,
					"file",
					StatusComplete,
					ptrInt64(meta.allocatedBytes),
					ptrInt64(meta.logicalBytes),
					meta.hardLinks,
					meta.modTimeUnix,
					"",
					"Metadata snapshot; allocated bytes use 512-byte stat blocks.",
					opts.HomeDir,
				)
				obs.PrivateBytes = privatePtr(meta)
				emit(obs)
			}
		default:
			emit(buildObservation(
				child.path,
				"special",
				StatusComplete,
				nil,
				nil,
				meta.hardLinks,
				meta.modTimeUnix,
				"",
				"Special filesystem entry skipped for byte accounting.",
				opts.HomeDir,
			))
		}
	}

	// Measure immediate subdirectories concurrently.
	if len(dirTasks) > 0 {
		dirChan := make(chan string, len(dirTasks))
		for _, p := range dirTasks {
			dirChan <- p
		}
		close(dirChan)

		workers := opts.Workers
		if workers > len(dirTasks) {
			workers = len(dirTasks)
		}

		rootDev := rootMeta.dev
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for dirPath := range dirChan {
					var obs Observation
					switch {
					case ctx.Err() != nil:
						st, detail := statusBeforeStart(ctx, budgetCtx)
						obs = buildObservation(dirPath, "directory", st, nil, nil, 0, 0, "", detail, opts.HomeDir)
					case budgetCtx.Err() != nil:
						obs = buildObservation(
							dirPath,
							"directory",
							StatusNotScanned,
							nil,
							nil,
							0,
							0,
							"",
							"Search budget exhausted before measurement.",
							opts.HomeDir,
						)
					default:
						areaCtx, cancelArea := context.WithTimeout(budgetCtx, opts.Timeout)
						res := measureDirWithWalker(ctx, budgetCtx, areaCtx, dirPath, &rootDev, walker)
						cancelArea()
						obs = obsFromDirResult(dirPath, res, opts.HomeDir)
					}
					emit(obs)
				}
			}()
		}
		wg.Wait()
	}

	// Optional recursive large-file search (same filesystem, no symlinks).
	if opts.IncludeFiles && ctx.Err() == nil && budgetCtx.Err() == nil {
		findLargeFilesWithWalker(ctx, budgetCtx, cleanRoot, rootMeta.dev, opts, walker, seenFiles, emittedFiles, emit)
	}

	if ctx.Err() != nil {
		return results, ctx.Err()
	}
	return results, nil
}

// ScanDumps walks cfg.ScanFolders skipping OS exclusions, cfg.ExcludedPatterns,
// and any excludedPaths (plus the default heap-sweeper state directory under homeDir),
// returning *.hprof files meeting cfg.MinSizeMB and cfg.MinAgeDays with app detection.
func ScanDumps(
	ctx context.Context,
	cfg config.Config,
	homeDir string,
	onObs func(Observation),
	excludedPaths ...string,
) ([]Observation, error) {
	return scanDumpsWithWalker(ctx, cfg, homeDir, defaultWalker(), onObs, excludedPaths...)
}

func scanDumpsWithWalker(
	ctx context.Context,
	cfg config.Config,
	homeDir string,
	walker fsWalker,
	onObs func(Observation),
	excludedPaths ...string,
) ([]Observation, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(homeDir) == "" {
		if h, err := os.UserHomeDir(); err == nil {
			homeDir = h
		}
	}

	excludedPrefixes := normalizeExcludedPrefixes(homeDir, excludedPaths)

	minSizeBytes := int64(0)
	if cfg.MinSizeMB > 0 {
		minSizeBytes = int64(cfg.MinSizeMB) * 1024 * 1024
	}
	minAge := time.Duration(0)
	if cfg.MinAgeDays > 0 {
		minAge = time.Duration(cfg.MinAgeDays) * 24 * time.Hour
	}

	now := time.Now()
	seenPaths := make(map[string]struct{})
	seenInodes := make(map[devInode]string)
	var results []Observation
	bulkBuf := make([]byte, bulkReadBufSize)

	for _, rawRoot := range cfg.ScanFolders {
		if ctx.Err() != nil {
			return results, ctx.Err()
		}
		rawRoot = strings.TrimSpace(rawRoot)
		if rawRoot == "" {
			continue
		}
		cleanRoot := filepath.Clean(rawRoot)

		// Resolve only macOS OS root symlinks (/tmp, /var, /etc -> private/*);
		// skip arbitrary user-configured symlinks without following them.
		resolvedRoot := cleanRoot
		if meta, err := walker.statPath(cleanRoot); err == nil && meta.kind == "symlink" {
			if isMacOSRootSymlink(cleanRoot) {
				resolvedRoot = "/private" + cleanRoot
			} else {
				continue
			}
		}

		rootMeta, err := walker.statPath(resolvedRoot)
		if err != nil || rootMeta.kind != "directory" {
			continue
		}
		rootDev := rootMeta.dev

		stack := []string{resolvedRoot}
		for len(stack) > 0 {
			if ctx.Err() != nil {
				return results, ctx.Err()
			}
			curDir := stack[len(stack)-1]
			stack = stack[:len(stack)-1]

			if isOSExcludedPath(curDir) || isExcludedPrefix(curDir, excludedPrefixes) {
				continue
			}

			entries, _, err := walker.readDir(ctx, curDir, bulkBuf)
			if err != nil {
				continue
			}
			sort.Slice(entries, func(i, j int) bool {
				return entries[i].name < entries[j].name
			})

			// Push subdirectories in reverse order so stack pops in sorted order.
			var subDirs []string
			for _, entry := range entries {
				if ctx.Err() != nil {
					return results, ctx.Err()
				}
				if entry.entryErr != nil {
					continue
				}
				name := entry.name
				entryPath := filepath.Join(curDir, name)

				if isOSExcludedPath(entryPath) ||
					classify.IsOrbStackMountPath(entryPath, homeDir) ||
					isExcludedPrefix(entryPath, excludedPrefixes) ||
					matchesExcluded(entryPath, name, cfg.ExcludedPatterns) {
					continue
				}

				meta := entry.stat
				if meta.kind == "symlink" || meta.isMountPoint || meta.dev != rootDev {
					continue
				}

				if meta.kind == "directory" {
					subDirs = append(subDirs, entryPath)
					continue
				}

				if meta.kind != "file" || !strings.HasSuffix(name, ".hprof") {
					continue
				}
				if _, already := seenPaths[entryPath]; already {
					continue
				}
				if meta.logicalBytes < minSizeBytes {
					continue
				}
				if minAge > 0 && now.Sub(time.Unix(meta.modTimeUnix, 0)) < minAge {
					continue
				}

				seenPaths[entryPath] = struct{}{}
				app := classify.DetectHprofApp(entryPath, cfg.AppDetection)
				key := devInode{dev: meta.dev, ino: meta.ino}

				var obs Observation
				if _, dup := seenInodes[key]; dup {
					obs = buildObservation(
						entryPath,
						"file",
						StatusDuplicateHardlink,
						nil,
						ptrInt64(meta.logicalBytes),
						meta.hardLinks,
						meta.modTimeUnix,
						app,
						"Same device/inode as an already listed .hprof file; not additional usage.",
						homeDir,
					)
				} else {
					seenInodes[key] = entryPath
					obs = buildObservation(
						entryPath,
						"file",
						StatusComplete,
						ptrInt64(meta.allocatedBytes),
						ptrInt64(meta.logicalBytes),
						meta.hardLinks,
						meta.modTimeUnix,
						app,
						"Heap dump metadata snapshot; allocated bytes use 512-byte stat blocks.",
						homeDir,
					)
					obs.PrivateBytes = privatePtr(meta)
				}
				results = append(results, obs)
				if onObs != nil {
					onObs(obs)
				}
			}

			for i := len(subDirs) - 1; i >= 0; i-- {
				stack = append(stack, subDirs[i])
			}
		}
	}

	if ctx.Err() != nil {
		return results, ctx.Err()
	}
	return results, nil
}

func measureRoot(parentCtx, budgetCtx, areaCtx context.Context, rootPath, homeDir string) Observation {
	return measureRootWithWalker(parentCtx, budgetCtx, areaCtx, rootPath, homeDir, defaultWalker())
}

func measureRootWithWalker(parentCtx, budgetCtx, areaCtx context.Context, rootPath, homeDir string, walker fsWalker) Observation {
	if classify.IsOrbStackMountPath(rootPath, homeDir) {
		return buildOrbStackMountObservation(rootPath, homeDir)
	}
	if areaCtx.Err() != nil {
		st, detail := statusDuringMeasure(parentCtx, budgetCtx, areaCtx)
		return buildObservation(rootPath, "directory", st, nil, nil, 0, 0, "", detail, homeDir)
	}

	meta, err := walker.statPath(rootPath)
	if err != nil {
		if isPermissionErr(err) {
			return buildObservation(
				rootPath,
				"directory",
				StatusPermissionDenied,
				nil,
				nil,
				0,
				0,
				"",
				"Permission denied reading path metadata; grant Full Disk Access in macOS Privacy & Security if needed.",
				homeDir,
			)
		}
		if errors.Is(err, os.ErrNotExist) {
			obs := buildObservation(
				rootPath,
				"directory",
				StatusNotScanned,
				nil,
				nil,
				0,
				0,
				"",
				"Path does not exist.",
				homeDir,
			)
			markMissingObservation(&obs)
			return obs
		}
		return buildObservation(
			rootPath,
			"directory",
			StatusPartial,
			nil,
			nil,
			0,
			0,
			"",
			fmt.Sprintf("Cannot read path metadata: %v", err),
			homeDir,
		)
	}

	switch meta.kind {
	case "symlink":
		return buildObservation(
			rootPath,
			"symlink",
			StatusSkippedSymlink,
			nil,
			nil,
			meta.hardLinks,
			meta.modTimeUnix,
			"",
			"Symlink skipped; targets are not followed.",
			homeDir,
		)
	case "file":
		obs := buildObservation(
			rootPath,
			"file",
			StatusComplete,
			ptrInt64(meta.allocatedBytes),
			ptrInt64(meta.logicalBytes),
			meta.hardLinks,
			meta.modTimeUnix,
			"",
			"Metadata snapshot; allocated bytes use 512-byte stat blocks.",
			homeDir,
		)
		obs.PrivateBytes = privatePtr(meta)
		return obs
	case "directory":
		res := measureDirWithWalker(parentCtx, budgetCtx, areaCtx, rootPath, nil, walker)
		return obsFromDirResult(rootPath, res, homeDir)
	default:
		return buildObservation(
			rootPath,
			"special",
			StatusComplete,
			nil,
			nil,
			meta.hardLinks,
			meta.modTimeUnix,
			"",
			"Special filesystem entry skipped for byte accounting.",
			homeDir,
		)
	}
}

func measureDir(
	parentCtx, budgetCtx, areaCtx context.Context,
	rootPath string,
	expectedDev *uint64,
) dirMeasureResult {
	return measureDirWithWalker(parentCtx, budgetCtx, areaCtx, rootPath, expectedDev, defaultWalker())
}

func measureDirWithWalker(
	parentCtx, budgetCtx, areaCtx context.Context,
	rootPath string,
	expectedDev *uint64,
	walker fsWalker,
) dirMeasureResult {
	if areaCtx.Err() != nil {
		st, detail := statusDuringMeasure(parentCtx, budgetCtx, areaCtx)
		return dirMeasureResult{kind: "directory", status: st, detail: detail}
	}

	rootMeta, err := walker.statPath(rootPath)
	if err != nil {
		if isPermissionErr(err) {
			return dirMeasureResult{
				kind:   "directory",
				status: StatusPermissionDenied,
				detail: "Permission denied reading directory metadata; grant Full Disk Access in macOS Privacy & Security if needed.",
			}
		}
		if errors.Is(err, os.ErrNotExist) {
			return dirMeasureResult{
				kind:    "directory",
				status:  StatusNotScanned,
				detail:  "Directory does not exist.",
				missing: true,
			}
		}
		return dirMeasureResult{
			kind:   "directory",
			status: StatusPartial,
			detail: fmt.Sprintf("Cannot read directory metadata: %v", err),
		}
	}

	if rootMeta.kind == "symlink" {
		return dirMeasureResult{
			kind:        "symlink",
			status:      StatusSkippedSymlink,
			detail:      "Symlink skipped; targets are not followed.",
			modTimeUnix: rootMeta.modTimeUnix,
		}
	}
	if expectedDev != nil && rootMeta.dev != *expectedDev {
		return dirMeasureResult{
			kind:        "mount",
			status:      StatusSkippedMount,
			detail:      "Different filesystem/mount point skipped.",
			modTimeUnix: rootMeta.modTimeUnix,
		}
	}

	bulkBuf := make([]byte, bulkReadBufSize)
	rootDev := rootMeta.dev
	seen := make(map[devInode]struct{}, 64)
	seen[devInode{dev: rootMeta.dev, ino: rootMeta.ino}] = struct{}{}
	totalBytes := rootMeta.allocatedBytes
	totalLogical := int64(0)
	totalPrivate := int64(0)
	anyPrivate := rootMeta.hasPrivateBytes
	if rootMeta.hasPrivateBytes {
		totalPrivate = rootMeta.privateBytes
	}
	sawRegularFile := false
	usedBulk := false
	unreadable := 0

	stack := []string{rootPath}
	isRoot := true

	for len(stack) > 0 {
		if areaCtx.Err() != nil {
			st, detail := statusDuringMeasure(parentCtx, budgetCtx, areaCtx)
			return dirMeasureResult{kind: "directory", status: st, detail: detail, modTimeUnix: rootMeta.modTimeUnix}
		}

		curPath := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		var cancelled bool
		dirUsedBulk, readErr := walker.walkDir(areaCtx, curPath, bulkBuf, walkModeSizeOnly, func(name string, meta fileStat, entryErr error) bool {
			if areaCtx.Err() != nil {
				cancelled = true
				return false
			}
			if entryErr != nil {
				if !errors.Is(entryErr, os.ErrNotExist) && !errors.Is(entryErr, syscall.ENOENT) {
					unreadable++
				}
				return true
			}
			if meta.kind == "symlink" || meta.isMountPoint || meta.dev != rootDev {
				return true
			}

			key := devInode{dev: meta.dev, ino: meta.ino}
			if _, dup := seen[key]; !dup {
				seen[key] = struct{}{}
				totalBytes += meta.allocatedBytes
				if meta.kind == "file" {
					totalLogical += meta.logicalBytes
				}
				if meta.hasPrivateBytes {
					totalPrivate += meta.privateBytes
					anyPrivate = true
				}
			}

			if meta.kind == "file" {
				sawRegularFile = true
			} else if meta.kind == "directory" && name != "" {
				stack = append(stack, filepath.Join(curPath, name))
			}
			return true
		})
		if dirUsedBulk {
			usedBulk = true
		}
		if cancelled || areaCtx.Err() != nil {
			st, detail := statusDuringMeasure(parentCtx, budgetCtx, areaCtx)
			return dirMeasureResult{kind: "directory", status: st, detail: detail, modTimeUnix: rootMeta.modTimeUnix}
		}
		if readErr != nil {
			if isRoot {
				if isPermissionErr(readErr) {
					return dirMeasureResult{
						kind:        "directory",
						status:      StatusPermissionDenied,
						detail:      "Permission denied reading directory; grant Full Disk Access in macOS Privacy & Security if needed.",
						modTimeUnix: rootMeta.modTimeUnix,
					}
				}
				if errors.Is(readErr, os.ErrNotExist) {
					return dirMeasureResult{
						kind:        "directory",
						status:      StatusNotScanned,
						detail:      "Directory does not exist.",
						modTimeUnix: rootMeta.modTimeUnix,
						missing:     true,
					}
				}
				return dirMeasureResult{
					kind:        "directory",
					status:      StatusPartial,
					detail:      fmt.Sprintf("Cannot read directory: %v", readErr),
					modTimeUnix: rootMeta.modTimeUnix,
				}
			}
			if !errors.Is(readErr, os.ErrNotExist) {
				unreadable++
			}
		}
		isRoot = false
	}

	if areaCtx.Err() != nil {
		st, detail := statusDuringMeasure(parentCtx, budgetCtx, areaCtx)
		return dirMeasureResult{kind: "directory", status: st, detail: detail, modTimeUnix: rootMeta.modTimeUnix}
	}

	var privPtr *int64
	if anyPrivate {
		privPtr = ptrInt64(totalPrivate)
	} else if !sawRegularFile && usedBulk && totalBytes == 0 {
		privPtr = ptrInt64(0)
	}

	if unreadable > 0 {
		return dirMeasureResult{
			kind:           "directory",
			allocatedBytes: ptrInt64(totalBytes),
			logicalBytes:   ptrInt64(totalLogical),
			privateBytes:   privPtr,
			status:         StatusPartial,
			detail:         fmt.Sprintf("Skipped %d unreadable entries (permission denied); allocated bytes cover only readable entries.", unreadable),
			modTimeUnix:    rootMeta.modTimeUnix,
		}
	}

	return dirMeasureResult{
		kind:           "directory",
		allocatedBytes: ptrInt64(totalBytes),
		logicalBytes:   ptrInt64(totalLogical),
		privateBytes:   privPtr,
		status:         StatusComplete,
		detail:         "Allocated blocks (512-byte stat blocks); APFS clones, hard links across rows, and snapshots can share storage. Do not sum rows.",
		modTimeUnix:    rootMeta.modTimeUnix,
	}
}

func findLargeFilesWithWalker(
	parentCtx, budgetCtx context.Context,
	root string,
	rootDev uint64,
	opts Options,
	walker fsWalker,
	seenFiles map[devInode]string,
	emittedFiles map[string]struct{},
	emit func(Observation),
) {
	found := 0
	stack := []string{root}
	bulkBuf := make([]byte, bulkReadBufSize)

	for len(stack) > 0 && found < opts.MaxFiles {
		if parentCtx.Err() != nil || budgetCtx.Err() != nil {
			return
		}

		curDir := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		entries, _, err := walker.readDir(budgetCtx, curDir, bulkBuf)
		if err != nil {
			continue
		}
		sort.Slice(entries, func(i, j int) bool {
			return entries[i].name < entries[j].name
		})

		var subDirs []string
		for _, entry := range entries {
			if found >= opts.MaxFiles || parentCtx.Err() != nil || budgetCtx.Err() != nil {
				return
			}
			if entry.entryErr != nil {
				continue
			}

			entryPath := filepath.Join(curDir, entry.name)
			if classify.IsOrbStackMountPath(entryPath, opts.HomeDir) {
				continue
			}
			if len(opts.ExcludedPatterns) > 0 && matchesExcluded(entryPath, entry.name, opts.ExcludedPatterns) {
				continue
			}
			meta := entry.stat
			if meta.kind == "symlink" || meta.isMountPoint || meta.dev != rootDev {
				continue
			}

			if meta.kind == "directory" {
				subDirs = append(subDirs, entryPath)
				continue
			}
			if meta.kind != "file" {
				continue
			}
			if meta.logicalBytes < opts.MinFileBytes {
				continue
			}
			if _, already := emittedFiles[entryPath]; already {
				continue
			}

			emittedFiles[entryPath] = struct{}{}
			found++
			key := devInode{dev: meta.dev, ino: meta.ino}
			if _, dup := seenFiles[key]; dup {
				emit(buildObservation(
					entryPath,
					"file",
					StatusDuplicateHardlink,
					nil,
					ptrInt64(meta.logicalBytes),
					meta.hardLinks,
					meta.modTimeUnix,
					"",
					"Same device/inode as an already listed file; not additional usage.",
					opts.HomeDir,
				))
			} else {
				seenFiles[key] = entryPath
				obs := buildObservation(
					entryPath,
					"file",
					StatusComplete,
					ptrInt64(meta.allocatedBytes),
					ptrInt64(meta.logicalBytes),
					meta.hardLinks,
					meta.modTimeUnix,
					"",
					"Large file metadata snapshot; allocated bytes use 512-byte stat blocks.",
					opts.HomeDir,
				)
				obs.PrivateBytes = privatePtr(meta)
				emit(obs)
			}
		}

		for i := len(subDirs) - 1; i >= 0; i-- {
			stack = append(stack, subDirs[i])
		}
	}
}

func buildObservation(
	path string,
	kind string,
	status Status,
	allocatedBytes *int64,
	logicalBytes *int64,
	hardLinks int,
	modTimeUnix int64,
	app string,
	detail string,
	homeDir string,
) Observation {
	cleanPath := filepath.Clean(path)
	cls := classify.Path(cleanPath, homeDir)
	dec := policy.Evaluate(cleanPath, kind, homeDir)

	canDrill := kind == "directory" &&
		status != StatusPermissionDenied &&
		status != StatusSkippedSymlink &&
		status != StatusSkippedMount

	eligible := dec.Eligible &&
		status != StatusPermissionDenied &&
		status != StatusSkippedSymlink &&
		status != StatusSkippedMount

	actionMode := dec.Mode
	if !eligible && actionMode == policy.ModeQuarantine {
		actionMode = policy.ModeReadOnly
	}

	return Observation{
		ID:             kind + ":" + cleanPath,
		Path:           cleanPath,
		DisplayPath:    formatDisplayPath(cleanPath, homeDir),
		Kind:           kind,
		Status:         status,
		Category:       cls.Category,
		Risk:           cls.Risk,
		ReviewPriority: cls.ReviewPriority,
		ActionMode:     actionMode,
		Eligible:       eligible,
		Hint:           cls.Hint,
		HintKey:        cls.HintKey,
		GuidedCommand:  dec.GuidedCommand,
		GuidedCommands: dec.GuidedCommands,
		Detail:         detail,
		AllocatedBytes: allocatedBytes,
		LogicalBytes:   logicalBytes,
		HardLinks:      hardLinks,
		App:            app,
		ModTimeUnix:    modTimeUnix,
		CanDrill:       canDrill,
	}
}

func applyWorktreeStatus(
	ctx context.Context,
	obs Observation,
	statusFn classify.WorktreeStatusFunc,
) Observation {
	if obs.Kind != "directory" ||
		obs.Status == StatusPermissionDenied ||
		obs.Status == StatusSkippedSymlink ||
		obs.Status == StatusSkippedMount {
		return obs
	}
	if !classify.IsGitWorktreeDir(obs.Path) {
		return obs
	}
	if statusFn == nil {
		statusFn = classify.DefaultCheckWorktreeStatus
	}
	state := statusFn(ctx, obs.Path)
	match := classify.WorktreeGuidedMatch(obs.Path, state)
	dec := policy.EvaluateWorktree(obs.Path, state)

	obs.Category = match.Category
	obs.Risk = match.Risk
	obs.ActionMode = dec.Mode
	obs.Eligible = false
	obs.Hint = match.Hint
	obs.HintKey = match.HintKey
	obs.GuidedCommand = dec.GuidedCommand
	obs.GuidedCommands = dec.GuidedCommands
	switch state {
	case classify.WorktreeDirty:
		obs.Detail = "Dirty git worktree: uncommitted changes detected by git status --porcelain; removal is blocked."
	case classify.WorktreeClean:
		obs.Detail = "Clean git worktree verified via git status --porcelain; remove only via copy-only git worktree remove."
	default:
		obs.Detail = "Git worktree cleanliness could not be verified; fail-closed read-only mode active."
	}
	return obs
}

func applyAIEnvOverride(obs Observation, homeDir string, aiEnv *classify.AIEnvConfig) Observation {
	if aiEnv == nil || !aiEnv.HasOverrides() {
		return obs
	}
	cls := classify.PathWithEnv(obs.Path, homeDir, *aiEnv)
	dec := policy.EvaluateWithEnv(obs.Path, obs.Kind, homeDir, *aiEnv)

	eligible := obs.Eligible && dec.Eligible &&
		obs.Status != StatusPermissionDenied &&
		obs.Status != StatusSkippedSymlink &&
		obs.Status != StatusSkippedMount

	actionMode := dec.Mode
	if !eligible && actionMode == policy.ModeQuarantine {
		actionMode = policy.ModeReadOnly
	}

	obs.Category = cls.Category
	obs.Risk = cls.Risk
	obs.ReviewPriority = cls.ReviewPriority
	obs.ActionMode = actionMode
	obs.Eligible = eligible
	obs.Hint = cls.Hint
	obs.HintKey = cls.HintKey
	obs.GuidedCommand = dec.GuidedCommand
	obs.GuidedCommands = dec.GuidedCommands
	return obs
}

func buildOrbStackMountObservation(path, homeDir string) Observation {
	zero := int64(0)
	obs := buildObservation(
		path,
		"mount",
		StatusSkippedMount,
		ptrInt64(zero),
		ptrInt64(zero),
		0,
		0,
		"",
		"OrbStack live virtual filesystem mount (0 B local disk usage; not traversed). Actual disk consumption lives in OrbStack data.img.",
		homeDir,
	)
	obs.PrivateBytes = ptrInt64(zero)
	return obs
}

func obsFromDirResult(dirPath string, res dirMeasureResult, homeDir string) Observation {
	kind := res.kind
	if kind == "" {
		kind = "directory"
	}
	obs := buildObservation(dirPath, kind, res.status, res.allocatedBytes, res.logicalBytes, 0, res.modTimeUnix, "", res.detail, homeDir)
	obs.PrivateBytes = res.privateBytes
	if res.missing {
		markMissingObservation(&obs)
	}
	return obs
}

func privatePtr(meta fileStat) *int64 {
	if !meta.hasPrivateBytes {
		return nil
	}
	return ptrInt64(meta.privateBytes)
}

func markMissingObservation(obs *Observation) {
	obs.CanDrill = false
	obs.Eligible = false
	if obs.ActionMode == policy.ModeQuarantine {
		obs.ActionMode = policy.ModeReadOnly
	}
}

func isMacOSRootSymlink(path string) bool {
	if path != "/var" && path != "/tmp" && path != "/etc" {
		return false
	}
	target, err := os.Readlink(path)
	if err != nil {
		return false
	}
	expected := "private" + path
	return target == expected || target == "/"+expected
}

func extractFileStat(info os.FileInfo) fileStat {
	mode := info.Mode()
	kind := "special"
	switch {
	case mode&os.ModeSymlink != 0:
		kind = "symlink"
	case mode.IsDir():
		kind = "directory"
	case mode.IsRegular():
		kind = "file"
	}

	fs := fileStat{
		logicalBytes: info.Size(),
		modTimeUnix:  info.ModTime().Unix(),
		kind:         kind,
	}

	if st, ok := info.Sys().(*syscall.Stat_t); ok && st != nil {
		fs.dev = uint64(uint32(st.Dev))
		fs.ino = st.Ino
		if st.Blocks > 0 {
			fs.allocatedBytes = st.Blocks * 512
		}
		fs.hardLinks = int(st.Nlink)
	}
	return fs
}

func normalizeOptions(opts Options) Options {
	if opts.Workers <= 0 {
		opts.Workers = defaultWorkers
	}
	if opts.Timeout <= 0 {
		opts.Timeout = defaultTimeout
	}
	if opts.Budget <= 0 {
		opts.Budget = defaultBudget
	}
	if opts.MinFileBytes <= 0 {
		opts.MinFileBytes = defaultMinFileBytes
	}
	if opts.MaxChildren <= 0 {
		opts.MaxChildren = defaultMaxChildren
	}
	if opts.MaxFiles <= 0 {
		opts.MaxFiles = defaultMaxFiles
	}
	if strings.TrimSpace(opts.HomeDir) == "" {
		if h, err := os.UserHomeDir(); err == nil {
			opts.HomeDir = h
		}
	}
	return opts
}

func statusBeforeStart(parentCtx, budgetCtx context.Context) (Status, string) {
	if errors.Is(parentCtx.Err(), context.Canceled) {
		return StatusCancelled, "Cancelled before measurement."
	}
	if errors.Is(parentCtx.Err(), context.DeadlineExceeded) {
		return StatusTimeout, "Scan deadline exceeded before measurement."
	}
	if budgetCtx.Err() != nil {
		return StatusNotScanned, "Search budget exhausted before measurement."
	}
	return StatusCancelled, "Cancelled before measurement."
}

func statusDuringMeasure(parentCtx, budgetCtx, areaCtx context.Context) (Status, string) {
	if errors.Is(parentCtx.Err(), context.Canceled) {
		return StatusCancelled, "Cancelled during measurement."
	}
	if errors.Is(parentCtx.Err(), context.DeadlineExceeded) {
		return StatusTimeout, "Scan deadline exceeded during measurement."
	}
	if errors.Is(areaCtx.Err(), context.DeadlineExceeded) || errors.Is(budgetCtx.Err(), context.DeadlineExceeded) {
		return StatusTimeout, "Measurement exceeded its time limit; size is unknown or partial."
	}
	return StatusCancelled, "Cancelled during measurement."
}

func isPermissionErr(err error) bool {
	return errors.Is(err, os.ErrPermission) ||
		errors.Is(err, syscall.EACCES) ||
		errors.Is(err, syscall.EPERM)
}

func formatDisplayPath(cleanPath, homeDir string) string {
	if strings.TrimSpace(homeDir) == "" {
		return cleanPath
	}
	cleanHome := filepath.Clean(homeDir)
	if cleanPath == cleanHome {
		return "~"
	}
	if strings.HasPrefix(cleanPath, cleanHome+"/") {
		return "~/" + strings.TrimPrefix(cleanPath, cleanHome+"/")
	}
	return cleanPath
}

func isOSExcludedPath(cleanPath string) bool {
	switch cleanPath {
	case "/System", "/private/var/db", "/proc", "/sys", "/dev":
		return true
	default:
		return false
	}
}

func normalizeExcludedPrefixes(homeDir string, excludedPaths []string) []string {
	seen := make(map[string]struct{}, len(excludedPaths)*2+2)
	out := make([]string, 0, len(excludedPaths)*2+2)
	add := func(raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		clean := filepath.Clean(raw)
		if _, ok := seen[clean]; !ok {
			seen[clean] = struct{}{}
			out = append(out, clean)
		}
		if resolved, err := filepath.EvalSymlinks(clean); err == nil {
			resolved = filepath.Clean(resolved)
			if _, ok := seen[resolved]; !ok {
				seen[resolved] = struct{}{}
				out = append(out, resolved)
			}
		}
	}
	if strings.TrimSpace(homeDir) != "" {
		cleanHome := filepath.Clean(homeDir)
		add(filepath.Join(cleanHome, ".local", "state", "diskledger"))
		add(filepath.Join(cleanHome, ".local", "state", "heap-sweeper"))
	}
	if xdgState := strings.TrimSpace(os.Getenv("XDG_STATE_HOME")); xdgState != "" {
		add(filepath.Join(xdgState, "diskledger"))
		add(filepath.Join(xdgState, "heap-sweeper"))
	}
	for _, p := range excludedPaths {
		add(p)
	}
	return out
}

func isExcludedPrefix(cleanPath string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if cleanPath == prefix || strings.HasPrefix(cleanPath, prefix+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func matchesExcluded(entryPath, name string, patterns []string) bool {
	slashPath := filepath.ToSlash(entryPath)
	for _, pat := range patterns {
		pat = strings.TrimSpace(pat)
		if pat == "" {
			continue
		}
		if name == pat {
			return true
		}
		if matched, err := filepath.Match(pat, name); err == nil && matched {
			return true
		}
		if strings.Contains(pat, "/") {
			cleanPat := strings.Trim(filepath.ToSlash(pat), "/")
			if strings.HasSuffix(slashPath, "/"+cleanPat) || strings.Contains(slashPath, "/"+cleanPat+"/") {
				return true
			}
		}
	}
	return false
}

func ptrInt64(v int64) *int64 {
	return &v
}
