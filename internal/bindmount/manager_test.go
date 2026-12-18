package bindmount

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HXHXXYXH/zerolink-nas/internal/config"
	"github.com/HXHXXYXH/zerolink-nas/internal/security"
)

type recordedCmd struct {
	name string
	args []string
}

type fakeRunner struct {
	cmds      []recordedCmd
	failMatch string
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	f.cmds = append(f.cmds, recordedCmd{name: name, args: append([]string{}, args...)})
	joined := name + " " + strings.Join(args, " ")
	if f.failMatch != "" && strings.Contains(joined, f.failMatch) {
		return "simulated failure", errors.New("exit status 1")
	}
	return "", nil
}

func TestManagerNativeEnsureZeroDiskCommandsWhenHealthyAndRemountRollback(t *testing.T) {
	vol := t.TempDir()
	srcMovies := filepath.Join(vol, "Main", "Movies")
	dstMovies := filepath.Join(vol, "TV", "Movies")
	srcDocs := filepath.Join(vol, "Main", "Docs")
	dstDocs := filepath.Join(vol, "Shared", "Docs")
	srcPriv := filepath.Join(vol, "Main", "Private")
	dstPriv := filepath.Join(vol, "Shared", "Private")
	for _, d := range []string{srcMovies, srcDocs, srcPriv} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	mountsConf := filepath.Join(vol, "mounts.conf")
	procMounts := filepath.Join(vol, "proc_mounts")

	sb, err := security.NewSandbox([]string{vol}, nil, []string{`(?i)(private|敏感凭证)`})
	if err != nil {
		t.Fatal(err)
	}

	runner := &fakeRunner{}
	mgr := NewManager(config.BindMountConfig{
		Mode:           config.BindMountModeNative,
		MountsConfPath: mountsConf,
		ProcMountsPath: procMounts,
	}, sb, runner, nil)

	// Privacy-blacklisted source MUST be hard-blocked for bind mounts
	if _, err := mgr.AddRule(srcPriv, dstPriv, true, "admin"); !errors.Is(err, security.ErrPrivacyBlocked) {
		t.Fatalf("expected ErrPrivacyBlocked, got %v", err)
	}

	// Self or nested bind mount MUST be rejected
	if _, err := mgr.AddRule(srcMovies, filepath.Join(srcMovies, "sub"), true, "admin"); !errors.Is(err, ErrSelfOrNestedMount) {
		t.Fatalf("expected ErrSelfOrNestedMount, got %v", err)
	}

	rMovies, err := mgr.AddRule(srcMovies, dstMovies, true, "admin")
	if err != nil {
		t.Fatalf("AddRule(Movies) failed: %v", err)
	}
	rDocs, err := mgr.AddRule(srcDocs, dstDocs, true, "admin")
	if err != nil {
		t.Fatalf("AddRule(Docs) failed: %v", err)
	}

	// Case A: Both already mounted_ro in /proc/mounts -> Ensure executes ZERO commands!
	procContentHealthy := fmt.Sprintf("/dev/vda %s ext4 ro,relatime 0 0\n/dev/vda %s ext4 ro,relatime 0 0\n",
		escapeForProc(rMovies.Target), escapeForProc(rDocs.Target))
	if err := os.WriteFile(procMounts, []byte(procContentHealthy), 0o644); err != nil {
		t.Fatal(err)
	}

	resHealthy, err := mgr.Ensure(context.Background(), "cron")
	if err != nil {
		t.Fatal(err)
	}
	if len(runner.cmds) != 0 || resHealthy.SkippedCount != 2 {
		t.Fatalf("expected ZERO commands when healthy (HDD hibernation guard), got cmds=%+v res=%+v", runner.cmds, resHealthy)
	}

	// Case B: Movies is unmounted, Docs is warning_rw -> Ensure mounts Movies (bind + remount,ro) and remounts Docs RO
	procContentDegraded := fmt.Sprintf("/dev/vda %s ext4 rw,relatime,errors=remount-ro 0 0\n", escapeForProc(rDocs.Target))
	if err := os.WriteFile(procMounts, []byte(procContentDegraded), 0o644); err != nil {
		t.Fatal(err)
	}
	resFix, err := mgr.Ensure(context.Background(), "cron")
	if err != nil {
		t.Fatal(err)
	}
	if resFix.MountedCount != 1 || resFix.RemountedROCount != 1 {
		t.Fatalf("expected mounted=1 remounted_ro=1, got %+v", resFix)
	}
	if len(runner.cmds) != 3 {
		t.Fatalf("expected 3 commands (bind, remount ro, remount ro), got %+v", runner.cmds)
	}

	// Case C: If remount,ro,bind fails after mount --bind, Manager MUST immediately roll back via umount!
	rollbackRunner := &fakeRunner{failMatch: "remount,ro,bind"}
	mgrRollback := NewManager(config.BindMountConfig{
		Mode:           config.BindMountModeNative,
		MountsConfPath: mountsConf,
		ProcMountsPath: procMounts,
	}, sb, rollbackRunner, nil)
	if err := os.WriteFile(procMounts, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := mgrRollback.MountRule(context.Background(), rMovies.ID, "admin"); err == nil {
		t.Fatal("expected error when remount,ro,bind fails")
	}
	if len(rollbackRunner.cmds) != 3 || rollbackRunner.cmds[2].name != "umount" {
		t.Fatalf("expected automatic umount rollback after failed remount,ro,bind; cmds=%+v", rollbackRunner.cmds)
	}
}

func TestManagerHostHelperModeAndHookHealth(t *testing.T) {
	vol := t.TempDir()
	src := filepath.Join(vol, "Main", "Books")
	dst := filepath.Join(vol, "Shared", "Books")
	_ = os.MkdirAll(src, 0o755)

	crontab := filepath.Join(vol, "crontab")
	_ = os.WriteFile(crontab, []byte("*/2 * * * * /share/CACHEDEV2_DATA/zerolink/bind_mounts.sh ensure\n"), 0o644)
	rcK := filepath.Join(vol, "rcK.d")
	_ = os.MkdirAll(rcK, 0o755)
	_ = os.WriteFile(filepath.Join(rcK, "K01zerolink_bind_umount"), []byte("#!/bin/sh\n"), 0o755)

	trigger := filepath.Join(vol, ".reload_trigger")
	runner := &fakeRunner{}
	sb, _ := security.NewSandbox([]string{vol}, nil, nil)

	mgr := NewManager(config.BindMountConfig{
		Mode:               config.BindMountModeHostHelper,
		MountsConfPath:     filepath.Join(vol, "mounts.conf"),
		ProcMountsPath:     filepath.Join(vol, "proc_mounts"),
		TriggerFilePath:    trigger,
		CrontabPath:        crontab,
		ShutdownHookDir:    rcK,
		ShutdownHookPrefix: "K01",
	}, sb, runner, nil)

	if _, err := mgr.AddRule(src, dst, true, "admin"); err != nil {
		t.Fatal(err)
	}
	res, err := mgr.Reload(context.Background(), "admin")
	if err != nil {
		t.Fatal(err)
	}
	if !res.PendingHostHelper || len(runner.cmds) != 0 {
		t.Fatalf("host_helper mode must not call host mount directly; res=%+v cmds=%+v", res, runner.cmds)
	}
	rawTrig, err := os.ReadFile(trigger)
	if err != nil || !strings.Contains(string(rawTrig), "action=reload") {
		t.Fatalf("expected reload trigger file, err=%v content=%q", err, string(rawTrig))
	}

	hooks := mgr.InspectHooks()
	if !hooks.CrontabReadable || !hooks.EnsureCronConfigured || !hooks.ShutdownHookFound || hooks.AutorunTouched {
		t.Fatalf("unexpected HookHealth: %+v", hooks)
	}
}

func escapeForProc(p string) string {
	s := strings.ReplaceAll(filepath.Clean(p), "\\", "/")
	return strings.ReplaceAll(s, " ", `\040`)
}
