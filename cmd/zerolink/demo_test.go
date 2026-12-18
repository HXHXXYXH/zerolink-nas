package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/HXHXXYXH/zerolink-nas/internal/config"
	"github.com/HXHXXYXH/zerolink-nas/internal/security"
)

func TestPrepareDemoWorkspace(t *testing.T) {
	root := filepath.Join(t.TempDir(), "portable-demo")
	cfgPath, volDir, err := prepareDemoWorkspace(root, 18780, false)
	if err != nil {
		t.Fatalf("prepareDemoWorkspace failed: %v", err)
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("load generated demo config: %v", err)
	}
	if len(cfg.AllowlistRoots) != 1 || cfg.AllowlistRoots[0] != volDir {
		t.Fatalf("unexpected allowlist roots: %+v", cfg.AllowlistRoots)
	}
	if _, err := os.Stat(cfg.BindMount.MountsConfPath); err != nil {
		t.Fatalf("missing demo mounts.conf: %v", err)
	}
	if _, err := os.Stat(cfg.BindMount.ProcMountsPath); err != nil {
		t.Fatalf("missing demo proc_mounts: %v", err)
	}
	if _, err := os.Stat(cfg.SMB.SMBConfPath); err != nil {
		t.Fatalf("missing demo smb.conf: %v", err)
	}

	am, err := security.NewAuthManager(filepath.Join(cfg.DataDir, "auth.json"), cfg.Security)
	if err != nil {
		t.Fatalf("load demo auth: %v", err)
	}
	if am.NeedsSetup() {
		t.Fatal("expected demo auth to be pre-initialized when freshSetup=false")
	}
	if _, _, err := am.Login("127.0.0.1", demoDefaultUser, "123"); err != nil {
		t.Fatalf("preset demo credentials (admin/123) failed login: %v", err)
	}
}
