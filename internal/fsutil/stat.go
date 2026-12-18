package fsutil

import (
	"os"
	"time"
)

// FileMeta holds cross-platform inode, device, and link-count metadata.
// On Linux/Unix, values come directly from syscall.Stat_t (st_dev, st_ino, st_nlink).
// On Windows (NTFS), values come from GetFileInformationByHandle
// (VolumeSerialNumber, FileIndex, NumberOfLinks).
type FileMeta struct {
	Path      string      `json:"path"`
	Name      string      `json:"name"`
	Size      int64       `json:"size"`
	IsDir     bool        `json:"is_dir"`
	IsSymlink bool        `json:"is_symlink"`
	Mode      os.FileMode `json:"mode"`
	ModTime   time.Time   `json:"mod_time"`
	DevID     uint64      `json:"dev_id"`
	Inode     uint64      `json:"inode"`
	Nlink     uint64      `json:"nlink"`
}

// DiskUsage reports on-demand storage capacity statistics for a path's filesystem.
type DiskUsage struct {
	Path        string  `json:"path"`
	DevID       uint64  `json:"dev_id"`
	TotalBytes  uint64  `json:"total_bytes"`
	UsedBytes   uint64  `json:"used_bytes"`
	AvailBytes  uint64  `json:"avail_bytes"`
	UsedPercent float64 `json:"used_percent"`
	WarningHigh bool    `json:"warning_high"` // true when UsedPercent >= 90%
}

// StatProvider abstracts filesystem metadata queries so engines can be unit-tested
// with simulated cross-device (st_dev mismatch) scenarios on single-disk dev hosts.
type StatProvider interface {
	LstatMeta(path string) (FileMeta, error)
	StatMeta(path string) (FileMeta, error)
}

// OSStatProvider uses the real operating system filesystem calls.
type OSStatProvider struct{}

func (OSStatProvider) LstatMeta(path string) (FileMeta, error) {
	return LstatMeta(path)
}

func (OSStatProvider) StatMeta(path string) (FileMeta, error) {
	return StatMeta(path)
}
