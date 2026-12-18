package bindmount

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/HXHXXYXH/zerolink-nas/internal/audit"
	"github.com/HXHXXYXH/zerolink-nas/internal/config"
	"github.com/HXHXXYXH/zerolink-nas/internal/security"
)

var (
	// ErrSelfOrNestedMount prevents circular bind mounts (SRC == DST, DST inside SRC, or SRC inside DST).
	ErrSelfOrNestedMount = errors.New("source and target cannot be identical or nested inside each other")
)

// CommandRunner abstracts host command execution (mount / umount) for deterministic unit tests.
type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
}

// ExecRunner executes real system binaries on Linux hosts / QNAP QTS.
type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return strings.TrimSpace(out.String()), err
}

// RuleStatus combines a mounts.conf Rule with live kernel status from /proc/mounts.
type RuleStatus struct {
	Rule
	State   MountState `json:"state"`
	Options []string   `json:"options,omitempty"`
}

// ActionResult reports the outcome of a Mount / Umount / Reload / Ensure operation.
type ActionResult struct {
	Mode              config.BindMountMode `json:"mode"`
	Action            string               `json:"action"`
	PendingHostHelper bool                 `json:"pending_host_helper,omitempty"`
	MountedCount      int                  `json:"mounted_count"`
	RemountedROCount  int                  `json:"remounted_ro_count"`
	UnmountedCount    int                  `json:"unmounted_count"`
	SkippedCount      int                  `json:"skipped_count"`
	Errors            []string             `json:"errors,omitempty"`
	Message           string               `json:"message"`
}

// HookHealth reports the read-only health of QTS boot self-heal crontab and shutdown umount hook.
type HookHealth struct {
	CrontabPath          string   `json:"crontab_path"`
	CrontabReadable      bool     `json:"crontab_readable"`
	EnsureCronConfigured bool     `json:"ensure_cron_configured"`
	MatchedCronLines     []string `json:"matched_cron_lines,omitempty"`
	ShutdownHookDir      string   `json:"shutdown_hook_dir"`
	ShutdownHookFound    bool     `json:"shutdown_hook_found"`
	ShutdownHookFiles    []string `json:"shutdown_hook_files,omitempty"`
	AutorunTouched       bool     `json:"autorun_touched"` // always false by design (avoids QTS Security Center alert)
}

// Manager coordinates mounts.conf persistence, /proc/mounts memory inspection, and bind-mount operations.
type Manager struct {
	mu      sync.Mutex
	cfg     config.BindMountConfig
	sandbox *security.Sandbox
	runner  CommandRunner
	audit   *audit.Logger
}

// NewManager constructs a Bind Mount Manager.
func NewManager(
	cfg config.BindMountConfig,
	sandbox *security.Sandbox,
	runner CommandRunner,
	logger *audit.Logger,
) *Manager {
	if runner == nil {
		runner = ExecRunner{}
	}
	return &Manager{
		cfg:     cfg,
		sandbox: sandbox,
		runner:  runner,
		audit:   logger,
	}
}

// ListRules reads mounts.conf and cross-references /proc/mounts purely in memory.
func (m *Manager) ListRules() ([]RuleStatus, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.listRulesLocked()
}

func (m *Manager) listRulesLocked() ([]RuleStatus, error) {
	cf, err := LoadMountsConf(m.cfg.MountsConfPath)
	if err != nil {
		return nil, err
	}
	mounts, _ := ReadProcMounts(m.cfg.ProcMountsPath)

	rules := cf.Rules()
	out := make([]RuleStatus, 0, len(rules))
	for _, r := range rules {
		state, opts := EvaluateMountState(r.Target, mounts)
		out = append(out, RuleStatus{
			Rule:    r,
			State:   state,
			Options: opts,
		})
	}
	return out, nil
}

// ActiveTargets returns all target paths that are currently mounted or enabled in mounts.conf.
// Used by Hard Link Studio & Inode Inspector to avoid confusing bind-mount views with hard links.
func (m *Manager) ActiveTargets() []string {
	rules, err := m.ListRules()
	if err != nil {
		return nil
	}
	targets := make([]string, 0, len(rules))
	for _, r := range rules {
		if r.Enabled || r.State != StateUnmounted {
			targets = append(targets, r.Target)
		}
	}
	return targets
}

// AddRule validates sandbox, privacy blacklist, and anti-nesting rules before appending to mounts.conf.
func (m *Manager) AddRule(src, dst string, enabled bool, actor string) (Rule, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	resolvedSrc, err := m.sandbox.ResolveTarget(src)
	if err != nil {
		return Rule{}, fmt.Errorf("source path rejected: %w", err)
	}
	resolvedDst, err := m.sandbox.ResolveTarget(dst)
	if err != nil {
		return Rule{}, fmt.Errorf("target path rejected: %w", err)
	}

	// Hard-block binding any privacy-blacklisted directory.
	if hit, pat := m.sandbox.CheckPrivacy(resolvedSrc); hit {
		return Rule{}, fmt.Errorf("%w: bind-mounting sensitive directory %q is blocked (pattern: %s)",
			security.ErrPrivacyBlocked, resolvedSrc, pat)
	}

	if isSameOrNested(resolvedSrc, resolvedDst) {
		return Rule{}, ErrSelfOrNestedMount
	}

	cf, err := LoadMountsConf(m.cfg.MountsConfPath)
	if err != nil {
		return Rule{}, err
	}
	rule, err := cf.AddRule(resolvedSrc, resolvedDst, enabled)
	if err != nil {
		return Rule{}, err
	}
	if err := cf.SaveAtomic(m.cfg.MountsConfPath); err != nil {
		return Rule{}, err
	}

	if m.audit != nil {
		_ = m.audit.Record(audit.Event{
			Action:     "bindmount.add",
			Actor:      actor,
			SourcePath: resolvedSrc,
			TargetPath: resolvedDst,
			Status:     "ok",
			Message:    fmt.Sprintf("added rule id=%s enabled=%v", rule.ID, rule.Enabled),
		})
	}
	return rule, nil
}

// SetRuleEnabled enables or disables an existing rule in mounts.conf.
func (m *Manager) SetRuleEnabled(id string, enabled bool, actor string) (Rule, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	cf, err := LoadMountsConf(m.cfg.MountsConfPath)
	if err != nil {
		return Rule{}, err
	}
	rule, err := cf.SetEnabled(id, enabled)
	if err != nil {
		return Rule{}, err
	}
	if err := cf.SaveAtomic(m.cfg.MountsConfPath); err != nil {
		return Rule{}, err
	}
	if m.audit != nil {
		_ = m.audit.Record(audit.Event{
			Action:     "bindmount.toggle",
			Actor:      actor,
			SourcePath: rule.Source,
			TargetPath: rule.Target,
			Status:     "ok",
			Message:    fmt.Sprintf("set enabled=%v for rule id=%s", enabled, id),
		})
	}
	return rule, nil
}

// DeleteRule removes a rule from mounts.conf (and unmounts it first in native mode if currently mounted).
func (m *Manager) DeleteRule(ctx context.Context, id string, umountIfMounted bool, actor string) (Rule, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	cf, err := LoadMountsConf(m.cfg.MountsConfPath)
	if err != nil {
		return Rule{}, err
	}
	removed, err := cf.RemoveRule(id)
	if err != nil {
		return Rule{}, err
	}

	if umountIfMounted && m.cfg.Mode == config.BindMountModeNative {
		mounts, _ := ReadProcMounts(m.cfg.ProcMountsPath)
		state, _ := EvaluateMountState(removed.Target, mounts)
		if state != StateUnmounted {
			if out, uErr := m.runner.Run(ctx, "umount", removed.Target); uErr != nil {
				return Rule{}, fmt.Errorf("umount %q before delete failed: %w (%s)", removed.Target, uErr, out)
			}
		}
	}

	if err := cf.SaveAtomic(m.cfg.MountsConfPath); err != nil {
		return Rule{}, err
	}
	if m.cfg.Mode == config.BindMountModeHostHelper && umountIfMounted {
		_ = m.writeHostHelperTrigger("reload")
	}

	if m.audit != nil {
		_ = m.audit.Record(audit.Event{
			Action:     "bindmount.delete",
			Actor:      actor,
			SourcePath: removed.Source,
			TargetPath: removed.Target,
			Status:     "ok",
			Message:    fmt.Sprintf("deleted rule id=%s", id),
		})
	}
	return removed, nil
}

// MountRule mounts a single rule as kernel read-only (mount --bind + mount -o remount,ro,bind).
func (m *Manager) MountRule(ctx context.Context, id, actor string) (*ActionResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	rule, err := m.findRuleLocked(id)
	if err != nil {
		return nil, err
	}

	if m.cfg.Mode == config.BindMountModeHostHelper {
		if err := m.writeHostHelperTrigger("ensure"); err != nil {
			return nil, err
		}
		res := &ActionResult{
			Mode:              m.cfg.Mode,
			Action:            "mount",
			PendingHostHelper: true,
			Message:           "host_helper mode: trigger written for host companion script to apply read-only bind mount",
		}
		m.logAction("bindmount.mount", actor, rule.Source, rule.Target, "ok", res.Message)
		return res, nil
	}

	mounts, _ := ReadProcMounts(m.cfg.ProcMountsPath)
	state, _ := EvaluateMountState(rule.Target, mounts)
	res := &ActionResult{Mode: m.cfg.Mode, Action: "mount"}

	switch state {
	case StateMountedRO:
		res.SkippedCount = 1
		res.Message = "already mounted read-only"
	case StateWarningRW:
		if err := m.remountRO(ctx, rule.Target); err != nil {
			res.Errors = append(res.Errors, err.Error())
			m.logAction("bindmount.mount", actor, rule.Source, rule.Target, "error", err.Error())
			return res, err
		}
		res.RemountedROCount = 1
		res.Message = "upgraded existing RW bind mount to kernel read-only (remount,ro,bind)"
	case StateUnmounted:
		if err := m.mountBindRO(ctx, rule.Source, rule.Target); err != nil {
			res.Errors = append(res.Errors, err.Error())
			m.logAction("bindmount.mount", actor, rule.Source, rule.Target, "error", err.Error())
			return res, err
		}
		res.MountedCount = 1
		res.Message = "mounted kernel read-only bind mount"
	}

	m.logAction("bindmount.mount", actor, rule.Source, rule.Target, "ok", res.Message)
	return res, nil
}

// UmountRule unmounts a single rule's target mountpoint.
func (m *Manager) UmountRule(ctx context.Context, id, actor string) (*ActionResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	rule, err := m.findRuleLocked(id)
	if err != nil {
		return nil, err
	}

	if m.cfg.Mode == config.BindMountModeHostHelper {
		if err := m.writeHostHelperTrigger("reload"); err != nil {
			return nil, err
		}
		res := &ActionResult{
			Mode:              m.cfg.Mode,
			Action:            "umount",
			PendingHostHelper: true,
			Message:           "host_helper mode: trigger written for host companion script to unmount/reload",
		}
		m.logAction("bindmount.umount", actor, rule.Source, rule.Target, "ok", res.Message)
		return res, nil
	}

	mounts, _ := ReadProcMounts(m.cfg.ProcMountsPath)
	state, _ := EvaluateMountState(rule.Target, mounts)
	res := &ActionResult{Mode: m.cfg.Mode, Action: "umount"}
	if state == StateUnmounted {
		res.SkippedCount = 1
		res.Message = "target already unmounted"
		return res, nil
	}
	if out, err := m.runner.Run(ctx, "umount", rule.Target); err != nil {
		msg := fmt.Sprintf("umount %q failed: %v (%s)", rule.Target, err, out)
		res.Errors = append(res.Errors, msg)
		m.logAction("bindmount.umount", actor, rule.Source, rule.Target, "error", msg)
		return res, errors.New(msg)
	}
	res.UnmountedCount = 1
	res.Message = "unmounted cleanly"
	m.logAction("bindmount.umount", actor, rule.Source, rule.Target, "ok", res.Message)
	return res, nil
}

// Ensure performs idempotent self-healing strictly by checking pure-memory /proc/mounts first.
// When all enabled rules are already mounted_ro, ZERO disk I/O or external mount commands occur,
// keeping mechanical NAS drives asleep.
func (m *Manager) Ensure(ctx context.Context, actor string) (*ActionResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.cfg.Mode == config.BindMountModeHostHelper {
		if err := m.writeHostHelperTrigger("ensure"); err != nil {
			return nil, err
		}
		return &ActionResult{
			Mode:              m.cfg.Mode,
			Action:            "ensure",
			PendingHostHelper: true,
			Message:           "host_helper mode: ensure trigger written",
		}, nil
	}

	cf, err := LoadMountsConf(m.cfg.MountsConfPath)
	if err != nil {
		return nil, err
	}
	mounts, err := ReadProcMounts(m.cfg.ProcMountsPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", m.cfg.ProcMountsPath, err)
	}

	res := &ActionResult{Mode: m.cfg.Mode, Action: "ensure"}
	for _, r := range cf.Rules() {
		if !r.Enabled {
			res.SkippedCount++
			continue
		}
		state, _ := EvaluateMountState(r.Target, mounts)
		switch state {
		case StateMountedRO:
			res.SkippedCount++
		case StateWarningRW:
			if err := m.remountRO(ctx, r.Target); err != nil {
				res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", r.Target, err))
			} else {
				res.RemountedROCount++
			}
		case StateUnmounted:
			if err := m.mountBindRO(ctx, r.Source, r.Target); err != nil {
				res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", r.Target, err))
			} else {
				res.MountedCount++
			}
		}
	}

	res.Message = fmt.Sprintf("ensure completed: mounted=%d remounted_ro=%d already_ok=%d errors=%d",
		res.MountedCount, res.RemountedROCount, res.SkippedCount, len(res.Errors))
	if res.MountedCount > 0 || res.RemountedROCount > 0 || len(res.Errors) > 0 {
		status := "ok"
		if len(res.Errors) > 0 {
			status = "warning"
		}
		m.logAction("bindmount.ensure", actor, "", m.cfg.MountsConfPath, status, res.Message)
	}
	return res, nil
}

// Reload unmounts disabled rules that are still mounted and ensures all enabled rules are mounted RO.
func (m *Manager) Reload(ctx context.Context, actor string) (*ActionResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.cfg.Mode == config.BindMountModeHostHelper {
		if err := m.writeHostHelperTrigger("reload"); err != nil {
			return nil, err
		}
		res := &ActionResult{
			Mode:              m.cfg.Mode,
			Action:            "reload",
			PendingHostHelper: true,
			Message:           "host_helper mode: reload trigger written for host companion script",
		}
		m.logAction("bindmount.reload", actor, "", m.cfg.MountsConfPath, "ok", res.Message)
		return res, nil
	}

	cf, err := LoadMountsConf(m.cfg.MountsConfPath)
	if err != nil {
		return nil, err
	}
	mounts, err := ReadProcMounts(m.cfg.ProcMountsPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", m.cfg.ProcMountsPath, err)
	}

	res := &ActionResult{Mode: m.cfg.Mode, Action: "reload"}
	for _, r := range cf.Rules() {
		state, _ := EvaluateMountState(r.Target, mounts)
		if !r.Enabled {
			if state != StateUnmounted {
				if out, uErr := m.runner.Run(ctx, "umount", r.Target); uErr != nil {
					res.Errors = append(res.Errors, fmt.Sprintf("umount %s: %v (%s)", r.Target, uErr, out))
				} else {
					res.UnmountedCount++
				}
			} else {
				res.SkippedCount++
			}
			continue
		}

		switch state {
		case StateMountedRO:
			res.SkippedCount++
		case StateWarningRW:
			if err := m.remountRO(ctx, r.Target); err != nil {
				res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", r.Target, err))
			} else {
				res.RemountedROCount++
			}
		case StateUnmounted:
			if err := m.mountBindRO(ctx, r.Source, r.Target); err != nil {
				res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", r.Target, err))
			} else {
				res.MountedCount++
			}
		}
	}

	res.Message = fmt.Sprintf("reload completed: mounted=%d remounted_ro=%d unmounted=%d unchanged=%d errors=%d",
		res.MountedCount, res.RemountedROCount, res.UnmountedCount, res.SkippedCount, len(res.Errors))
	status := "ok"
	if len(res.Errors) > 0 {
		status = "warning"
	}
	m.logAction("bindmount.reload", actor, "", m.cfg.MountsConfPath, status, res.Message)
	return res, nil
}

// InspectHooks performs a read-only check of QTS crontab self-heal and rcK.d shutdown umount hooks.
func (m *Manager) InspectHooks() HookHealth {
	health := HookHealth{
		CrontabPath:     m.cfg.CrontabPath,
		ShutdownHookDir: m.cfg.ShutdownHookDir,
		AutorunTouched:  false,
	}

	if m.cfg.CrontabPath != "" {
		if raw, err := os.ReadFile(m.cfg.CrontabPath); err == nil {
			health.CrontabReadable = true
			for _, line := range strings.Split(string(raw), "\n") {
				trimmed := strings.TrimSpace(line)
				if trimmed == "" || strings.HasPrefix(trimmed, "#") {
					continue
				}
				low := strings.ToLower(trimmed)
				if strings.Contains(low, "zerolink") || strings.Contains(low, "bind_mounts") {
					health.EnsureCronConfigured = true
					health.MatchedCronLines = append(health.MatchedCronLines, trimmed)
				}
			}
		}
	}

	if m.cfg.ShutdownHookDir != "" {
		if entries, err := os.ReadDir(m.cfg.ShutdownHookDir); err == nil {
			prefix := m.cfg.ShutdownHookPrefix
			if prefix == "" {
				prefix = "K01"
			}
			for _, e := range entries {
				name := e.Name()
				low := strings.ToLower(name)
				if strings.HasPrefix(name, prefix) &&
					(strings.Contains(low, "bind") || strings.Contains(low, "zerolink") || strings.Contains(low, "umount")) {
					health.ShutdownHookFound = true
					health.ShutdownHookFiles = append(health.ShutdownHookFiles, filepath.Join(m.cfg.ShutdownHookDir, name))
				}
			}
		}
	}

	return health
}

func (m *Manager) mountBindRO(ctx context.Context, src, dst string) error {
	if _, err := m.sandbox.ResolveExisting(src); err != nil {
		return fmt.Errorf("source directory %q unavailable: %w", src, err)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return fmt.Errorf("create target mountpoint %q: %w", dst, err)
	}
	if out, err := m.runner.Run(ctx, "mount", "--bind", src, dst); err != nil {
		return fmt.Errorf("mount --bind %q %q failed: %w (%s)", src, dst, err, out)
	}
	if err := m.remountRO(ctx, dst); err != nil {
		// Roll back writable bind mount immediately so we never leave an unintended RW exposure.
		_, _ = m.runner.Run(ctx, "umount", dst)
		return err
	}
	return nil
}

func (m *Manager) remountRO(ctx context.Context, dst string) error {
	if out, err := m.runner.Run(ctx, "mount", "-o", "remount,ro,bind", dst); err != nil {
		return fmt.Errorf("mount -o remount,ro,bind %q failed: %w (%s)", dst, err, out)
	}
	return nil
}

func (m *Manager) writeHostHelperTrigger(action string) error {
	if strings.TrimSpace(m.cfg.TriggerFilePath) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(m.cfg.TriggerFilePath), 0o755); err != nil {
		return fmt.Errorf("create trigger dir: %w", err)
	}
	payload := fmt.Sprintf("action=%s\ntimestamp=%s\n", action, time.Now().UTC().Format(time.RFC3339))
	return os.WriteFile(m.cfg.TriggerFilePath, []byte(payload), 0o644)
}

func (m *Manager) findRuleLocked(id string) (Rule, error) {
	cf, err := LoadMountsConf(m.cfg.MountsConfPath)
	if err != nil {
		return Rule{}, err
	}
	for _, r := range cf.Rules() {
		if r.ID == id {
			return r, nil
		}
	}
	return Rule{}, fmt.Errorf("rule %q not found", id)
}

func (m *Manager) logAction(action, actor, src, dst, status, msg string) {
	if m.audit == nil {
		return
	}
	_ = m.audit.Record(audit.Event{
		Action:     action,
		Actor:      actor,
		SourcePath: src,
		TargetPath: dst,
		Status:     status,
		Message:    msg,
	})
}

func isSameOrNested(a, b string) bool {
	ca := filepath.Clean(a)
	cb := filepath.Clean(b)
	if os.PathSeparator == '\\' {
		ca = strings.ToLower(ca)
		cb = strings.ToLower(cb)
	}
	if ca == cb {
		return true
	}
	sep := string(os.PathSeparator)
	pa := ca
	if !strings.HasSuffix(pa, sep) {
		pa += sep
	}
	pb := cb
	if !strings.HasSuffix(pb, sep) {
		pb += sep
	}
	return strings.HasPrefix(cb, pa) || strings.HasPrefix(ca, pb)
}
