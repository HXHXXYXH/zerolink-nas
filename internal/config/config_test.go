package config

import (
	"path/filepath"
	"testing"
)

func TestLoadOrCreateAndSaveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")

	cfg, err := LoadOrCreate(cfgPath)
	if err != nil {
		t.Fatalf("LoadOrCreate failed: %v", err)
	}
	if cfg.ListenAddr != "0.0.0.0:8780" {
		t.Fatalf("unexpected default listen_addr: %s", cfg.ListenAddr)
	}
	if cfg.BindMount.Mode != BindMountModeHostHelper {
		t.Fatalf("unexpected default bind mode: %s", cfg.BindMount.Mode)
	}

	root := filepath.Join(dir, "vol1")
	cfg.AllowlistRoots = []string{root}
	cfg.BindMount.Mode = BindMountModeNative
	if err := Save(cfgPath, cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	loaded, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if loaded.BindMount.Mode != BindMountModeNative {
		t.Fatalf("expected native mode, got %s", loaded.BindMount.Mode)
	}
	if len(loaded.AllowlistRoots) != 1 || loaded.AllowlistRoots[0] != root {
		t.Fatalf("unexpected allowlist_roots: %+v", loaded.AllowlistRoots)
	}
}

func TestValidateRejectsInvalidConfig(t *testing.T) {
	cfg := Default()
	cfg.BindMount.Mode = "unknown_mode"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for invalid bind_mount.mode")
	}

	cfg = Default()
	cfg.AllowlistRoots = []string{"relative/path"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for relative allowlist root")
	}
}
