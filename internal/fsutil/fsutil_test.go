package fsutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStatMetaTracksHardLinkInodeAndNlink(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "original.bin")
	dst := filepath.Join(dir, "linked.bin")

	if err := os.WriteFile(src, []byte("zerolink-payload"), 0o644); err != nil {
		t.Fatal(err)
	}

	m1, err := LstatMeta(src)
	if err != nil {
		t.Fatalf("LstatMeta(src) failed: %v", err)
	}
	if m1.DevID == 0 || m1.Inode == 0 {
		t.Fatalf("expected non-zero DevID and Inode, got dev=%d inode=%d", m1.DevID, m1.Inode)
	}
	if m1.Nlink != 1 {
		t.Fatalf("expected initial nlink=1, got %d", m1.Nlink)
	}

	if err := os.Link(src, dst); err != nil {
		t.Fatalf("os.Link failed: %v", err)
	}

	mSrcAfter, err := LstatMeta(src)
	if err != nil {
		t.Fatal(err)
	}
	mDstAfter, err := LstatMeta(dst)
	if err != nil {
		t.Fatal(err)
	}

	if mSrcAfter.DevID != mDstAfter.DevID || mSrcAfter.Inode != mDstAfter.Inode {
		t.Fatalf("hard links must share identical (dev, inode): src=(%d,%d) dst=(%d,%d)",
			mSrcAfter.DevID, mSrcAfter.Inode, mDstAfter.DevID, mDstAfter.Inode)
	}
	if mSrcAfter.Nlink != 2 || mDstAfter.Nlink != 2 {
		t.Fatalf("expected nlink=2 on both links, got src=%d dst=%d", mSrcAfter.Nlink, mDstAfter.Nlink)
	}

	// Verify SetReadOnly / ClearReadOnly
	if err := SetReadOnly(dst); err != nil {
		t.Fatalf("SetReadOnly failed: %v", err)
	}
	if err := ClearReadOnly(dst); err != nil {
		t.Fatalf("ClearReadOnly failed: %v", err)
	}
}

func TestGetDiskUsage(t *testing.T) {
	dir := t.TempDir()
	du, err := GetDiskUsage(dir)
	if err != nil {
		t.Fatalf("GetDiskUsage failed: %v", err)
	}
	if du.TotalBytes == 0 {
		t.Fatal("expected TotalBytes > 0")
	}
	if du.UsedPercent < 0 || du.UsedPercent > 100 {
		t.Fatalf("unexpected UsedPercent: %f", du.UsedPercent)
	}
}
