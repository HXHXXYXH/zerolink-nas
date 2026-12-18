package security

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSandboxFailsClosedOnEmptyAllowlist(t *testing.T) {
	sb, err := NewSandbox(nil, nil, nil)
	if err != nil {
		t.Fatalf("NewSandbox failed: %v", err)
	}
	dir := t.TempDir()
	if _, err := sb.ResolveExisting(dir); !errors.Is(err, ErrEmptyAllowlist) {
		t.Fatalf("expected ErrEmptyAllowlist, got %v", err)
	}
	if _, err := sb.ResolveTarget(filepath.Join(dir, "new.txt")); !errors.Is(err, ErrEmptyAllowlist) {
		t.Fatalf("expected ErrEmptyAllowlist on target, got %v", err)
	}
}

func TestSandboxBlocksTraversalAndPrefixCollision(t *testing.T) {
	base := t.TempDir()
	allowed := filepath.Join(base, "vol1")
	evilSibling := filepath.Join(base, "vol1_evil")
	outside := filepath.Join(base, "etc")
	for _, d := range []string{allowed, evilSibling, outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	goodFile := filepath.Join(allowed, "movies", "demo.mkv")
	if err := os.MkdirAll(filepath.Dir(goodFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(goodFile, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	evilFile := filepath.Join(evilSibling, "secret.txt")
	if err := os.WriteFile(evilFile, []byte("evil"), 0o644); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(outside, "passwd")
	if err := os.WriteFile(outsideFile, []byte("root"), 0o644); err != nil {
		t.Fatal(err)
	}

	sb, err := NewSandbox([]string{allowed}, []string{filepath.Join(allowed, "movies")}, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Valid existing file inside allowlist
	if got, err := sb.ResolveExisting(goodFile); err != nil || got == "" {
		t.Fatalf("expected goodFile to resolve, got err=%v", err)
	}

	// Valid non-existent nested target inside allowlist
	newTarget := filepath.Join(allowed, "tv", "subdir", "clip.mkv")
	if _, err := sb.ResolveTarget(newTarget); err != nil {
		t.Fatalf("expected newTarget to resolve, got err=%v", err)
	}

	// Classic ../ traversal escape
	traversal := filepath.Join(allowed, "movies", "..", "..", "etc", "passwd")
	if _, err := sb.ResolveExisting(traversal); !errors.Is(err, ErrPathNotAllowed) {
		t.Fatalf("expected ErrPathNotAllowed for traversal, got %v", err)
	}
	traversalTarget := filepath.Join(allowed, "..", "etc", "new_evil")
	if _, err := sb.ResolveTarget(traversalTarget); !errors.Is(err, ErrPathNotAllowed) {
		t.Fatalf("expected ErrPathNotAllowed for traversal target, got %v", err)
	}

	// Prefix collision attack: vol1_evil must NEVER match vol1
	if _, err := sb.ResolveExisting(evilFile); !errors.Is(err, ErrPathNotAllowed) {
		t.Fatalf("expected ErrPathNotAllowed for prefix collision sibling, got %v", err)
	}
	if _, err := sb.ResolveTarget(filepath.Join(evilSibling, "new.txt")); !errors.Is(err, ErrPathNotAllowed) {
		t.Fatalf("expected ErrPathNotAllowed for prefix collision target, got %v", err)
	}

	// NUL byte & relative path rejection
	if _, err := sb.ResolveTarget(allowed + "\x00evil"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("expected ErrInvalidPath for NUL byte, got %v", err)
	}
	if _, err := sb.ResolveTarget("relative/file.txt"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("expected ErrInvalidPath for relative path, got %v", err)
	}

	// Protected source root check
	resolvedGood, _ := sb.ResolveExisting(goodFile)
	if !sb.IsProtectedSource(resolvedGood) {
		t.Fatalf("expected %s to be recognized as protected source", resolvedGood)
	}
	if sb.IsProtectedSource(newTarget) {
		t.Fatalf("expected %s not to be protected source", newTarget)
	}
}

func TestSandboxBlocksSymlinkEscape(t *testing.T) {
	base := t.TempDir()
	allowed := filepath.Join(base, "allowed")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(allowed, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secret, []byte("topsecret"), 0o644); err != nil {
		t.Fatal(err)
	}

	escapeLink := filepath.Join(allowed, "escape_dir")
	if err := os.Symlink(outside, escapeLink); err != nil {
		t.Skipf("symlink creation unavailable in current test environment: %v", err)
	}

	sb, err := NewSandbox([]string{allowed}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := sb.ResolveExisting(filepath.Join(escapeLink, "secret.txt")); !errors.Is(err, ErrPathNotAllowed) {
		t.Fatalf("expected symlink escape to be blocked, got %v", err)
	}
	if _, err := sb.ResolveTarget(filepath.Join(escapeLink, "new_drop.txt")); !errors.Is(err, ErrPathNotAllowed) {
		t.Fatalf("expected symlink escape target to be blocked, got %v", err)
	}
}

func TestSandboxPrivacyBlacklist(t *testing.T) {
	dir := t.TempDir()
	patterns := []string{
		`(?i)(^|[\\/ _-])(private|secret|password|credential|vault)($|[\\/ _-])`,
		`(?i)(个人照片|敏感凭证|隐私)`,
	}
	sb, err := NewSandbox([]string{dir}, nil, patterns)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		path    string
		blocked bool
	}{
		{filepath.Join(dir, "Movies", "Interstellar.mkv"), false},
		{filepath.Join(dir, "Courses", "Go_101.mp4"), false},
		{filepath.Join(dir, "Private", "tax_2026.pdf"), true},
		{filepath.Join(dir, "Docs", "my_secret", "keys.txt"), true},
		{filepath.Join(dir, "主库", "个人照片", "2026", "IMG_001.jpg"), true},
		{filepath.Join(dir, "主库", "敏感凭证", "id.pdf"), true},
	}

	for _, tc := range cases {
		hit, _ := sb.CheckPrivacy(tc.path)
		if hit != tc.blocked {
			t.Errorf("CheckPrivacy(%q) = %v, want %v", tc.path, hit, tc.blocked)
		}
	}
}
