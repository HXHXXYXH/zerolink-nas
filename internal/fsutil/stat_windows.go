//go:build windows

package fsutil

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

const fileFlagOpenReparsePoint = 0x00200000

// LstatMeta returns metadata without following symlinks / reparse points.
func LstatMeta(path string) (FileMeta, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return FileMeta{}, err
	}
	return fillWindowsMeta(path, info, false)
}

// StatMeta returns metadata following symlinks.
func StatMeta(path string) (FileMeta, error) {
	info, err := os.Stat(path)
	if err != nil {
		return FileMeta{}, err
	}
	return fillWindowsMeta(path, info, true)
}

func fillWindowsMeta(path string, info os.FileInfo, followSymlink bool) (FileMeta, error) {
	meta := FileMeta{
		Path:      filepath.Clean(path),
		Name:      info.Name(),
		Size:      info.Size(),
		IsDir:     info.IsDir(),
		IsSymlink: info.Mode()&os.ModeSymlink != 0,
		Mode:      info.Mode(),
		ModTime:   info.ModTime().UTC(),
		Nlink:     1,
	}

	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return FileMeta{}, fmt.Errorf("utf16 path %q: %w", path, err)
	}

	flags := uint32(syscall.FILE_FLAG_BACKUP_SEMANTICS)
	if !followSymlink && meta.IsSymlink {
		flags |= fileFlagOpenReparsePoint
	}

	h, err := syscall.CreateFile(
		p,
		0, // metadata-only access, works even on read-only files
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil,
		syscall.OPEN_EXISTING,
		flags,
		0,
	)
	if err != nil {
		return FileMeta{}, fmt.Errorf("open handle for %q: %w", path, err)
	}
	defer syscall.CloseHandle(h)

	var bh syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(h, &bh); err != nil {
		return FileMeta{}, fmt.Errorf("GetFileInformationByHandle %q: %w", path, err)
	}

	meta.DevID = uint64(bh.VolumeSerialNumber)
	meta.Inode = (uint64(bh.FileIndexHigh) << 32) | uint64(bh.FileIndexLow)
	meta.Nlink = uint64(bh.NumberOfLinks)
	return meta, nil
}

// SetReadOnly sets the Windows read-only attribute on the file.
func SetReadOnly(path string) error {
	return os.Chmod(path, 0o444)
}

// ClearReadOnly clears the Windows read-only attribute on the file.
func ClearReadOnly(path string) error {
	return os.Chmod(path, 0o644)
}
