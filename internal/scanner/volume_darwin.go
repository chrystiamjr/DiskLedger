package scanner

import (
	"fmt"
	"path/filepath"
	"syscall"
)

// VolumeSnapshot returns capacity statistics for the volume containing path.
func VolumeSnapshot(path string) (VolumeInfo, error) {
	clean := filepath.Clean(path)
	var st syscall.Statfs_t
	if err := syscall.Statfs(clean, &st); err != nil {
		return VolumeInfo{}, fmt.Errorf("statfs %q: %w", clean, err)
	}
	if st.Bsize <= 0 {
		return VolumeInfo{}, fmt.Errorf("statfs %q: invalid block size %d", clean, st.Bsize)
	}

	bsize := uint64(st.Bsize)
	total := st.Blocks * bsize
	available := st.Bavail * bsize
	free := st.Bfree * bsize
	var used uint64
	if total > free {
		used = total - free
	}

	return VolumeInfo{
		Path:           clean,
		TotalBytes:     total,
		UsedBytes:      used,
		AvailableBytes: available,
	}, nil
}
