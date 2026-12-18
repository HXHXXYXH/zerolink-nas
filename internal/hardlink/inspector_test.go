package hardlink

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/HXHXXYXH/zerolink-nas/internal/fsutil"
	"github.com/HXHXXYXH/zerolink-nas/internal/security"
)

func TestInodeInspectorFastPathPeerDiscoveryBindSkipAndSafeUnlink(t *testing.T) {
	vol := t.TempDir()
	masterDir := filepath.Join(vol, "MainLibrary")
	sharedDir := filepath.Join(vol, "Shared")
	tvDir := filepath.Join(vol, "MediaTV")
	bindViewDir := filepath.Join(vol, "BindMountedRO")
	for _, d := range []string{masterDir, sharedDir, tvDir, bindViewDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	masterFile := filepath.Join(masterDir, "course.pdf")
	if err := os.WriteFile(masterFile, []byte("master-data"), 0o644); err != nil {
		t.Fatal(err)
	}

	sb, err := security.NewSandbox([]string{vol}, []string{masterDir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ins := NewInspector(sb, nil, nil)

	// 1. Fast path when nlink == 1 -> ZERO roots scanned (protects HDD sleep)
	fastRes, err := ins.Inspect(context.Background(), masterFile, nil, nil)
	if err != nil {
		t.Fatalf("Inspect fast path failed: %v", err)
	}
	if fastRes.Nlink != 1 || len(fastRes.ScannedRoots) != 0 || len(fastRes.Peers) != 1 {
		t.Fatalf("expected fast-path with 0 scanned roots, got %+v", fastRes)
	}
	if fastRes.Peers[0].CanUnlink {
		t.Fatal("sole copy must have CanUnlink=false")
	}

	// 2. Create 2 secondary hard links + 1 link placed inside a simulated active bind-mount target
	linkShared := filepath.Join(sharedDir, "course_shared.pdf")
	linkTV := filepath.Join(tvDir, "course_tv.pdf")
	linkInBind := filepath.Join(bindViewDir, "course_bind.pdf")
	for _, dst := range []string{linkShared, linkTV, linkInBind} {
		if err := os.Link(masterFile, dst); err != nil {
			t.Fatal(err)
		}
	}

	res, err := ins.Inspect(context.Background(), masterFile, []string{vol}, []string{bindViewDir})
	if err != nil {
		t.Fatalf("Inspect failed: %v", err)
	}
	if res.Nlink != 4 {
		t.Fatalf("expected nlink=4, got %d", res.Nlink)
	}
	// Should discover master + shared + tv (3 peers) and explicitly skip bindViewDir!
	if len(res.Peers) != 3 {
		t.Fatalf("expected 3 discovered peers (bind-mount subtree skipped), got %+v", res.Peers)
	}
	if len(res.SkippedBindMounts) != 1 {
		t.Fatalf("expected 1 skipped bind mount, got %+v", res.SkippedBindMounts)
	}

	// 3. SafeUnlink MUST block protected master source
	if _, err := ins.SafeUnlink(UnlinkRequest{
		TargetPath:        masterFile,
		ExpectedDevID:     res.DevID,
		ExpectedInode:     res.Inode,
		ActiveBindTargets: []string{bindViewDir},
	}); !errors.Is(err, ErrProtectedSource) {
		t.Fatalf("expected ErrProtectedSource on masterFile, got %v", err)
	}

	// 4. SafeUnlink MUST block path inside active bind mount
	if _, err := ins.SafeUnlink(UnlinkRequest{
		TargetPath:        linkInBind,
		ExpectedDevID:     res.DevID,
		ExpectedInode:     res.Inode,
		ActiveBindTargets: []string{bindViewDir},
	}); !errors.Is(err, ErrInsideBindMount) {
		t.Fatalf("expected ErrInsideBindMount, got %v", err)
	}

	// 5. SafeUnlink MUST block inode mismatch
	if _, err := ins.SafeUnlink(UnlinkRequest{
		TargetPath:    linkShared,
		ExpectedDevID: res.DevID,
		ExpectedInode: res.Inode + 12345,
	}); !errors.Is(err, ErrInodeMismatch) {
		t.Fatalf("expected ErrInodeMismatch, got %v", err)
	}

	// 6. SafeUnlink succeeds on secondary links while keeping master intact
	u1, err := ins.SafeUnlink(UnlinkRequest{
		TargetPath:    linkShared,
		ExpectedDevID: res.DevID,
		ExpectedInode: res.Inode,
	})
	if err != nil || u1.RemainingNlink != 3 {
		t.Fatalf("SafeUnlink(linkShared) failed: err=%v res=%+v", err, u1)
	}

	// Remove remaining secondary copies to test ErrLastRemainingLink on an unprotected file
	standalone := filepath.Join(sharedDir, "only_copy.txt")
	if err := os.WriteFile(standalone, []byte("precious"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ins.SafeUnlink(UnlinkRequest{TargetPath: standalone}); !errors.Is(err, ErrLastRemainingLink) {
		t.Fatalf("expected ErrLastRemainingLink on nlink=1 file, got %v", err)
	}

	// Verify master data is completely intact
	data, err := os.ReadFile(masterFile)
	if err != nil || string(data) != "master-data" {
		t.Fatalf("master data corrupted or missing: err=%v data=%q", err, string(data))
	}
	meta, _ := fsutil.LstatMeta(masterFile)
	if meta.Nlink != 3 {
		t.Fatalf("expected master nlink=3, got %d", meta.Nlink)
	}
}
