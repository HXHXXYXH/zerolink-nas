//go:build windows

package fsutil

import (
	"fmt"
	"math"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	modKernel32          = syscall.NewLazyDLL("kernel32.dll")
	procGetDiskFreeSpace = modKernel32.NewProc("GetDiskFreeSpaceExW")
)

// GetDiskUsage returns on-demand filesystem capacity info for path on Windows.
func GetDiskUsage(path string) (DiskUsage, error) {
	cleaned := filepath.Clean(path)
	meta, err := StatMeta(cleaned)
	if err != nil {
		return DiskUsage{}, fmt.Errorf("stat %q: %w", cleaned, err)
	}
	p, err := syscall.UTF16PtrFromString(cleaned)
	if err != nil {
		return DiskUsage{}, err
	}
	var freeBytesAvail, totalBytes, totalFreeBytes uint64
	r1, _, callErr := procGetDiskFreeSpace.Call(
		uintptr(unsafe.Pointer(p)),
		uintptr(unsafe.Pointer(&freeBytesAvail)),
		uintptr(unsafe.Pointer(&totalBytes)),
		uintptr(unsafe.Pointer(&totalFreeBytes)),
	)
	if r1 == 0 {
		return DiskUsage{}, fmt.Errorf("GetDiskFreeSpaceExW %q: %w", cleaned, callErr)
	}
	var used uint64
	if totalBytes >= totalFreeBytes {
		used = totalBytes - totalFreeBytes
	}
	var pct float64
	if totalBytes > 0 {
		pct = math.Round((float64(used)/float64(totalBytes))*10000) / 100
	}
	return DiskUsage{
		Path:        cleaned,
		DevID:       meta.DevID,
		TotalBytes:  totalBytes,
		UsedBytes:   used,
		AvailBytes:  freeBytesAvail,
		UsedPercent: pct,
		WarningHigh: pct >= 90.0,
	}, nil
}
