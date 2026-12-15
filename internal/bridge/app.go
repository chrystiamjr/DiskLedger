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

	"github.com/envolvosystems/heap-sweeper/internal/config"
	"github.com/envolvosystems/heap-sweeper/internal/quarantine"
	"github.com/envolvosystems/heap-sweeper/internal/scanner"
)

// Event names emitted from Go to the Wails frontend.
const (
	EventScanProgress      = "scan:progress"
	EventScanObservation   = "scan:observation"
	EventScanDone          = "scan:done"
	EventQuarantineUpdated = "quarantine:updated"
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
	HomeDir        string
	StateDir       string
	ConfigPath     string
	VolumePath     string
	Emitter        Emitter
	DefaultRootsFn func(homeDir string) []string
	RevealFn       func(path string) error
}

// App exposes heap-sweeper's scanning, quarantine, and system inspection operations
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

	homeDir        string
	stateDir       string
	configPath     string
	volumePath     string
	quarantine     *quarantine.Manager
	defaultRootsFn func(homeDir string) []string
	revealFn       func(path string) error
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
			stateDir = filepath.Join(xdgState, "heap-sweeper")
		} else if homeDir != "" {
			stateDir = filepath.Join(homeDir, ".local", "state", "heap-sweeper")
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

	volumePath := strings.TrimSpace(opts.VolumePath)
	if volumePath == "" {
		if homeDir != "" {
			volumePath = homeDir
		} else {
			volumePath = "/"
		}
	}
	volumePath = filepath.Clean(volumePath)

	defaultRootsFn := opts.DefaultRootsFn
	if defaultRootsFn == nil {
		defaultRootsFn = scanner.DefaultMacRoots
	}

	revealFn := opts.RevealFn
	if revealFn == nil {
		revealFn = defaultRevealInFinder
	}

	return &App{
		emitter:        opts.Emitter,
		homeDir:        homeDir,
		stateDir:       stateDir,
		configPath:     configPath,
		volumePath:     volumePath,
		quarantine:     quarantine.NewManager(stateDir, homeDir),
		defaultRootsFn: defaultRootsFn,
		revealFn:       revealFn,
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

	budget := defaultInspectBudget
	if budgetSeconds > 0 {
		budget = time.Duration(budgetSeconds) * time.Second
	}
	timeout := defaultAreaTimeout
	if budget < timeout {
		timeout = budget
	}

	var minFileBytes int64
	if minFileMiB > 0 {
		minFileBytes = int64(minFileMiB) * 1024 * 1024
	}

	opts := scanner.Options{
		Budget:       budget,
		Timeout:      timeout,
		IncludeFiles: includeFiles,
		MinFileBytes: minFileBytes,
		HomeDir:      a.homeDir,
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

	opts := scanner.Options{
		Workers: 1,
		Timeout: budget,
		Budget:  budget,
		HomeDir: a.homeDir,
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

// ScanDumps loads config.conf and asynchronously searches for matching *.hprof heap dumps.
func (a *App) ScanDumps() error {
	cfg, err := config.Load(a.configPath, a.homeDir)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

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

func defaultRevealInFinder(path string) error {
	return exec.Command("open", "-R", path).Run()
}
