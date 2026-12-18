//go:build unix

package fsutil

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// LstatMeta returns metadata without following symlinks.
func LstatMeta(path string) (FileMeta, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return FileMeta{}, err
	}
	return metaFromFileInfo(path, info)
}

// StatMeta returns metadata following symlinks.
func StatMeta(path string) (FileMeta, error) {
	info, err := os.Stat(path)
	if err != nil {
		return FileMeta{}, err
	}
	return metaFromFileInfo(path, info)
}

func metaFromFileInfo(path string, info os.FileInfo) (FileMeta, error) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return FileMeta{}, fmt.Errorf("unexpected stat sys type for %q", path)
	}
	return FileMeta{
		Path:      filepath.Clean(path),
		Name:      info.Name(),
		Size:      info.Size(),
		IsDir:     info.IsDir(),
		IsSymlink: info.Mode()&os.ModeSymlink != 0,
		Mode:      info.Mode(),
		ModTime:   info.ModTime().UTC(),
		DevID:     uint64(st.Dev),
		Inode:     uint64(st.Ino),
		Nlink:     uint64(st.Nlink),
	}, nil
}

// SetReadOnly removes all write bits (chmod a-w) on Unix.
func SetReadOnly(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	return os.Chmod(path, info.Mode().Perm()&^0o222)
}

// ClearReadOnly restores owner write bit (u+w).
func ClearReadOnly(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	return os.Chmod(path, info.Mode().Perm()|0o200)
}
