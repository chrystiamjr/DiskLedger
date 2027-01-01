package scanner

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/envolvosystems/heap-sweeper/internal/config"
)

func TestFullScan_Depth0Depth1DumpsAndCancel(t *testing.T) {
	home := t.TempDir()
	cacheDir := filepath.Join(home, "Library", "Caches")
	childDir := filepath.Join(cacheDir, "app-cache")
	if err := os.MkdirAll(childDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(childDir, "blob.dat"), make([]byte, 4096), 0o644); err != nil {
		t.Fatal(err)
	}
	dumpPath := filepath.Join(home, "java_error_in_idea_1.hprof")
	if err := os.WriteFile(dumpPath, make([]byte, 2*1024*1024), 0o644); err != nil {
		t.Fatal(err)
	}

	s := config.DefaultSettings(home)
	s.OverviewDepth = 0
	s.Presets.HprofDumps = true
	s.DumpScanFolders = []string{home}
	s.DumpMinSizeMB = 1
	s.DumpMinAgeDays = 0

	opts := Options{
		Budget:      10 * time.Second,
		Timeout:     5 * time.Second,
		MaxChildren: 20,
		HomeDir:     home,
	}

	var phases []string
	res, err := FullScan(context.Background(), s, []string{cacheDir}, opts, nil, nil, func(p ProgressEvent) {
		phases = append(phases, p.Phase)
	})
	if err != nil {
		t.Fatalf("FullScan depth 0 failed: %v", err)
	}
	if len(res.Overview) != 1 || len(res.Dumps) != 1 {
		t.Fatalf("expected 1 overview + 1 dump, got overview=%d dumps=%d", len(res.Overview), len(res.Dumps))
	}
	if len(phases) == 0 || phases[len(phases)-1] != "done" {
		t.Fatalf("expected final phase 'done', got %v", phases)
	}

	// Depth 1 inspects immediate children of each root.
	s.OverviewDepth = 1
	s.Presets.HprofDumps = false
	resDepth1, err := FullScan(context.Background(), s, []string{cacheDir}, opts, nil, nil, nil)
	if err != nil {
		t.Fatalf("FullScan depth 1 failed: %v", err)
	}
	if len(resDepth1.Overview) == 0 || resDepth1.Overview[0].Path != childDir {
		t.Fatalf("expected depth-1 child %q, got %+v", childDir, resDepth1.Overview)
	}

	// Pre-cancelled context returns context.Canceled cleanly.
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := FullScan(cancelCtx, s, []string{cacheDir}, opts, nil, nil, nil); err != context.Canceled {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}
