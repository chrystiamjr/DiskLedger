package scanner

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/envolvosystems/heap-sweeper/internal/config"
)

// FullScanResult holds the collected overview and dump observations produced by FullScan.
type FullScanResult struct {
	Overview []Observation
	Dumps    []Observation
}

// FullScan executes the complete read-only storage scan configured by settings:
// Phase 1 measures selected roots at depth 0 (Overview) or depth 1 (per-root budget-sliced InspectRoot);
// Phase 2 scans configured folders for JVM .hprof dumps when enabled.
func FullScan(
	ctx context.Context,
	settings config.Settings,
	roots []string,
	opts Options,
	excludedDumpPaths []string,
	onObs func(Observation),
	onProgress func(ProgressEvent),
) (FullScanResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	opts = normalizeOptions(opts)

	includeDumps := settings.Presets.HprofDumps
	overviewWeight := 100
	if len(roots) == 0 {
		overviewWeight = 0
	} else if includeDumps {
		overviewWeight = 80
	}

	start := time.Now()
	budgetCtx, cancelBudget := context.WithTimeout(ctx, opts.Budget)
	defer cancelBudget()
	deadline, _ := budgetCtx.Deadline()

	emitProg := func(p ProgressEvent) {
		if onProgress != nil {
			onProgress(p)
		}
	}

	var (
		obsMu       sync.Mutex
		overviewObs []Observation
		dumpObs     []Observation
	)

	if len(roots) > 0 {
		emitProg(ProgressEvent{
			Completed:   0,
			Total:       len(roots),
			CurrentPath: "",
			ElapsedMs:   0,
			Phase:       "overview",
			Percent:     2,
		})

		emitOverviewObs := func(obs Observation) {
			obs.Source = "overview"
			obsMu.Lock()
			overviewObs = append(overviewObs, obs)
			obsMu.Unlock()
			if onObs != nil {
				onObs(obs)
			}
		}

		if settings.OverviewDepth == 1 {
			for idx, root := range roots {
				if ctx.Err() != nil {
					return FullScanResult{Overview: overviewObs}, ctx.Err()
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
				emitProg(ProgressEvent{
					Completed:   idx,
					Total:       len(roots),
					CurrentPath: root,
					ElapsedMs:   time.Since(start).Milliseconds(),
					Phase:       "overview",
					Percent:     max(2, (idx*overviewWeight)/len(roots)),
				})
				_, err := InspectRoot(budgetCtx, root, rootOpts, emitOverviewObs, nil)
				if err != nil && errors.Is(ctx.Err(), context.Canceled) {
					return FullScanResult{Overview: overviewObs}, ctx.Err()
				}
				if ctx.Err() == nil {
					pct := ((idx + 1) * overviewWeight) / len(roots)
					emitProg(ProgressEvent{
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
			_, err := Overview(budgetCtx, roots, opts, emitOverviewObs, func(p ProgressEvent) {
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
			if err != nil && errors.Is(ctx.Err(), context.Canceled) {
				return FullScanResult{Overview: overviewObs}, ctx.Err()
			}
		}
	}

	if includeDumps && ctx.Err() == nil && budgetCtx.Err() == nil {
		dumpsStartPct := max(2, overviewWeight)
		emitProg(ProgressEvent{
			Completed:   0,
			Total:       0,
			CurrentPath: "",
			ElapsedMs:   time.Since(start).Milliseconds(),
			Phase:       "dumps",
			Percent:     dumpsStartPct,
		})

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
					ratio := float64(elapsed) / float64(opts.Budget)
					if ratio > 0.95 {
						ratio = 0.95
					}
					pct := dumpsStartPct + int(ratio*float64(span))
					if pct > 99 {
						pct = 99
					}
					n := int(foundDumps.Load())
					emitProg(ProgressEvent{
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

		var err error
		dumpObs, err = ScanDumps(budgetCtx, settings.ToDumpConfig(), opts.HomeDir, func(item Observation) {
			n := int(foundDumps.Add(1))
			item.Source = "dumps"
			if onObs != nil {
				onObs(item)
			}
			pct := min(99, dumpsStartPct+min(19, n*2))
			emitProg(ProgressEvent{
				Completed:   n,
				Total:       n,
				CurrentPath: item.Path,
				ElapsedMs:   time.Since(start).Milliseconds(),
				Phase:       "dumps",
				Percent:     pct,
			})
		}, excludedDumpPaths...)
		close(tickerStop)
		<-tickerDone
		if err != nil && errors.Is(ctx.Err(), context.Canceled) {
			return FullScanResult{Overview: overviewObs, Dumps: dumpObs}, ctx.Err()
		}
	}

	if ctx.Err() == nil {
		emitProg(ProgressEvent{
			Completed:   len(roots),
			Total:       len(roots),
			CurrentPath: "",
			ElapsedMs:   time.Since(start).Milliseconds(),
			Phase:       "done",
			Percent:     100,
		})
	}

	return FullScanResult{Overview: overviewObs, Dumps: dumpObs}, ctx.Err()
}
