package report

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

// DiffStatus describes how a single scanned path changed between two snapshots.
type DiffStatus string

const (
	DiffStatusGrew       DiffStatus = "grew"
	DiffStatusShrank     DiffStatus = "shrank"
	DiffStatusAdded      DiffStatus = "added"
	DiffStatusRemoved    DiffStatus = "removed"
	DiffStatusUnchanged  DiffStatus = "unchanged"
	DiffStatusUnmeasured DiffStatus = "unmeasured"
)

// DiffItem captures the before/after allocated size comparison for one redacted path.
type DiffItem struct {
	Path         string     `json:"path"`
	Kind         string     `json:"kind"`
	Category     string     `json:"category"`
	Source       string     `json:"source"` // "overview" | "dumps"
	Status       DiffStatus `json:"status"`
	BeforeBytes  *int64     `json:"beforeBytes"`
	AfterBytes   *int64     `json:"afterBytes"`
	DeltaBytes   int64      `json:"deltaBytes"`
	BeforeStatus string     `json:"beforeStatus,omitempty"`
	AfterStatus  string     `json:"afterStatus,omitempty"`
}

// ScanDiff summarizes space changes between two schemaVersion "1" scan snapshots.
type ScanDiff struct {
	Before               HistoryEntry `json:"before"`
	After                HistoryEntry `json:"after"`
	VolumeAvailableDelta int64        `json:"volumeAvailableDelta"`
	VolumeUsedDelta      int64        `json:"volumeUsedDelta"`
	MeasuredDelta        int64        `json:"measuredDelta"`
	QuarantineBytesDelta int64        `json:"quarantineBytesDelta"`
	QuarantineCountDelta int          `json:"quarantineCountDelta"`
	GrewCount            int          `json:"grewCount"`
	ShrankCount          int          `json:"shrankCount"`
	AddedCount           int          `json:"addedCount"`
	RemovedCount         int          `json:"removedCount"`
	UnchangedCount       int          `json:"unchangedCount"`
	UnmeasuredCount      int          `json:"unmeasuredCount"`
	Items                []DiffItem   `json:"items"`
}

type indexedObservation struct {
	item   ObservationItem
	source string
}

// CompareDocuments computes a deterministic Before-vs-After diff from two schemaVersion "1" Documents.
func CompareDocuments(beforeID string, before Document, afterID string, after Document) (ScanDiff, error) {
	if before.SchemaVersion != SchemaVersion {
		return ScanDiff{}, fmt.Errorf("before snapshot has unsupported schemaVersion %q", before.SchemaVersion)
	}
	if after.SchemaVersion != SchemaVersion {
		return ScanDiff{}, fmt.Errorf("after snapshot has unsupported schemaVersion %q", after.SchemaVersion)
	}

	beforeMap := indexDocumentItems(before)
	afterMap := indexDocumentItems(after)

	allPaths := make(map[string]struct{}, len(beforeMap)+len(afterMap))
	for p := range beforeMap {
		allPaths[p] = struct{}{}
	}
	for p := range afterMap {
		allPaths[p] = struct{}{}
	}

	diff := ScanDiff{
		Before:               SummarizeDocument(beforeID, before),
		After:                SummarizeDocument(afterID, after),
		VolumeAvailableDelta: signedUint64Diff(after.Volume.AvailableBytes, before.Volume.AvailableBytes),
		VolumeUsedDelta:      signedUint64Diff(after.Volume.UsedBytes, before.Volume.UsedBytes),
		QuarantineBytesDelta: after.Quarantine.Bytes - before.Quarantine.Bytes,
		QuarantineCountDelta: after.Quarantine.Count - before.Quarantine.Count,
		Items:                make([]DiffItem, 0, len(allPaths)),
	}

	for path := range allPaths {
		bEntry, inBefore := beforeMap[path]
		aEntry, inAfter := afterMap[path]

		var item DiffItem
		switch {
		case inBefore && inAfter:
			item = DiffItem{
				Path:         path,
				Kind:         pickNonEmpty(aEntry.item.Kind, bEntry.item.Kind),
				Category:     pickNonEmpty(aEntry.item.Category, bEntry.item.Category),
				Source:       aEntry.source,
				BeforeBytes:  cloneInt64Ptr(bEntry.item.AllocatedBytes),
				AfterBytes:   cloneInt64Ptr(aEntry.item.AllocatedBytes),
				BeforeStatus: bEntry.item.Status,
				AfterStatus:  aEntry.item.Status,
			}
			if bEntry.item.AllocatedBytes == nil || aEntry.item.AllocatedBytes == nil {
				item.Status = DiffStatusUnmeasured
				diff.UnmeasuredCount++
			} else {
				delta := *aEntry.item.AllocatedBytes - *bEntry.item.AllocatedBytes
				item.DeltaBytes = delta
				diff.MeasuredDelta += delta
				switch {
				case delta > 0:
					item.Status = DiffStatusGrew
					diff.GrewCount++
				case delta < 0:
					item.Status = DiffStatusShrank
					diff.ShrankCount++
				default:
					item.Status = DiffStatusUnchanged
					diff.UnchangedCount++
				}
			}

		case inAfter:
			item = DiffItem{
				Path:        path,
				Kind:        aEntry.item.Kind,
				Category:    aEntry.item.Category,
				Source:      aEntry.source,
				AfterBytes:  cloneInt64Ptr(aEntry.item.AllocatedBytes),
				AfterStatus: aEntry.item.Status,
			}
			if aEntry.item.AllocatedBytes == nil {
				item.Status = DiffStatusUnmeasured
				diff.UnmeasuredCount++
			} else {
				item.Status = DiffStatusAdded
				item.DeltaBytes = *aEntry.item.AllocatedBytes
				diff.MeasuredDelta += item.DeltaBytes
				diff.AddedCount++
			}

		default: // inBefore only
			item = DiffItem{
				Path:         path,
				Kind:         bEntry.item.Kind,
				Category:     bEntry.item.Category,
				Source:       bEntry.source,
				BeforeBytes:  cloneInt64Ptr(bEntry.item.AllocatedBytes),
				BeforeStatus: bEntry.item.Status,
			}
			if bEntry.item.AllocatedBytes == nil {
				item.Status = DiffStatusUnmeasured
				diff.UnmeasuredCount++
			} else {
				item.Status = DiffStatusRemoved
				item.DeltaBytes = -(*bEntry.item.AllocatedBytes)
				diff.MeasuredDelta += item.DeltaBytes
				diff.RemovedCount++
			}
		}

		diff.Items = append(diff.Items, item)
	}

	slices.SortFunc(diff.Items, compareDiffItems)
	return diff, nil
}

func indexDocumentItems(doc Document) map[string]indexedObservation {
	out := make(map[string]indexedObservation, len(doc.Overview)+len(doc.Dumps))
	insert := func(items []ObservationItem, source string) {
		for _, item := range items {
			if item.Path == "" {
				continue
			}
			existing, ok := out[item.Path]
			if !ok || (existing.item.AllocatedBytes == nil && item.AllocatedBytes != nil) {
				out[item.Path] = indexedObservation{item: item, source: source}
			}
		}
	}
	insert(doc.Overview, "overview")
	insert(doc.Dumps, "dumps")
	return out
}

func compareDiffItems(a, b DiffItem) int {
	rankDiff := cmp.Compare(diffStatusRank(a.Status), diffStatusRank(b.Status))
	if rankDiff != 0 {
		return rankDiff
	}
	absA := absInt64(a.DeltaBytes)
	absB := absInt64(b.DeltaBytes)
	if c := cmp.Compare(absB, absA); c != 0 {
		return c
	}
	knownA := maxKnownBytes(a)
	knownB := maxKnownBytes(b)
	if c := cmp.Compare(knownB, knownA); c != 0 {
		return c
	}
	return cmp.Compare(a.Path, b.Path)
}

func diffStatusRank(status DiffStatus) int {
	switch status {
	case DiffStatusShrank, DiffStatusRemoved, DiffStatusGrew, DiffStatusAdded:
		return 0
	case DiffStatusUnchanged:
		return 1
	default:
		return 2
	}
}

func maxKnownBytes(item DiffItem) int64 {
	var best int64 = -1
	if item.AfterBytes != nil && *item.AfterBytes > best {
		best = *item.AfterBytes
	}
	if item.BeforeBytes != nil && *item.BeforeBytes > best {
		best = *item.BeforeBytes
	}
	return best
}

func absInt64(v int64) uint64 {
	if v < 0 {
		return uint64(-(v + 1)) + 1
	}
	return uint64(v)
}

func signedUint64Diff(after, before uint64) int64 {
	if after >= before {
		d := after - before
		if d > math.MaxInt64 {
			return math.MaxInt64
		}
		return int64(d)
	}
	d := before - after
	if d > math.MaxInt64 {
		return math.MinInt64
	}
	return -int64(d)
}

func pickNonEmpty(primary, fallback string) string {
	if primary != "" {
		return primary
	}
	return fallback
}
