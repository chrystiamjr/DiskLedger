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
	dev            uint64
	ino            uint64
	allocatedBytes int64
	logicalBytes   int64
	hardLinks      int
	modTimeUnix    int64
	kind           string
}

type dirMeasureResult struct {
	allocatedBytes *int64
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
	if strings.TrimSpace(homeDir) == "" {
		if h, err := os.UserHomeDir(); err == nil {
			homeDir = h
		}
	}
	cleanHome := ""
	if strings.TrimSpace(homeDir) != "" {
		cleanHome = filepath.Clean(homeDir)
	}

	candidates := make([]string, 0, 16+len(s.CustomRoots))
	if s.Presets.Docker && cleanHome != "" {
		candidates = append(candidates, filepath.Join(cleanHome, "Library/Containers/com.docker.docker"))
	}
	if s.Presets.Simulators {
		if cleanHome != "" {
			candidates = append(candidates, filepath.Join(cleanHome, "Library/Developer/CoreSimulator"))
		}
		candidates = append(candidates, "/Library/Developer/CoreSimulator")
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
		candidates = append(candidates, filepath.Clean(custom))
	}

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
		(s.Presets.Docker || s.Presets.Simulators || s.Presets.Applications ||
			s.Presets.BuildCaches || s.Presets.UserCaches || s.Presets.PersonalFolders) {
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
	if ctx == nil {
		ctx = context.Background()
	}
	opts = normalizeOptions(opts)
	cleanRoot := filepath.Clean(root)
	start := time.Now()

	budgetCtx, cancelBudget := context.WithTimeout(ctx, opts.Budget)
	defer cancelBudget()

	rootInfo, err := os.Lstat(cleanRoot)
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

	rootMeta := extractFileStat(rootInfo)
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
		var allocPtr, logPtr *int64
		if rootMeta.kind == "file" {
			allocPtr = ptrInt64(rootMeta.allocatedBytes)
			logPtr = ptrInt64(rootMeta.logicalBytes)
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
		if onObs != nil {
			onObs(obs)
		}
		return []Observation{obs}, nil
	}

	entries, err := os.ReadDir(cleanRoot)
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
		priority int
	}
	children := make([]childItem, 0, len(entries))
	for _, entry := range entries {
		childPath := filepath.Join(cleanRoot, entry.Name())
		cls := classify.Path(childPath, opts.HomeDir)
		children = append(children, childItem{
			path:     childPath,
			priority: cls.ReviewPriority,
		})
	}
	sort.SliceStable(children, func(i, j int) bool {
		return children[i].priority < children[j].priority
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

		info, err := os.Lstat(child.path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				cbMu.Lock()
				if total > completed {
					total--
				}
				cbMu.Unlock()
				continue
			}
			if isPermissionErr(err) {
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

		meta := extractFileStat(info)
		switch {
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
		case meta.dev != rootMeta.dev:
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
				emit(buildObservation(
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
				))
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
						res := measureDir(ctx, budgetCtx, areaCtx, dirPath, &rootDev)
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
		findLargeFiles(ctx, budgetCtx, cleanRoot, rootMeta.dev, opts, seenFiles, emittedFiles, emit)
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
		if info, err := os.Lstat(cleanRoot); err == nil && info.Mode()&os.ModeSymlink != 0 {
			if isMacOSRootSymlink(cleanRoot) {
				resolvedRoot = "/private" + cleanRoot
			} else {
				continue
			}
		}

		rootInfo, err := os.Lstat(resolvedRoot)
		if err != nil || !rootInfo.IsDir() || rootInfo.Mode()&os.ModeSymlink != 0 {
			continue
		}
		rootDev := extractFileStat(rootInfo).dev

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

			entries, err := os.ReadDir(curDir)
			if err != nil {
				continue
			}

			// Push subdirectories in reverse order so stack pops in sorted order.
			var subDirs []string
			for _, entry := range entries {
				if ctx.Err() != nil {
					return results, ctx.Err()
				}
				name := entry.Name()
				entryPath := filepath.Join(curDir, name)

				if isOSExcludedPath(entryPath) ||
					isExcludedPrefix(entryPath, excludedPrefixes) ||
					matchesExcluded(entryPath, name, cfg.ExcludedPatterns) {
					continue
				}
				if entry.Type()&os.ModeSymlink != 0 {
					continue
				}

				info, err := os.Lstat(entryPath)
				if err != nil {
					continue
				}
				meta := extractFileStat(info)
				if meta.kind == "symlink" || meta.dev != rootDev {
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
				if minAge > 0 && now.Sub(info.ModTime()) < minAge {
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
	if areaCtx.Err() != nil {
		st, detail := statusDuringMeasure(parentCtx, budgetCtx, areaCtx)
		return buildObservation(rootPath, "directory", st, nil, nil, 0, 0, "", detail, homeDir)
	}

	info, err := os.Lstat(rootPath)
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

	meta := extractFileStat(info)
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
		return buildObservation(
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
	case "directory":
		res := measureDir(parentCtx, budgetCtx, areaCtx, rootPath, nil)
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
	if areaCtx.Err() != nil {
		st, detail := statusDuringMeasure(parentCtx, budgetCtx, areaCtx)
		return dirMeasureResult{kind: "directory", status: st, detail: detail}
	}

	rootInfo, err := os.Lstat(rootPath)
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

	rootMeta := extractFileStat(rootInfo)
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

	rootEntries, err := os.ReadDir(rootPath)
	if err != nil {
		if isPermissionErr(err) {
			return dirMeasureResult{
				kind:        "directory",
				status:      StatusPermissionDenied,
				detail:      "Permission denied reading directory; grant Full Disk Access in macOS Privacy & Security if needed.",
				modTimeUnix: rootMeta.modTimeUnix,
			}
		}
		if errors.Is(err, os.ErrNotExist) {
			return dirMeasureResult{
				kind:        "directory",
				status:      StatusNotScanned,
				detail:      "Directory does not exist.",
				modTimeUnix: rootMeta.modTimeUnix,
				missing:     true,
			}
		}
		if areaCtx.Err() != nil {
			st, detail := statusDuringMeasure(parentCtx, budgetCtx, areaCtx)
			return dirMeasureResult{kind: "directory", status: st, detail: detail, modTimeUnix: rootMeta.modTimeUnix}
		}
		return dirMeasureResult{
			kind:        "directory",
			status:      StatusPartial,
			detail:      fmt.Sprintf("Cannot read directory: %v", err),
			modTimeUnix: rootMeta.modTimeUnix,
		}
	}
	if areaCtx.Err() != nil {
		st, detail := statusDuringMeasure(parentCtx, budgetCtx, areaCtx)
		return dirMeasureResult{kind: "directory", status: st, detail: detail, modTimeUnix: rootMeta.modTimeUnix}
	}

	rootDev := rootMeta.dev
	seen := make(map[devInode]struct{}, 64)
	seen[devInode{dev: rootMeta.dev, ino: rootMeta.ino}] = struct{}{}
	totalBytes := rootMeta.allocatedBytes
	unreadable := 0

	type pendingDir struct {
		path    string
		entries []os.DirEntry
	}
	stack := []pendingDir{{path: rootPath, entries: rootEntries}}

	for len(stack) > 0 {
		if areaCtx.Err() != nil {
			st, detail := statusDuringMeasure(parentCtx, budgetCtx, areaCtx)
			return dirMeasureResult{kind: "directory", status: st, detail: detail, modTimeUnix: rootMeta.modTimeUnix}
		}

		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		entries := cur.entries
		if entries == nil {
			var readErr error
			entries, readErr = os.ReadDir(cur.path)
			if areaCtx.Err() != nil {
				st, detail := statusDuringMeasure(parentCtx, budgetCtx, areaCtx)
				return dirMeasureResult{kind: "directory", status: st, detail: detail, modTimeUnix: rootMeta.modTimeUnix}
			}
			if readErr != nil {
				if !errors.Is(readErr, os.ErrNotExist) {
					unreadable++
				}
				continue
			}
		}

		for _, entry := range entries {
			if areaCtx.Err() != nil {
				st, detail := statusDuringMeasure(parentCtx, budgetCtx, areaCtx)
				return dirMeasureResult{kind: "directory", status: st, detail: detail, modTimeUnix: rootMeta.modTimeUnix}
			}

			if entry.Type()&os.ModeSymlink != 0 {
				continue
			}

			entryPath := filepath.Join(cur.path, entry.Name())
			info, statErr := os.Lstat(entryPath)
			if statErr != nil {
				if !errors.Is(statErr, os.ErrNotExist) {
					unreadable++
				}
				continue
			}

			meta := extractFileStat(info)
			if meta.kind == "symlink" || meta.dev != rootDev {
				continue
			}

			key := devInode{dev: meta.dev, ino: meta.ino}
			if _, dup := seen[key]; !dup {
				seen[key] = struct{}{}
				totalBytes += meta.allocatedBytes
			}

			if meta.kind == "directory" {
				stack = append(stack, pendingDir{path: entryPath})
			}
		}
	}

	if areaCtx.Err() != nil {
		st, detail := statusDuringMeasure(parentCtx, budgetCtx, areaCtx)
		return dirMeasureResult{kind: "directory", status: st, detail: detail, modTimeUnix: rootMeta.modTimeUnix}
	}

	if unreadable > 0 {
		return dirMeasureResult{
			kind:           "directory",
			allocatedBytes: ptrInt64(totalBytes),
			status:         StatusPartial,
			detail:         fmt.Sprintf("Skipped %d unreadable entries (permission denied); allocated bytes cover only readable entries.", unreadable),
			modTimeUnix:    rootMeta.modTimeUnix,
		}
	}

	return dirMeasureResult{
		kind:           "directory",
		allocatedBytes: ptrInt64(totalBytes),
		status:         StatusComplete,
		detail:         "Allocated blocks (512-byte stat blocks); APFS clones, hard links across rows, and snapshots can share storage. Do not sum rows.",
		modTimeUnix:    rootMeta.modTimeUnix,
	}
}

func findLargeFiles(
	parentCtx, budgetCtx context.Context,
	root string,
	rootDev uint64,
	opts Options,
	seenFiles map[devInode]string,
	emittedFiles map[string]struct{},
	emit func(Observation),
) {
	found := 0
	stack := []string{root}

	for len(stack) > 0 && found < opts.MaxFiles {
		if parentCtx.Err() != nil || budgetCtx.Err() != nil {
			return
		}

		curDir := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		entries, err := os.ReadDir(curDir)
		if err != nil {
			continue
		}

		var subDirs []string
		for _, entry := range entries {
			if found >= opts.MaxFiles || parentCtx.Err() != nil || budgetCtx.Err() != nil {
				return
			}
			if entry.Type()&os.ModeSymlink != 0 {
				continue
			}

			entryPath := filepath.Join(curDir, entry.Name())
			if len(opts.ExcludedPatterns) > 0 && matchesExcluded(entryPath, entry.Name(), opts.ExcludedPatterns) {
				continue
			}
			info, err := os.Lstat(entryPath)
			if err != nil {
				continue
			}
			meta := extractFileStat(info)
			if meta.kind == "symlink" || meta.dev != rootDev {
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
				emit(buildObservation(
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
				))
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
		Detail:         detail,
		AllocatedBytes: allocatedBytes,
		LogicalBytes:   logicalBytes,
		HardLinks:      hardLinks,
		App:            app,
		ModTimeUnix:    modTimeUnix,
		CanDrill:       canDrill,
	}
}

func obsFromDirResult(dirPath string, res dirMeasureResult, homeDir string) Observation {
	kind := res.kind
	if kind == "" {
		kind = "directory"
	}
	obs := buildObservation(dirPath, kind, res.status, res.allocatedBytes, nil, 0, res.modTimeUnix, "", res.detail, homeDir)
	if res.missing {
		markMissingObservation(&obs)
	}
	return obs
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
