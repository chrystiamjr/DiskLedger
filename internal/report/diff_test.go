package report

import (
	"math"
	"testing"
)

func TestCompareDocuments_ComputesDeltasStatusesAndSorting(t *testing.T) {
	before := Document{
		SchemaVersion: SchemaVersion,
		GeneratedAt:   "2026-12-29T14:00:00Z",
		Volume: VolumeSection{
			Path:           "~",
			TotalBytes:     500 * 1024,
			UsedBytes:      420 * 1024,
			AvailableBytes: 80 * 1024,
		},
		Quarantine: QuarantineSection{Count: 0, Bytes: 0},
		Overview: []ObservationItem{
			{
				Path:           "~/Library/Developer/CoreSimulator",
				Kind:           "dir",
				Category:       "simulators",
				Status:         "complete",
				AllocatedBytes: int64Ptr(20000),
			},
			{
				Path:           "~/.cache/huggingface",
				Kind:           "dir",
				Category:       "ai_models",
				Status:         "complete",
				AllocatedBytes: int64Ptr(10000),
			},
			{
				Path:           "~/Library/Caches/stable",
				Kind:           "dir",
				Category:       "cache_location",
				Status:         "complete",
				AllocatedBytes: int64Ptr(5000),
			},
			{
				Path:           "~/Library/Mail",
				Kind:           "dir",
				Category:       "personal_files",
				Status:         "complete",
				AllocatedBytes: int64Ptr(4000),
			},
			{
				Path:           "~/Library/GoneUnmeasured",
				Kind:           "dir",
				Category:       "unknown",
				Status:         "timeout",
				AllocatedBytes: nil,
			},
		},
		Dumps: []ObservationItem{
			{
				Path:           "~/Desktop/old.hprof",
				Kind:           "file",
				Category:       "possible_dump",
				Status:         "complete",
				AllocatedBytes: int64Ptr(3000),
			},
		},
	}

	after := Document{
		SchemaVersion: SchemaVersion,
		GeneratedAt:   "2026-12-29T14:30:00Z",
		Volume: VolumeSection{
			Path:           "~",
			TotalBytes:     500 * 1024,
			UsedBytes:      407 * 1024,
			AvailableBytes: 93 * 1024,
		},
		Quarantine: QuarantineSection{Count: 1, Bytes: 3000},
		Overview: []ObservationItem{
			{
				Path:           "~/Library/Developer/CoreSimulator",
				Kind:           "dir",
				Category:       "simulators",
				Status:         "complete",
				AllocatedBytes: int64Ptr(8000), // shrank by -12000
			},
			{
				Path:           "~/.cache/huggingface",
				Kind:           "dir",
				Category:       "ai_models",
				Status:         "complete",
				AllocatedBytes: int64Ptr(12500), // grew by +2500
			},
			{
				Path:           "~/Library/Caches/stable",
				Kind:           "dir",
				Category:       "cache_location",
				Status:         "complete",
				AllocatedBytes: int64Ptr(5000), // unchanged
			},
			{
				Path:           "~/Library/Mail",
				Kind:           "dir",
				Category:       "personal_files",
				Status:         "permission_denied",
				AllocatedBytes: nil, // unmeasured on after
			},
			{
				Path:           "~/Library/Caches/new-build",
				Kind:           "dir",
				Category:       "cache_location",
				Status:         "complete",
				AllocatedBytes: int64Ptr(1500), // added +1500
			},
			{
				Path:           "~/Library/NewUnmeasured",
				Kind:           "dir",
				Category:       "unknown",
				Status:         "timeout",
				AllocatedBytes: nil, // unmeasured added
			},
		},
	}

	diff, err := CompareDocuments("before-1", before, "after-2", after)
	if err != nil {
		t.Fatalf("CompareDocuments failed: %v", err)
	}

	if diff.VolumeAvailableDelta != 13*1024 {
		t.Fatalf("VolumeAvailableDelta = %d, want %d", diff.VolumeAvailableDelta, 13*1024)
	}
	if diff.VolumeUsedDelta != -13*1024 {
		t.Fatalf("VolumeUsedDelta = %d, want %d", diff.VolumeUsedDelta, -13*1024)
	}
	if diff.QuarantineCountDelta != 1 || diff.QuarantineBytesDelta != 3000 {
		t.Fatalf("unexpected quarantine deltas: count=%d bytes=%d", diff.QuarantineCountDelta, diff.QuarantineBytesDelta)
	}
	// MeasuredDelta = -12000 (CoreSimulator) - 3000 (old.hprof removed) + 2500 (hf) + 1500 (new-build) = -11000
	// Notice ~/Library/Mail (unmeasured) did NOT distort MeasuredDelta!
	if diff.MeasuredDelta != -11000 {
		t.Fatalf("MeasuredDelta = %d, want -11000", diff.MeasuredDelta)
	}
	if diff.ShrankCount != 1 || diff.RemovedCount != 1 || diff.GrewCount != 1 || diff.AddedCount != 1 || diff.UnchangedCount != 1 || diff.UnmeasuredCount != 3 {
		t.Fatalf("unexpected counts: %+v", diff)
	}

	// Verify deterministic ordering: biggest abs(delta) first, then unchanged, then unmeasured.
	wantOrder := []struct {
		path   string
		status DiffStatus
		delta  int64
	}{
		{"~/Library/Developer/CoreSimulator", DiffStatusShrank, -12000},
		{"~/Desktop/old.hprof", DiffStatusRemoved, -3000},
		{"~/.cache/huggingface", DiffStatusGrew, 2500},
		{"~/Library/Caches/new-build", DiffStatusAdded, 1500},
		{"~/Library/Caches/stable", DiffStatusUnchanged, 0},
		{"~/Library/Mail", DiffStatusUnmeasured, 0},
		{"~/Library/GoneUnmeasured", DiffStatusUnmeasured, 0},
		{"~/Library/NewUnmeasured", DiffStatusUnmeasured, 0},
	}
	if len(diff.Items) != len(wantOrder) {
		t.Fatalf("got %d items, want %d", len(diff.Items), len(wantOrder))
	}
	for i, w := range wantOrder {
		got := diff.Items[i]
		if got.Path != w.path || got.Status != w.status || got.DeltaBytes != w.delta {
			t.Fatalf("Items[%d] = (%q, %s, %d), want (%q, %s, %d)",
				i, got.Path, got.Status, got.DeltaBytes, w.path, w.status, w.delta)
		}
	}
}

func TestCompareDocuments_RejectsUnsupportedSchema(t *testing.T) {
	valid := sampleDoc("2026-12-29T10:00:00Z", 100, 100)
	invalid := valid
	invalid.SchemaVersion = "2"

	if _, err := CompareDocuments("a", invalid, "b", valid); err == nil {
		t.Fatalf("expected error for unsupported before schemaVersion")
	}
	if _, err := CompareDocuments("a", valid, "b", invalid); err == nil {
		t.Fatalf("expected error for unsupported after schemaVersion")
	}
}

func TestDiffMathHelpers(t *testing.T) {
	if got := signedUint64Diff(math.MaxUint64, 0); got != math.MaxInt64 {
		t.Fatalf("expected clamp to MaxInt64, got %d", got)
	}
	if got := signedUint64Diff(0, math.MaxUint64); got != math.MinInt64 {
		t.Fatalf("expected clamp to MinInt64, got %d", got)
	}
	if got := absInt64(math.MinInt64); got != uint64(math.MaxInt64)+1 {
		t.Fatalf("unexpected absInt64(MinInt64) = %d", got)
	}
	if got := pickNonEmpty("", "fallback"); got != "fallback" {
		t.Fatalf("pickNonEmpty fallback failed: %q", got)
	}
}
