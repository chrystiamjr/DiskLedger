//go:build darwin && cgo

package scanner

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestBulkWalkerParityWithLstat(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	const fileSize = 256 * 1024

	// Regular file
	fileA := filepath.Join(root, "alpha.bin")
	if err := os.WriteFile(fileA, makeNonZeroBytes(fileSize), 0o600); err != nil {
		t.Fatalf("write alpha.bin: %v", err)
	}

	// Hard link to alpha.bin
	fileLink := filepath.Join(root, "alpha-hardlink.bin")
	if err := os.Link(fileA, fileLink); err != nil {
		t.Fatalf("link alpha: %v", err)
	}

	// Sparse file (4 MiB logical, small allocated)
	sparsePath := filepath.Join(root, "sparse.raw")
	sf, err := os.Create(sparsePath)
	if err != nil {
		t.Fatalf("create sparse: %v", err)
	}
	if err := sf.Truncate(4 * 1024 * 1024); err != nil {
		_ = sf.Close()
		t.Fatalf("truncate sparse: %v", err)
	}
	_ = sf.Close()

	// Nested directory with files
	subDir := filepath.Join(root, "nested", "deeper")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("mkdir nested: %v", err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "leaf.bin"), makeNonZeroBytes(128*1024), 0o600); err != nil {
		t.Fatalf("write leaf.bin: %v", err)
	}

	// Empty directory
	emptyDir := filepath.Join(root, "empty")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatalf("mkdir empty: %v", err)
	}

	// Symlink (must never be followed)
	if err := os.Symlink(fileA, filepath.Join(root, "link-to-alpha")); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	ctx := context.Background()

	// Verify readDir actually used getattrlistbulk(2) without fallback.
	entries, usedBulk, err := (bulkWalker{}).readDir(ctx, root, make([]byte, bulkReadBufSize))
	if err != nil {
		t.Fatalf("bulkWalker.readDir failed: %v", err)
	}
	if !usedBulk {
		t.Fatalf("bulkWalker.readDir fell back to lstat on macOS local TempDir")
	}
	if len(entries) != 6 {
		t.Fatalf("bulkWalker.readDir returned %d entries, want 6", len(entries))
	}

	// Verify statPath parity for every top-level entry.
	for _, entry := range entries {
		p := filepath.Join(root, entry.name)
		lstatMeta, err := (lstatWalker{}).statPath(p)
		if err != nil {
			t.Fatalf("lstatWalker.statPath(%q): %v", p, err)
		}
		bulkMeta, err := (bulkWalker{}).statPath(p)
		if err != nil {
			t.Fatalf("bulkWalker.statPath(%q): %v", p, err)
		}
		for label, got := range map[string]fileStat{"readDir": entry.stat, "statPath": bulkMeta} {
			if got.kind != lstatMeta.kind {
				t.Errorf("%s %s kind = %q, want %q", entry.name, label, got.kind, lstatMeta.kind)
			}
			if got.dev != lstatMeta.dev {
				t.Errorf("%s %s dev = %d, want %d", entry.name, label, got.dev, lstatMeta.dev)
			}
			if got.ino != lstatMeta.ino {
				t.Errorf("%s %s ino = %d, want %d", entry.name, label, got.ino, lstatMeta.ino)
			}
			if got.kind == "file" {
				if got.allocatedBytes != lstatMeta.allocatedBytes {
					t.Errorf("%s %s allocatedBytes = %d, want %d", entry.name, label, got.allocatedBytes, lstatMeta.allocatedBytes)
				}
				if got.logicalBytes != lstatMeta.logicalBytes {
					t.Errorf("%s %s logicalBytes = %d, want %d", entry.name, label, got.logicalBytes, lstatMeta.logicalBytes)
				}
				if got.hardLinks != lstatMeta.hardLinks {
					t.Errorf("%s %s hardLinks = %d, want %d", entry.name, label, got.hardLinks, lstatMeta.hardLinks)
				}
				if got.modTimeUnix != lstatMeta.modTimeUnix {
					t.Errorf("%s %s modTimeUnix = %d, want %d", entry.name, label, got.modTimeUnix, lstatMeta.modTimeUnix)
				}
			}
		}
	}

	// Side-by-side measureDir parity.
	resLstat := measureDirWithWalker(ctx, ctx, ctx, root, nil, lstatWalker{})
	resBulk := measureDirWithWalker(ctx, ctx, ctx, root, nil, bulkWalker{})

	if resBulk.status != resLstat.status {
		t.Fatalf("measureDir status bulk=%q lstat=%q", resBulk.status, resLstat.status)
	}
	if resBulk.allocatedBytes == nil || resLstat.allocatedBytes == nil {
		t.Fatalf("measureDir allocatedBytes nil: bulk=%v lstat=%v", resBulk.allocatedBytes, resLstat.allocatedBytes)
	}
	if *resBulk.allocatedBytes != *resLstat.allocatedBytes {
		t.Errorf("measureDir allocatedBytes bulk=%d lstat=%d", *resBulk.allocatedBytes, *resLstat.allocatedBytes)
	}
	if resBulk.logicalBytes == nil || resLstat.logicalBytes == nil {
		t.Fatalf("measureDir logicalBytes nil: bulk=%v lstat=%v", resBulk.logicalBytes, resLstat.logicalBytes)
	}
	if *resBulk.logicalBytes != *resLstat.logicalBytes {
		t.Errorf("measureDir logicalBytes bulk=%d lstat=%d", *resBulk.logicalBytes, *resLstat.logicalBytes)
	}
	if *resBulk.logicalBytes <= *resBulk.allocatedBytes {
		t.Errorf("expected sparse dir logicalBytes (%d) > allocatedBytes (%d)", *resBulk.logicalBytes, *resBulk.allocatedBytes)
	}
	if resLstat.privateBytes != nil {
		t.Errorf("lstatWalker unexpectedly reported privateBytes=%d", *resLstat.privateBytes)
	}
	if resBulk.privateBytes == nil {
		t.Fatalf("bulkWalker did not report privateBytes on APFS TempDir")
	}
	if *resBulk.privateBytes <= 0 || *resBulk.privateBytes > *resBulk.allocatedBytes {
		t.Errorf("bulkWalker privateBytes=%d outside (0, %d]", *resBulk.privateBytes, *resBulk.allocatedBytes)
	}

	// Empty directory on APFS reports 0 allocated and 0 private.
	emptyRes := measureDirWithWalker(ctx, ctx, ctx, emptyDir, nil, bulkWalker{})
	if emptyRes.allocatedBytes == nil || *emptyRes.allocatedBytes != 0 {
		t.Errorf("empty dir allocatedBytes = %v, want 0", emptyRes.allocatedBytes)
	}
	if emptyRes.privateBytes == nil || *emptyRes.privateBytes != 0 {
		t.Errorf("empty dir privateBytes = %v, want 0", emptyRes.privateBytes)
	}
}

func TestAPFSClonePrivateSizeDiscounted(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	origDir := filepath.Join(root, "orig")
	cloneDir := filepath.Join(root, "clone")
	if err := os.MkdirAll(origDir, 0o755); err != nil {
		t.Fatalf("mkdir orig: %v", err)
	}
	if err := os.MkdirAll(cloneDir, 0o755); err != nil {
		t.Fatalf("mkdir clone: %v", err)
	}

	const payloadSize = 512 * 1024
	origPath := filepath.Join(origDir, "data.bin")
	if err := os.WriteFile(origPath, makeNonZeroBytes(payloadSize), 0o600); err != nil {
		t.Fatalf("write data.bin: %v", err)
	}

	// Before cloning, file is exclusive (privateBytes == allocatedBytes).
	beforeStat, err := (bulkWalker{}).statPath(origPath)
	if err != nil {
		t.Fatalf("statPath before clone: %v", err)
	}
	if !beforeStat.hasPrivateBytes {
		t.Skip("filesystem does not report ATTR_CMNEXT_PRIVATESIZE (non-APFS)")
	}
	if beforeStat.allocatedBytes < payloadSize {
		t.Fatalf("before clone allocatedBytes = %d, want >= %d", beforeStat.allocatedBytes, payloadSize)
	}
	if beforeStat.privateBytes != beforeStat.allocatedBytes {
		t.Errorf("uncloned file privateBytes = %d, want == allocatedBytes (%d)", beforeStat.privateBytes, beforeStat.allocatedBytes)
	}

	// Create a true APFS copy-on-write clone via cp -c.
	clonePath := filepath.Join(cloneDir, "data-clone.bin")
	if out, err := exec.Command("cp", "-c", origPath, clonePath).CombinedOutput(); err != nil {
		t.Skipf("cp -c (APFS clonefile) unsupported on TempDir volume: %v (%s)", err, string(out))
	}

	// Both files now share their blocks: allocatedBytes stays >= 512 KiB, privateBytes drops to 0.
	ctx := context.Background()
	obsList, err := InspectRoot(ctx, cloneDir, Options{HomeDir: root, Timeout: 5 * time.Second, Budget: 10 * time.Second}, nil, nil)
	if err != nil {
		t.Fatalf("InspectRoot(cloneDir): %v", err)
	}
	if len(obsList) != 1 {
		t.Fatalf("InspectRoot(cloneDir) count = %d, want 1", len(obsList))
	}
	cloneObs := obsList[0]
	if cloneObs.AllocatedBytes == nil || *cloneObs.AllocatedBytes < payloadSize {
		t.Fatalf("cloned file allocatedBytes = %v, want >= %d", cloneObs.AllocatedBytes, payloadSize)
	}
	if cloneObs.PrivateBytes == nil {
		t.Fatalf("cloned file privateBytes is nil, want 0")
	}
	if *cloneObs.PrivateBytes >= *cloneObs.AllocatedBytes {
		t.Errorf("cloned file privateBytes (%d) should be < allocatedBytes (%d)", *cloneObs.PrivateBytes, *cloneObs.AllocatedBytes)
	}
	if *cloneObs.PrivateBytes != 0 {
		t.Errorf("100%% cloned file privateBytes = %d, want 0", *cloneObs.PrivateBytes)
	}

	// Directory measurement over cloneDir should also report allocated >= 512 KiB and private == 0.
	dirRes := measureDirWithWalker(ctx, ctx, ctx, cloneDir, nil, bulkWalker{})
	if dirRes.allocatedBytes == nil || *dirRes.allocatedBytes < payloadSize {
		t.Fatalf("cloneDir allocatedBytes = %v, want >= %d", dirRes.allocatedBytes, payloadSize)
	}
	if dirRes.privateBytes == nil || *dirRes.privateBytes != 0 {
		t.Errorf("cloneDir privateBytes = %v, want 0", dirRes.privateBytes)
	}
}

func makeNonZeroBytes(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte((i % 251) + 1)
	}
	return b
}

func buildBenchmarkTree(b *testing.B, dirs, filesPerDir int) string {
	b.Helper()
	root := b.TempDir()
	payload := []byte("diskledger-benchmark-payload-block\n")
	for d := 0; d < dirs; d++ {
		dirPath := filepath.Join(root, fmt.Sprintf("dir-%03d", d))
		if err := os.MkdirAll(dirPath, 0o755); err != nil {
			b.Fatalf("mkdir %s: %v", dirPath, err)
		}
		for f := 0; f < filesPerDir; f++ {
			filePath := filepath.Join(dirPath, fmt.Sprintf("file-%03d.dat", f))
			if err := os.WriteFile(filePath, payload, 0o600); err != nil {
				b.Fatalf("write %s: %v", filePath, err)
			}
		}
	}
	return root
}

func BenchmarkMeasureDir_Lstat(b *testing.B) {
	root := buildBenchmarkTree(b, 25, 80) // 2,000 files across 25 directories
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res := measureDirWithWalker(ctx, ctx, ctx, root, nil, lstatWalker{})
		if res.status != StatusComplete {
			b.Fatalf("unexpected status: %s", res.status)
		}
	}
}

func BenchmarkMeasureDir_Bulk(b *testing.B) {
	root := buildBenchmarkTree(b, 25, 80) // 2,000 files across 25 directories
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res := measureDirWithWalker(ctx, ctx, ctx, root, nil, bulkWalker{})
		if res.status != StatusComplete {
			b.Fatalf("unexpected status: %s", res.status)
		}
	}
}
