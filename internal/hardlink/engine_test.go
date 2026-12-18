package hardlink

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HXHXXYXH/zerolink-nas/internal/audit"
	"github.com/HXHXXYXH/zerolink-nas/internal/fsutil"
	"github.com/HXHXXYXH/zerolink-nas/internal/security"
)

// fakeCrossDevStat simulates a different st_dev for paths inside a specific directory.
type fakeCrossDevStat struct {
	otherDevPrefix string
	otherDevID     uint64
}

func (f fakeCrossDevStat) LstatMeta(path string) (fsutil.FileMeta, error) {
	m, err := fsutil.LstatMeta(path)
	if err == nil && strings.HasPrefix(normalizeKey(path), normalizeKey(f.otherDevPrefix)) {
		m.DevID = f.otherDevID
	}
	return m, err
}

func (f fakeCrossDevStat) StatMeta(path string) (fsutil.FileMeta, error) {
	m, err := fsutil.StatMeta(path)
	if err == nil && strings.HasPrefix(normalizeKey(path), normalizeKey(f.otherDevPrefix)) {
		m.DevID = f.otherDevID
	}
	return m, err
}

func TestHardLinkDryRunCreateReadOnlyAndConflictPolicies(t *testing.T) {
	vol := t.TempDir()
	srcDir := filepath.Join(vol, "MainLibrary", "Movies")
	dstDir := filepath.Join(vol, "MediaTV")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		t.Fatal(err)
	}

	movie := filepath.Join(srcDir, "DemoFilm.mkv")
	if err := os.WriteFile(movie, []byte("fake-4k-stream-content"), 0o644); err != nil {
		t.Fatal(err)
	}

	sb, err := security.NewSandbox([]string{vol}, []string{filepath.Join(vol, "MainLibrary")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	aud, _ := audit.NewLogger(filepath.Join(vol, "audit.jsonl"), 50)
	eng := NewEngine(sb, nil, aud)

	// 1. Dry-Run must NOT create any file on disk
	dryResp, err := eng.Create(CreateRequest{
		Sources:        []string{movie},
		TargetDir:      dstDir,
		DryRun:         true,
		ConflictPolicy: ConflictSkip,
		StructureMode:  StructureFlat,
	})
	if err != nil {
		t.Fatalf("DryRun failed: %v", err)
	}
	if !dryResp.SameDevice || dryResp.PlannedCount != 1 || dryResp.CreatedCount != 0 {
		t.Fatalf("unexpected dry-run response: %+v", dryResp)
	}
	expectedDst := filepath.Join(dstDir, "DemoFilm.mkv")
	if _, err := os.Lstat(expectedDst); !os.IsNotExist(err) {
		t.Fatalf("dry-run should not create file on disk")
	}

	// 2. Real Create with ProtectReadOnly (chmod a-w)
	realResp, err := eng.Create(CreateRequest{
		Sources:         []string{movie},
		TargetDir:       dstDir,
		DryRun:          false,
		ProtectReadOnly: true,
		ConflictPolicy:  ConflictSkip,
		StructureMode:   StructureFlat,
		Actor:           "tester",
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if realResp.CreatedCount != 1 || realResp.ErrorCount != 0 {
		t.Fatalf("unexpected create response: %+v", realResp)
	}
	if !realResp.Items[0].ReadOnlyApplied {
		t.Fatalf("expected ReadOnlyApplied=true")
	}
	// Restore writable bit at test cleanup so TempDir removal succeeds cleanly on Windows
	t.Cleanup(func() { _ = fsutil.ClearReadOnly(movie) })

	srcMeta, _ := fsutil.LstatMeta(movie)
	dstMeta, _ := fsutil.LstatMeta(expectedDst)
	if srcMeta.DevID != dstMeta.DevID || srcMeta.Inode != dstMeta.Inode {
		t.Fatalf("created link does not share inode with source")
	}
	if srcMeta.Nlink != 2 || dstMeta.Nlink != 2 {
		t.Fatalf("expected nlink=2, got src=%d dst=%d", srcMeta.Nlink, dstMeta.Nlink)
	}

	// 3. ConflictPolicy: skip
	skipResp, err := eng.Create(CreateRequest{
		Sources:        []string{movie},
		TargetDir:      dstDir,
		ConflictPolicy: ConflictSkip,
	})
	if err != nil || skipResp.SkippedCount != 1 || skipResp.Items[0].Status != "skipped" {
		t.Fatalf("expected skip on conflict, got err=%v resp=%+v", err, skipResp)
	}

	// 4. ConflictPolicy: overwrite_same_inode (idempotent when inode matches)
	idemResp, err := eng.Create(CreateRequest{
		Sources:        []string{movie},
		TargetDir:      dstDir,
		ConflictPolicy: ConflictOverwriteSameInode,
	})
	if err != nil || idemResp.Items[0].Status != "idempotent" {
		t.Fatalf("expected idempotent on same inode, got err=%v resp=%+v", err, idemResp)
	}

	// 5. ConflictPolicy: overwrite_same_inode MUST refuse when different inode exists
	otherMovie := filepath.Join(srcDir, "Different.mkv")
	if err := os.WriteFile(otherMovie, []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	existingDiff := filepath.Join(dstDir, "Different.mkv")
	if err := os.WriteFile(existingDiff, []byte("unrelated-data"), 0o644); err != nil {
		t.Fatal(err)
	}
	refuseResp, err := eng.Create(CreateRequest{
		Sources:        []string{otherMovie},
		TargetDir:      dstDir,
		ConflictPolicy: ConflictOverwriteSameInode,
	})
	if err != nil || refuseResp.ErrorCount != 1 || refuseResp.Items[0].Status != "error" {
		t.Fatalf("expected refusal when target has different inode, got err=%v resp=%+v", err, refuseResp)
	}

	// 6. ConflictPolicy: rename -> DemoFilm (1).mkv
	renResp, err := eng.Create(CreateRequest{
		Sources:        []string{movie},
		TargetDir:      dstDir,
		ConflictPolicy: ConflictRename,
	})
	if err != nil || renResp.CreatedCount != 1 {
		t.Fatalf("expected rename link creation, got err=%v resp=%+v", err, renResp)
	}
	if filepath.Base(renResp.Items[0].TargetPath) != "DemoFilm (1).mkv" {
		t.Fatalf("expected renamed target 'DemoFilm (1).mkv', got %q", renResp.Items[0].TargetPath)
	}
}

func TestHardLinkRejectsCrossDeviceAndPrivacyWithoutConfirm(t *testing.T) {
	vol := t.TempDir()
	if realVol, err := filepath.EvalSymlinks(vol); err == nil {
		vol = realVol
	}
	srcDir := filepath.Join(vol, "MainLibrary", "Private")
	dstVol2 := filepath.Join(vol, "Vol2Target")
	dstSameVol := filepath.Join(vol, "Shared")
	for _, d := range []string{srcDir, dstVol2, dstSameVol} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	secretFile := filepath.Join(srcDir, "doc.pdf")
	if err := os.WriteFile(secretFile, []byte("confidential"), 0o644); err != nil {
		t.Fatal(err)
	}

	sb, err := security.NewSandbox([]string{vol}, nil, []string{`(?i)(private|敏感凭证)`})
	if err != nil {
		t.Fatal(err)
	}

	// Simulate cross-device on dstVol2
	eng := NewEngine(sb, fakeCrossDevStat{
		otherDevPrefix: dstVol2,
		otherDevID:     999999999,
	}, nil)

	same, _, _, err := eng.CheckSameDevice(secretFile, dstVol2)
	if err != nil {
		t.Fatalf("CheckSameDevice failed: %v", err)
	}
	if same {
		t.Fatal("expected CheckSameDevice=false across simulated volumes")
	}

	crossResp, err := eng.Create(CreateRequest{
		Sources:        []string{secretFile},
		TargetDir:      dstVol2,
		ConfirmPrivacy: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if crossResp.SameDevice || crossResp.ErrorCount != 1 {
		t.Fatalf("expected cross-device error, got %+v", crossResp)
	}

	// Privacy gate on same volume: blocked without ConfirmPrivacy, allowed with ConfirmPrivacy
	privBlocked, err := eng.Create(CreateRequest{
		Sources:        []string{secretFile},
		TargetDir:      dstSameVol,
		ConfirmPrivacy: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !privBlocked.NeedsPrivacyConfirm || privBlocked.CreatedCount != 0 {
		t.Fatalf("expected privacy_blocked without ConfirmPrivacy, got %+v", privBlocked)
	}

	privAllowed, err := eng.Create(CreateRequest{
		Sources:        []string{secretFile},
		TargetDir:      dstSameVol,
		ConfirmPrivacy: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if privAllowed.CreatedCount != 1 || privAllowed.NeedsPrivacyConfirm {
		t.Fatalf("expected creation with ConfirmPrivacy=true, got %+v", privAllowed)
	}
}

func TestHardLinkRecursivePreserveTreeAndSelfTargetGuard(t *testing.T) {
	vol := t.TempDir()
	courseDir := filepath.Join(vol, "MainLibrary", "GoCourse")
	subDir := filepath.Join(courseDir, "Chapter1")
	dstDir := filepath.Join(vol, "Shared")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		t.Fatal(err)
	}
	f1 := filepath.Join(courseDir, "README.md")
	f2 := filepath.Join(subDir, "lesson1.mp4")
	_ = os.WriteFile(f1, []byte("intro"), 0o644)
	_ = os.WriteFile(f2, []byte("video"), 0o644)

	sb, _ := security.NewSandbox([]string{vol}, nil, nil)
	eng := NewEngine(sb, nil, nil)

	// Guard against target inside source directory
	guardResp, err := eng.Create(CreateRequest{
		Sources:   []string{courseDir},
		TargetDir: subDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	if guardResp.ErrorCount != 1 || guardResp.CreatedCount != 0 {
		t.Fatalf("expected ErrTargetInsideSource guard, got %+v", guardResp)
	}

	// Recursive preserve_tree (cp -al semantics)
	resp, err := eng.Create(CreateRequest{
		Sources:       []string{courseDir},
		TargetDir:     dstDir,
		StructureMode: StructurePreserveTree,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.CreatedCount != 2 || resp.ErrorCount != 0 {
		t.Fatalf("expected 2 recursive hard links, got %+v", resp)
	}
	linkedNested := filepath.Join(dstDir, "GoCourse", "Chapter1", "lesson1.mp4")
	mSrc, _ := fsutil.LstatMeta(f2)
	mDst, err := fsutil.LstatMeta(linkedNested)
	if err != nil {
		t.Fatalf("expected nested linked file at %s: %v", linkedNested, err)
	}
	if mSrc.Inode != mDst.Inode || mSrc.Nlink != 2 {
		t.Fatalf("nested file not hard-linked properly: src=%+v dst=%+v", mSrc, mDst)
	}

	// Single-level ListDirectory check
	entries, _, err := eng.ListDirectory(courseDir, []string{subDir})
	if err != nil {
		t.Fatalf("ListDirectory failed: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries in courseDir, got %d", len(entries))
	}
	// Directories sorted first -> Chapter1 then README.md
	if !entries[0].IsDir || !entries[0].IsBindMountTarget {
		t.Fatalf("expected Chapter1 marked as IsBindMountTarget, got %+v", entries[0])
	}
	if entries[1].Name != "README.md" || !entries[1].IsShared || entries[1].Nlink != 2 {
		t.Fatalf("expected README.md marked IsShared=true nlink=2, got %+v", entries[1])
	}
}
