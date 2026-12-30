package bridge

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/envolvosystems/heap-sweeper/internal/classify"
	"github.com/envolvosystems/heap-sweeper/internal/config"
	"github.com/envolvosystems/heap-sweeper/internal/quarantine"
	"github.com/envolvosystems/heap-sweeper/internal/report"
	"github.com/envolvosystems/heap-sweeper/internal/scanner"
	"github.com/envolvosystems/heap-sweeper/internal/snapshots"
)

// Event names emitted from Go to the Wails frontend.
const (
	EventScanProgress      = "scan:progress"
	EventScanObservation   = "scan:observation"
	EventScanDone          = "scan:done"
	EventQuarantineUpdated = "quarantine:updated"
	EventHistoryUpdated    = "history:updated"
)

const (
	defaultOverviewBudget = 30 * time.Second
	defaultInspectBudget  = 30 * time.Second
	defaultRetryBudget    = 120 * time.Second
	defaultAreaTimeout    = 15 * time.Second
)

// Emitter abstracts Wails event emission so App can be tested without a GUI window.
type Emitter interface {
	Emit(event string, data any)
}

type wailsEmitter struct {
	ctx context.Context
}

func (e wailsEmitter) Emit(event string, data any) {
	if e.ctx == nil {
		return
	}
	wailsruntime.EventsEmit(e.ctx, event, data)
}

// ScanDoneEvent is emitted on "scan:done" when an asynchronous scan completes or is cancelled.
type ScanDoneEvent struct {
	ScanID    string `json:"scanId"`
	Mode      string `json:"mode"`
	Root      string `json:"root,omitempty"`
	Count     int    `json:"count"`
	Cancelled bool   `json:"cancelled"`
	Error     string `json:"error,omitempty"`
	ElapsedMs int64  `json:"elapsedMs"`
}

// Options configures a bridge App instance for production or headless testing.
type Options struct {
	HomeDir           string
	StateDir          string
	ConfigPath        string
	SettingsPath      string
	VolumePath        string
	Emitter           Emitter
	DefaultRootsFn    func(homeDir string) []string
	RevealFn          func(path string) error
	SelectDirFn       func(title string) (string, error)
	SaveFileFn        func(title, defaultFilename, ext string) (string, error)
	ListSnapshotsFn   func(ctx context.Context) snapshots.Report
	LaunchctlLookupFn classify.LaunchctlLookupFunc
	WorktreeStatusFn  classify.WorktreeStatusFunc
}

// App exposes DiskLedger's scanning, settings, quarantine, and system inspection operations
// to the Wails v2 frontend.
type App struct {
	mu           sync.Mutex
	transitionMu sync.Mutex

	ctx              context.Context
	emitter          Emitter
	activeCancel     context.CancelFunc
	activeDone       chan struct{}
	activeSuppressed *atomic.Bool
	scanSeq          uint64

	homeDir           string
	stateDir          string
	configPath        string
	settingsPath      string
	volumePath        string
	quarantine        *quarantine.Manager
	history           *report.HistoryStore
	defaultRootsFn    func(homeDir string) []string
	customRootsFn     bool
	revealFn          func(path string) error
	selectDirFn       func(title string) (string, error)
	saveFileFn        func(title, defaultFilename, ext string) (string, error)
	listSnapshotsFn   func(ctx context.Context) snapshots.Report
	launchctlLookupFn classify.LaunchctlLookupFunc
	worktreeStatusFn  classify.WorktreeStatusFunc
}

// NewApp constructs an App using standard macOS/XDG home, config, and state directories.
func NewApp() *App {
	return NewAppWithOptions(Options{})
}

// NewAppWithOptions constructs an App with injectable paths and hooks for testing.
func NewAppWithOptions(opts Options) *App {
	homeDir := strings.TrimSpace(opts.HomeDir)
	if homeDir == "" {
		if h, err := os.UserHomeDir(); err == nil {
			homeDir = h
		}
	}
	if homeDir != "" {
		homeDir = filepath.Clean(homeDir)
	}

	stateDir := strings.TrimSpace(opts.StateDir)
	if stateDir == "" {
		if xdgState := strings.TrimSpace(os.Getenv("XDG_STATE_HOME")); xdgState != "" {
			stateDir = filepath.Join(xdgState, "diskledger")
		} else if homeDir != "" {
			stateDir = filepath.Join(homeDir, ".local", "state", "diskledger")
		}
	}
	if stateDir != "" {
		stateDir = filepath.Clean(stateDir)
	}

	configPath := strings.TrimSpace(opts.ConfigPath)
	if configPath == "" {
		if xdgConfig := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdgConfig != "" {
			configPath = filepath.Join(xdgConfig, "heap-sweeper", "config.conf")
		} else if homeDir != "" {
			configPath = filepath.Join(homeDir, ".config", "heap-sweeper", "config.conf")
		}
	}
	if configPath != "" {
		configPath = filepath.Clean(configPath)
	}

	settingsPath := strings.TrimSpace(opts.SettingsPath)
	if settingsPath == "" {
		if xdgConfig := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdgConfig != "" {
			settingsPath = filepath.Join(xdgConfig, "diskledger", "settings.json")
		} else if homeDir != "" {
			settingsPath = filepath.Join(homeDir, ".config", "diskledger", "settings.json")
		}
	}
	if settingsPath != "" {
		settingsPath = filepath.Clean(settingsPath)
	}

	volumePath := strings.TrimSpace(opts.VolumePath)
	if volumePath == "" {
		if homeDir != "" {
			volumePath = homeDir
		} else {
			volumePath = "/"
		}
	}
	volumePath = filepath.Clean(volumePath)

	customRootsFn := opts.DefaultRootsFn != nil
	defaultRootsFn := opts.DefaultRootsFn
	if defaultRootsFn == nil {
		defaultRootsFn = scanner.DefaultMacRoots
	}

	revealFn := opts.RevealFn
	if revealFn == nil {
		revealFn = defaultRevealInFinder
	}

	var historyStore *report.HistoryStore
	if stateDir != "" {
		historyStore = report.NewHistoryStore(filepath.Join(stateDir, "history"), report.DefaultHistoryRetention)
	}

	return &App{
		emitter:           opts.Emitter,
		homeDir:           homeDir,
		stateDir:          stateDir,
		configPath:        configPath,
		settingsPath:      settingsPath,
		volumePath:        volumePath,
		quarantine:        quarantine.NewManager(stateDir, homeDir),
		history:           historyStore,
		defaultRootsFn:    defaultRootsFn,
		customRootsFn:     customRootsFn,
		revealFn:          revealFn,
		selectDirFn:       opts.SelectDirFn,
		saveFileFn:        opts.SaveFileFn,
		listSnapshotsFn:   opts.ListSnapshotsFn,
		launchctlLookupFn: opts.LaunchctlLookupFn,
		worktreeStatusFn:  opts.WorktreeStatusFn,
	}
}

// Startup is invoked by Wails when the application context is ready.
func (a *App) Startup(ctx context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ctx = ctx
	if a.emitter == nil && ctx != nil {
		a.emitter = wailsEmitter{ctx: ctx}
	}
}

// Shutdown is invoked by Wails before exit; it cancels any running scan and waits for it to stop.
func (a *App) Shutdown(_ context.Context) {
	a.transitionMu.Lock()
	defer a.transitionMu.Unlock()
	a.cancelAndWait(true)
}

// GetVolumeInfo returns capacity metrics for the volume hosting the user's home directory.
func (a *App) GetVolumeInfo() (scanner.VolumeInfo, error) {
	return scanner.VolumeSnapshot(a.volumePath)
}

// GetSettings returns the current persistent scan settings (seeding from legacy config.conf if needed).
func (a *App) GetSettings() (config.Settings, error) {
	return config.LoadSettings(a.settingsPath, a.configPath, a.homeDir)
}

// SaveSettings validates and persists updated scan settings to settings.json.
func (a *App) SaveSettings(s config.Settings) (config.Settings, error) {
	return config.SaveSettings(a.settingsPath, s, a.homeDir)
}

// ResetSettings restores default scan settings and persists them to settings.json.
func (a *App) ResetSettings() (config.Settings, error) {
	return config.SaveSettings(a.settingsPath, config.DefaultSettings(a.homeDir), a.homeDir)
}

// SelectDirectory opens a native macOS folder picker and returns the chosen path (empty if cancelled).
func (a *App) SelectDirectory(title string) (string, error) {
	if strings.TrimSpace(title) == "" {
		title = "Selecionar pasta para varredura"
	}
	if a.selectDirFn != nil {
		return a.selectDirFn(title)
	}
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()
	if ctx == nil {
		return "", errors.New("window context unavailable")
	}
	return wailsruntime.OpenDirectoryDialog(ctx, wailsruntime.OpenDialogOptions{
		Title:            title,
		DefaultDirectory: a.homeDir,
	})
}

// StartFullScan runs the unified user-triggered scan using saved Settings:
// Phase 1 measures selected storage areas (depth 0 or 1); Phase 2 scans *.hprof dumps if enabled.
func (a *App) StartFullScan() error {
	settings, err := a.GetSettings()
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}

	aiEnv := classify.ResolveAIEnv(context.Background(), a.homeDir, a.launchctlLookupFn)

	var roots []string
	if a.customRootsFn {
		roots = a.defaultRootsFn(a.homeDir)
	} else {
		roots = scanner.RootsForSettingsWithEnv(a.homeDir, settings, aiEnv)
	}

	budget := time.Duration(settings.BudgetSeconds) * time.Second
	timeout := time.Duration(settings.AreaTimeoutSeconds) * time.Second
	if budget < timeout {
		timeout = budget
	}

	opts := scanner.Options{
		Budget:           budget,
		Timeout:          timeout,
		MaxChildren:      settings.MaxChildren,
		MinFileBytes:     int64(settings.LargeFileMiB) * 1024 * 1024,
		HomeDir:          a.homeDir,
		ExcludedPatterns: settings.ExcludedPatterns,
		AIEnv:            &aiEnv,
		WorktreeStatusFn: a.worktreeStatusFn,
	}

	includeDumps := settings.Presets.HprofDumps
	overviewWeight := 100
	if len(roots) == 0 {
		overviewWeight = 0
	} else if includeDumps {
		overviewWeight = 80
	}

	return a.beginScan("full", "", func(
		ctx context.Context,
		emitObs func(scanner.Observation),
		emitProg func(scanner.ProgressEvent),
	) (int, error) {
		start := time.Now()
		budgetCtx, cancelBudget := context.WithTimeout(ctx, budget)
		defer cancelBudget()
		deadline, _ := budgetCtx.Deadline()
		totalCount := 0
		var obsMu sync.Mutex
		var overviewObs []scanner.Observation
		var collectedDumps []scanner.Observation

		if len(roots) > 0 {
			emitProg(scanner.ProgressEvent{
				Completed:   0,
				Total:       len(roots),
				CurrentPath: "",
				ElapsedMs:   0,
				Phase:       "overview",
				Percent:     2,
			})

			emitOverviewObs := func(obs scanner.Observation) {
				obs.Source = "overview"
				obsMu.Lock()
				overviewObs = append(overviewObs, obs)
				obsMu.Unlock()
				emitObs(obs)
			}

			if settings.OverviewDepth == 1 {
				for idx, root := range roots {
					if ctx.Err() != nil {
						return totalCount, ctx.Err()
					}
					remaining := time.Until(deadline)
					if remaining <= 0 || budgetCtx.Err() != nil {
						break
					}
					rootsLeft := len(roots) - idx
					perRoot := remaining / time.Duration(rootsLeft)
					if perRoot < 250*time.Millisecond {
						perRoot = remaining
					}
					rootOpts := opts
					rootOpts.Budget = perRoot
					if rootOpts.Timeout > perRoot {
						rootOpts.Timeout = perRoot
					}
					rootOpts.IncludeFiles = settings.IncludeLargeFilesByDefault
					emitProg(scanner.ProgressEvent{
						Completed:   idx,
						Total:       len(roots),
						CurrentPath: root,
						ElapsedMs:   time.Since(start).Milliseconds(),
						Phase:       "overview",
						Percent:     max(2, (idx*overviewWeight)/len(roots)),
					})
					obs, err := scanner.InspectRoot(budgetCtx, root, rootOpts, emitOverviewObs, nil)
					totalCount += len(obs)
					if err != nil && errors.Is(ctx.Err(), context.Canceled) {
						return totalCount, ctx.Err()
					}
					if ctx.Err() == nil {
						pct := ((idx + 1) * overviewWeight) / len(roots)
						emitProg(scanner.ProgressEvent{
							Completed:   idx + 1,
							Total:       len(roots),
							CurrentPath: root,
							ElapsedMs:   time.Since(start).Milliseconds(),
							Phase:       "overview",
							Percent:     pct,
						})
					}
				}
			} else {
				obs, err := scanner.Overview(budgetCtx, roots, opts, emitOverviewObs, func(p scanner.ProgressEvent) {
					pct := 2
					if p.Total > 0 {
						pct = (p.Completed * overviewWeight) / p.Total
						if pct < 2 {
							pct = 2
						}
					}
					p.Phase = "overview"
					p.Percent = pct
					emitProg(p)
				})
				totalCount += len(obs)
				if err != nil && errors.Is(ctx.Err(), context.Canceled) {
					return totalCount, ctx.Err()
				}
			}
		}

		if includeDumps && ctx.Err() == nil && budgetCtx.Err() == nil {
			dumpsStartPct := max(2, overviewWeight)
			emitProg(scanner.ProgressEvent{
				Completed:   0,
				Total:       0,
				CurrentPath: "",
				ElapsedMs:   time.Since(start).Milliseconds(),
				Phase:       "dumps",
				Percent:     dumpsStartPct,
			})
			var excludedPaths []string
			if a.stateDir != "" {
				excludedPaths = append(excludedPaths, a.stateDir)
			}

			var foundDumps atomic.Int64
			tickerStop := make(chan struct{})
			tickerDone := make(chan struct{})
			go func() {
				defer close(tickerDone)
				tk := time.NewTicker(400 * time.Millisecond)
				defer tk.Stop()
				span := 99 - dumpsStartPct
				if span < 1 {
					span = 1
				}
				for {
					select {
					case <-tickerStop:
						return
					case <-budgetCtx.Done():
						return
					case <-tk.C:
						elapsed := time.Since(start)
						ratio := float64(elapsed) / float64(budget)
						if ratio > 0.95 {
							ratio = 0.95
						}
						pct := dumpsStartPct + int(ratio*float64(span))
						if pct > 99 {
							pct = 99
						}
						n := int(foundDumps.Load())
						emitProg(scanner.ProgressEvent{
							Completed:   n,
							Total:       n,
							CurrentPath: "",
							ElapsedMs:   elapsed.Milliseconds(),
							Phase:       "dumps",
							Percent:     pct,
						})
					}
				}
			}()

			dumpObs, err := scanner.ScanDumps(budgetCtx, settings.ToDumpConfig(), a.homeDir, func(item scanner.Observation) {
				n := int(foundDumps.Add(1))
				item.Source = "dumps"
				emitObs(item)
				pct := min(99, dumpsStartPct+min(19, n*2))
				emitProg(scanner.ProgressEvent{
					Completed:   n,
					Total:       n,
					CurrentPath: item.Path,
					ElapsedMs:   time.Since(start).Milliseconds(),
					Phase:       "dumps",
					Percent:     pct,
				})
			}, excludedPaths...)
			close(tickerStop)
			<-tickerDone
			collectedDumps = dumpObs
			totalCount += len(dumpObs)
			if err != nil && errors.Is(ctx.Err(), context.Canceled) {
				return totalCount, ctx.Err()
			}
		}

		if ctx.Err() == nil {
			if totalCount > 0 {
				a.recordScanHistory(settings.Language, overviewObs, collectedDumps)
			}
			emitProg(scanner.ProgressEvent{
				Completed:   len(roots),
				Total:       len(roots),
				CurrentPath: "",
				ElapsedMs:   time.Since(start).Milliseconds(),
				Phase:       "done",
				Percent:     100,
			})
		}

		return totalCount, ctx.Err()
	})
}

// StartOverview cancels any active scan and asynchronously measures the preset macOS storage areas.
func (a *App) StartOverview(budgetSeconds int) error {
	budget := defaultOverviewBudget
	if budgetSeconds > 0 {
		budget = time.Duration(budgetSeconds) * time.Second
	}
	timeout := defaultAreaTimeout
	if budget < timeout {
		timeout = budget
	}

	roots := a.defaultRootsFn(a.homeDir)
	opts := scanner.Options{
		Budget:  budget,
		Timeout: timeout,
		HomeDir: a.homeDir,
	}

	return a.beginScan("overview", "", func(
		ctx context.Context,
		emitObs func(scanner.Observation),
		emitProg func(scanner.ProgressEvent),
	) (int, error) {
		emitProg(scanner.ProgressEvent{
			Completed:   0,
			Total:       len(roots),
			CurrentPath: "",
			ElapsedMs:   0,
		})
		obs, err := scanner.Overview(ctx, roots, opts, emitObs, emitProg)
		return len(obs), err
	})
}

// InspectRoot cancels any active scan and asynchronously inspects immediate children
// (and optional large files) under root.
func (a *App) InspectRoot(root string, includeFiles bool, minFileMiB int, budgetSeconds int) error {
	if strings.TrimSpace(root) == "" {
		return errors.New("root path is required")
	}
	cleanRoot := filepath.Clean(root)
	if _, err := os.Lstat(cleanRoot); errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect root %q: %w", cleanRoot, err)
	}

	// Fall back to safe defaults if settings cannot be loaded so drill-down stays usable.
	settings, err := a.GetSettings()
	if err != nil {
		settings = config.DefaultSettings(a.homeDir)
	}
	budget := defaultInspectBudget
	if budgetSeconds > 0 {
		budget = time.Duration(budgetSeconds) * time.Second
	} else if settings.BudgetSeconds > 0 {
		budget = time.Duration(settings.BudgetSeconds) * time.Second
	}
	timeout := defaultAreaTimeout
	if settings.AreaTimeoutSeconds > 0 {
		timeout = time.Duration(settings.AreaTimeoutSeconds) * time.Second
	}
	if budget < timeout {
		timeout = budget
	}

	var minFileBytes int64
	if minFileMiB > 0 {
		minFileBytes = int64(minFileMiB) * 1024 * 1024
	} else if settings.LargeFileMiB > 0 {
		minFileBytes = int64(settings.LargeFileMiB) * 1024 * 1024
	}

	aiEnv := classify.ResolveAIEnv(context.Background(), a.homeDir, a.launchctlLookupFn)
	opts := scanner.Options{
		Budget:           budget,
		Timeout:          timeout,
		IncludeFiles:     includeFiles,
		MinFileBytes:     minFileBytes,
		MaxChildren:      settings.MaxChildren,
		HomeDir:          a.homeDir,
		ExcludedPatterns: settings.ExcludedPatterns,
		AIEnv:            &aiEnv,
		WorktreeStatusFn: a.worktreeStatusFn,
	}

	return a.beginScan("inspect", cleanRoot, func(
		ctx context.Context,
		emitObs func(scanner.Observation),
		emitProg func(scanner.ProgressEvent),
	) (int, error) {
		emitProg(scanner.ProgressEvent{
			Completed:   0,
			Total:       0,
			CurrentPath: cleanRoot,
			ElapsedMs:   0,
		})
		obs, err := scanner.InspectRoot(ctx, cleanRoot, opts, emitObs, emitProg)
		return len(obs), err
	})
}

// RetryArea cancels any active scan and re-measures a single storage area with a dedicated budget.
func (a *App) RetryArea(path string, budgetSeconds int) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("area path is required")
	}
	cleanPath := filepath.Clean(path)

	budget := defaultRetryBudget
	if budgetSeconds > 0 {
		budget = time.Duration(budgetSeconds) * time.Second
	}

	aiEnv := classify.ResolveAIEnv(context.Background(), a.homeDir, a.launchctlLookupFn)
	opts := scanner.Options{
		Workers:          1,
		Timeout:          budget,
		Budget:           budget,
		HomeDir:          a.homeDir,
		AIEnv:            &aiEnv,
		WorktreeStatusFn: a.worktreeStatusFn,
	}

	return a.beginScan("retry", cleanPath, func(
		ctx context.Context,
		emitObs func(scanner.Observation),
		emitProg func(scanner.ProgressEvent),
	) (int, error) {
		emitProg(scanner.ProgressEvent{
			Completed:   0,
			Total:       1,
			CurrentPath: cleanPath,
			ElapsedMs:   0,
		})
		obs, err := scanner.Overview(ctx, []string{cleanPath}, opts, emitObs, emitProg)
		return len(obs), err
	})
}

// CancelScan signals any active scan to stop without blocking the caller.
func (a *App) CancelScan() {
	a.mu.Lock()
	cancel := a.activeCancel
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// ScanDumps loads current settings (or legacy config.conf) and asynchronously searches for matching *.hprof heap dumps.
func (a *App) ScanDumps() error {
	settings, err := a.GetSettings()
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}
	cfg := settings.ToDumpConfig()

	return a.beginScan("dumps", "", func(
		ctx context.Context,
		emitObs func(scanner.Observation),
		emitProg func(scanner.ProgressEvent),
	) (int, error) {
		start := time.Now()
		emitProg(scanner.ProgressEvent{
			Completed:   0,
			Total:       0,
			CurrentPath: "",
			ElapsedMs:   0,
		})
		var excludedPaths []string
		if a.stateDir != "" {
			excludedPaths = append(excludedPaths, a.stateDir)
		}
		found := 0
		obs, err := scanner.ScanDumps(ctx, cfg, a.homeDir, func(item scanner.Observation) {
			found++
			emitObs(item)
			emitProg(scanner.ProgressEvent{
				Completed:   found,
				Total:       found,
				CurrentPath: item.Path,
				ElapsedMs:   time.Since(start).Milliseconds(),
			})
		}, excludedPaths...)
		return len(obs), err
	})
}

// ListLocalSnapshots performs a read-only query of APFS local snapshots via tmutil.
// Unavailability is modeled inside the returned Report rather than as a Go error.
func (a *App) ListLocalSnapshots() (snapshots.Report, error) {
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	if a.listSnapshotsFn != nil {
		return a.listSnapshotsFn(ctx), nil
	}
	return snapshots.ListLocalSnapshots(ctx, nil, snapshots.DefaultVolumes()), nil
}

// ListQuarantine returns all currently staged or missing quarantine entries.
func (a *App) ListQuarantine() ([]quarantine.Entry, error) {
	entries, err := a.quarantine.List()
	if err != nil {
		return nil, err
	}
	if entries == nil {
		return []quarantine.Entry{}, nil
	}
	return entries, nil
}

// StageToQuarantine validates and moves eligible paths into reversible quarantine,
// emitting "quarantine:updated" with the refreshed list when state changes.
func (a *App) StageToQuarantine(paths []string) ([]quarantine.Entry, error) {
	staged, err := a.quarantine.Stage(paths)
	if len(staged) > 0 {
		a.emitQuarantineUpdated()
	}
	return staged, err
}

// RestoreFromQuarantine moves a staged item back to its original path without overwriting,
// emitting "quarantine:updated" whenever the entry transitioned to restored.
func (a *App) RestoreFromQuarantine(entryID string) (quarantine.Entry, error) {
	entry, err := a.quarantine.Restore(entryID)
	if err == nil || entry.Status == quarantine.StatusRestored {
		a.emitQuarantineUpdated()
	}
	return entry, err
}

// PurgeQuarantine permanently removes specified quarantined items inside the quarantine root,
// emitting "quarantine:updated" when state changes.
func (a *App) PurgeQuarantine(entryIDs []string) ([]quarantine.Entry, error) {
	purged, err := a.quarantine.Purge(entryIDs)
	if len(purged) > 0 {
		a.emitQuarantineUpdated()
	}
	return purged, err
}

// RevealInFinder validates that path is absolute and exists via os.Lstat, then opens it in macOS Finder.
func (a *App) RevealInFinder(path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("path is required")
	}
	cleanPath := filepath.Clean(path)
	if !filepath.IsAbs(cleanPath) {
		return fmt.Errorf("reveal in finder %q: path must be absolute", cleanPath)
	}
	if _, err := os.Lstat(cleanPath); err != nil {
		return fmt.Errorf("reveal in finder %q: %w", cleanPath, err)
	}
	return a.revealFn(cleanPath)
}

// ListScanHistory returns saved schemaVersion "1" scan snapshots ordered newest-first.
// It is strictly read-only and returns an empty slice when no history exists yet.
func (a *App) ListScanHistory() ([]report.HistoryEntry, error) {
	if a.history == nil {
		return []report.HistoryEntry{}, nil
	}
	entries, err := a.history.List()
	if err != nil {
		return nil, err
	}
	if entries == nil {
		return []report.HistoryEntry{}, nil
	}
	return entries, nil
}

// CompareScans loads two saved schemaVersion "1" snapshots and computes a deterministic diff.
func (a *App) CompareScans(beforeID, afterID string) (report.ScanDiff, error) {
	if a.history == nil {
		return report.ScanDiff{}, errors.New("scan history is not configured")
	}
	beforeDoc, err := a.history.Load(beforeID)
	if err != nil {
		return report.ScanDiff{}, fmt.Errorf("load before snapshot: %w", err)
	}
	afterDoc, err := a.history.Load(afterID)
	if err != nil {
		return report.ScanDiff{}, fmt.Errorf("load after snapshot: %w", err)
	}
	return report.CompareDocuments(beforeID, beforeDoc, afterID, afterDoc)
}

// ExportDiagnosticReport builds and renders a privacy-redacted diagnostic report,
// prompts the user for a destination path, and writes the file atomically.
func (a *App) ExportDiagnosticReport(req report.ExportRequest) (report.ExportResult, error) {
	now := time.Now().UTC()
	doc, err := report.BuildDocument(req, a.homeDir, now)
	if err != nil {
		return report.ExportResult{}, err
	}
	payload, err := report.Render(doc, req.Format)
	if err != nil {
		return report.ExportResult{}, err
	}

	ext := "json"
	filterLabel := "JSON (*.json)"
	if req.Format == report.FormatMarkdown {
		ext = "md"
		filterLabel = "Markdown (*.md)"
	}

	defaultFilename := fmt.Sprintf("diskledger-report-%s.%s", now.Format("2006-01-02"), ext)
	title := "Export diagnostic report"
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(req.Locale)), "pt") {
		title = "Exportar relatório de diagnóstico"
	}

	var destPath string
	if a.saveFileFn != nil {
		destPath, err = a.saveFileFn(title, defaultFilename, ext)
	} else {
		a.mu.Lock()
		ctx := a.ctx
		a.mu.Unlock()
		if ctx == nil {
			return report.ExportResult{}, errors.New("window context unavailable")
		}

		defaultDir := a.homeDir
		if a.homeDir != "" {
			desktopDir := filepath.Join(a.homeDir, "Desktop")
			if info, statErr := os.Stat(desktopDir); statErr == nil && info.IsDir() {
				defaultDir = desktopDir
			}
		}

		destPath, err = wailsruntime.SaveFileDialog(ctx, wailsruntime.SaveDialogOptions{
			Title:            title,
			DefaultDirectory: defaultDir,
			DefaultFilename:  defaultFilename,
			Filters: []wailsruntime.FileFilter{
				{
					DisplayName: filterLabel,
					Pattern:     "*." + ext,
				},
			},
		})
	}
	if err != nil {
		return report.ExportResult{}, err
	}
	if strings.TrimSpace(destPath) == "" {
		return report.ExportResult{
			Cancelled: true,
			Format:    req.Format,
		}, nil
	}

	if err := report.WriteAtomic(destPath, payload); err != nil {
		return report.ExportResult{}, err
	}

	return report.ExportResult{
		Saved:        true,
		Path:         destPath,
		DisplayPath:  report.RedactHomePath(destPath, a.homeDir),
		Format:       req.Format,
		BytesWritten: len(payload),
	}, nil
}

func (a *App) beginScan(
	mode string,
	root string,
	run func(ctx context.Context, emitObs func(scanner.Observation), emitProg func(scanner.ProgressEvent)) (int, error),
) error {
	a.transitionMu.Lock()
	defer a.transitionMu.Unlock()

	a.cancelAndWait(true)

	a.mu.Lock()
	a.scanSeq++
	scanID := fmt.Sprintf("scan-%d", a.scanSeq)
	baseCtx := a.ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	scanCtx, cancel := context.WithCancel(baseCtx)
	done := make(chan struct{})
	suppressed := &atomic.Bool{}
	a.activeCancel = cancel
	a.activeDone = done
	a.activeSuppressed = suppressed
	a.mu.Unlock()

	go func() {
		start := time.Now()
		defer func() {
			cancel()
			a.mu.Lock()
			if a.activeDone == done {
				a.activeCancel = nil
				a.activeDone = nil
				a.activeSuppressed = nil
			}
			a.mu.Unlock()
			close(done)
		}()

		count, err := run(
			scanCtx,
			func(obs scanner.Observation) {
				if suppressed.Load() {
					return
				}
				a.emit(EventScanObservation, obs)
			},
			func(prog scanner.ProgressEvent) {
				if suppressed.Load() {
					return
				}
				a.emit(EventScanProgress, prog)
			},
		)

		cancelled := errors.Is(err, context.Canceled) || errors.Is(scanCtx.Err(), context.Canceled)
		doneEv := ScanDoneEvent{
			ScanID:    scanID,
			Mode:      mode,
			Root:      root,
			Count:     count,
			Cancelled: cancelled,
			ElapsedMs: time.Since(start).Milliseconds(),
		}
		if err != nil && !cancelled {
			doneEv.Error = err.Error()
		}
		a.emit(EventScanDone, doneEv)
	}()

	return nil
}

func (a *App) cancelAndWait(suppressEmissions bool) {
	a.mu.Lock()
	cancel := a.activeCancel
	done := a.activeDone
	suppressed := a.activeSuppressed
	a.mu.Unlock()

	if suppressEmissions && suppressed != nil {
		suppressed.Store(true)
	}
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

func (a *App) emit(event string, data any) {
	a.mu.Lock()
	em := a.emitter
	a.mu.Unlock()
	if em != nil {
		em.Emit(event, data)
	}
}

func (a *App) emitQuarantineUpdated() {
	entries, err := a.quarantine.List()
	if err != nil {
		return
	}
	if entries == nil {
		entries = []quarantine.Entry{}
	}
	a.emit(EventQuarantineUpdated, entries)
}

func (a *App) recordScanHistory(locale string, overview, dumps []scanner.Observation) {
	if a.history == nil {
		return
	}
	vol, _ := scanner.VolumeSnapshot(a.volumePath)
	qEntries, _ := a.quarantine.List()
	stagedCount := 0
	var stagedBytes int64
	for _, entry := range qEntries {
		if entry.Status == quarantine.StatusStaged {
			stagedCount++
			stagedBytes += entry.AllocatedBytes
		}
	}
	doc, err := report.BuildDocument(report.ExportRequest{
		Format:          report.FormatJSON,
		Locale:          locale,
		Volume:          vol,
		Overview:        overview,
		Dumps:           dumps,
		QuarantineCount: stagedCount,
		QuarantineBytes: stagedBytes,
	}, a.homeDir, time.Now().UTC())
	if err != nil {
		return
	}
	if _, err := a.history.Save(doc); err != nil {
		return
	}
	a.emitHistoryUpdated()
}

func (a *App) emitHistoryUpdated() {
	if a.history == nil {
		return
	}
	entries, err := a.history.List()
	if err != nil {
		return
	}
	if entries == nil {
		entries = []report.HistoryEntry{}
	}
	a.emit(EventHistoryUpdated, entries)
}

func defaultRevealInFinder(path string) error {
	return exec.Command("open", "-R", path).Run()
}
