package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// BindMountMode defines how ZeroLink-NAS applies read-only bind mounts.
// - "native": directly invokes host mount/umount (used by QNAP .qpkg or bare-metal Linux).
// - "host_helper": updates mounts.conf and writes a reload trigger file for the host helper
//   script/cron to execute in the host Mount Namespace (safe non-privileged Docker mode).
type BindMountMode string

const (
	BindMountModeNative     BindMountMode = "native"
	BindMountModeHostHelper BindMountMode = "host_helper"
)

// TargetPreset describes a commonly used destination share/folder shown in Hard Link Studio.
type TargetPreset struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Path        string `json:"path"`
	Description string `json:"description,omitempty"`
}

// BindMountConfig holds settings for Engine A (Read-Only Bind Mounts).
type BindMountConfig struct {
	Mode               BindMountMode `json:"mode"`
	MountsConfPath     string        `json:"mounts_conf_path"`
	ProcMountsPath     string        `json:"proc_mounts_path"`
	TriggerFilePath    string        `json:"trigger_file_path,omitempty"`
	CrontabPath        string        `json:"crontab_path,omitempty"`
	ShutdownHookDir    string        `json:"shutdown_hook_dir,omitempty"`
	ShutdownHookPrefix string        `json:"shutdown_hook_prefix,omitempty"`
}

// SMBConfig holds read-only inspection paths for SMB ABE health checks.
type SMBConfig struct {
	SMBConfPath string `json:"smb_conf_path"`
}

// SecurityConfig holds authentication and session hardening knobs.
type SecurityConfig struct {
	SessionTTLHours     int  `json:"session_ttl_hours"`
	LoginMaxAttempts    int  `json:"login_max_attempts"`
	LoginLockoutMinutes int  `json:"login_lockout_minutes"`
	CookieSecure        bool `json:"cookie_secure"`
}

// Config is the root configuration persisted as JSON.
type Config struct {
	ListenAddr               string          `json:"listen_addr"`
	DataDir                  string          `json:"data_dir"`
	Language                 string          `json:"language"`
	AllowlistRoots           []string        `json:"allowlist_roots"`
	ProtectedSourceRoots     []string        `json:"protected_source_roots,omitempty"`
	TargetPresets            []TargetPreset  `json:"target_presets,omitempty"`
	PrivacyBlacklistPatterns []string        `json:"privacy_blacklist_patterns,omitempty"`
	BindMount                BindMountConfig `json:"bind_mount"`
	SMB                      SMBConfig       `json:"smb"`
	Security                 SecurityConfig  `json:"security"`
}

// DefaultPrivacyPatterns returns safe, generic regex patterns matching sensitive folder names.
func DefaultPrivacyPatterns() []string {
	return []string{
		`(?i)(^|[\\/ _-])(private|secret|secrets|password|passwords|credential|credentials|vault|keychain|wallet)($|[\\/ _-])`,
		`(?i)(个人照片|敏感凭证|隐私|密码库|证件)`,
	}
}

// Default returns a sane baseline Config suitable for local dev or first-time setup.
func Default() *Config {
	return &Config{
		ListenAddr:               "0.0.0.0:8780",
		DataDir:                  "./data",
		Language:                 "zh-CN",
		AllowlistRoots:           []string{},
		ProtectedSourceRoots:     []string{},
		TargetPresets:            []TargetPreset{},
		PrivacyBlacklistPatterns: DefaultPrivacyPatterns(),
		BindMount: BindMountConfig{
			Mode:               BindMountModeHostHelper,
			MountsConfPath:     "./data/mounts.conf",
			ProcMountsPath:     "/proc/mounts",
			TriggerFilePath:    "./data/.reload_trigger",
			CrontabPath:        "/etc/config/crontab",
			ShutdownHookDir:    "/etc/rcK.d",
			ShutdownHookPrefix: "K01",
		},
		SMB: SMBConfig{
			SMBConfPath: "/etc/config/smb.conf",
		},
		Security: SecurityConfig{
			SessionTTLHours:     24,
			LoginMaxAttempts:    5,
			LoginLockoutMinutes: 15,
			CookieSecure:        false,
		},
	}
}

// Load reads a JSON config file, applies defaults for omitted fields, and validates it.
func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}
	cfg := Default()
	if err := json.Unmarshal(raw, cfg); err != nil {
		return nil, fmt.Errorf("parse config %q: %w", path, err)
	}
	cfg.ApplyDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// LoadOrCreate loads an existing config or writes Default() atomically if the file does not exist.
func LoadOrCreate(path string) (*Config, error) {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		cfg := Default()
		if err := Save(path, cfg); err != nil {
			return nil, err
		}
		return cfg, nil
	}
	return Load(path)
}

// Save writes cfg to path atomically (write temp + sync + rename).
func Save(path string, cfg *Config) error {
	if cfg == nil {
		return errors.New("config is nil")
	}
	cfg.ApplyDefaults()
	if err := cfg.Validate(); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp config: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp config: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp config: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace config: %w", err)
	}
	cleanup = false
	return nil
}

// ApplyDefaults fills empty/zero settings with safe defaults.
func (c *Config) ApplyDefaults() {
	if strings.TrimSpace(c.ListenAddr) == "" {
		c.ListenAddr = "0.0.0.0:8780"
	}
	if strings.TrimSpace(c.DataDir) == "" {
		c.DataDir = "./data"
	}
	if strings.TrimSpace(c.Language) == "" {
		c.Language = "zh-CN"
	}
	if c.BindMount.Mode == "" {
		c.BindMount.Mode = BindMountModeHostHelper
	}
	if strings.TrimSpace(c.BindMount.ProcMountsPath) == "" {
		c.BindMount.ProcMountsPath = "/proc/mounts"
	}
	if strings.TrimSpace(c.BindMount.MountsConfPath) == "" {
		c.BindMount.MountsConfPath = filepath.Join(c.DataDir, "mounts.conf")
	}
	if strings.TrimSpace(c.BindMount.ShutdownHookPrefix) == "" {
		c.BindMount.ShutdownHookPrefix = "K01"
	}
	if c.Security.SessionTTLHours <= 0 {
		c.Security.SessionTTLHours = 24
	}
	if c.Security.LoginMaxAttempts <= 0 {
		c.Security.LoginMaxAttempts = 5
	}
	if c.Security.LoginLockoutMinutes <= 0 {
		c.Security.LoginLockoutMinutes = 15
	}
}

// Validate verifies structural validity of the configuration.
func (c *Config) Validate() error {
	switch c.BindMount.Mode {
	case BindMountModeNative, BindMountModeHostHelper:
	default:
		return fmt.Errorf("invalid bind_mount.mode %q: must be %q or %q",
			c.BindMount.Mode, BindMountModeNative, BindMountModeHostHelper)
	}
	for _, root := range c.AllowlistRoots {
		if strings.TrimSpace(root) == "" {
			return errors.New("allowlist_roots contains an empty entry")
		}
		if !filepath.IsAbs(root) {
			return fmt.Errorf("allowlist root %q must be an absolute path", root)
		}
	}
	for _, p := range c.ProtectedSourceRoots {
		if strings.TrimSpace(p) == "" {
			return errors.New("protected_source_roots contains an empty entry")
		}
		if !filepath.IsAbs(p) {
			return fmt.Errorf("protected source root %q must be an absolute path", p)
		}
	}
	return nil
}
