//go:build unix

package fsutil

import (
	"fmt"
	"math"
	"path/filepath"
	"syscall"
)

// GetDiskUsage returns on-demand filesystem capacity info for path.
func GetDiskUsage(path string) (DiskUsage, error) {
	cleaned := filepath.Clean(path)
	meta, err := StatMeta(cleaned)
	if err != nil {
		return DiskUsage{}, fmt.Errorf("stat %q: %w", cleaned, err)
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(cleaned, &st); err != nil {
		return DiskUsage{}, fmt.Errorf("statfs %q: %w", cleaned, err)
	}
	bsize := uint64(st.Bsize)
	total := uint64(st.Blocks) * bsize
	free := uint64(st.Bfree) * bsize
	avail := uint64(st.Bavail) * bsize
	var used uint64
	if total >= free {
		used = total - free
	}
	var pct float64
	if total > 0 {
		pct = math.Round((float64(used)/float64(total))*10000) / 100
	}
	return DiskUsage{
		Path:        cleaned,
		DevID:       meta.DevID,
		TotalBytes:  total,
		UsedBytes:   used,
		AvailBytes:  avail,
		UsedPercent: pct,
		WarningHigh: pct >= 90.0,
	}, nil
}
