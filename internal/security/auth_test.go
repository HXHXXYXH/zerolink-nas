package security

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HXHXXYXH/zerolink-nas/internal/config"
)

func testFastArgon2Params() argon2Params {
	return argon2Params{
		Time:    1,
		Memory:  8 * 1024,
		Threads: 1,
		KeyLen:  32,
		SaltLen: 16,
	}
}

func TestAuthLifecycleRateLimitAndPersistence(t *testing.T) {
	dir := t.TempDir()
	storePath := filepath.Join(dir, "auth.json")
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	secCfg := config.SecurityConfig{
		SessionTTLHours:     2,
		LoginMaxAttempts:    3,
		LoginLockoutMinutes: 10,
	}

	am, err := newAuthManagerWithParams(storePath, secCfg, testFastArgon2Params(), clock)
	if err != nil {
		t.Fatal(err)
	}
	if !am.NeedsSetup() {
		t.Fatal("expected NeedsSetup=true before initialization")
	}

	// Reject short password
	if _, err := am.SetupAdmin("admin", "short"); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("expected ErrWeakPassword, got %v", err)
	}

	// Setup admin
	tok, err := am.SetupAdmin("admin", "StrongPass#2026")
	if err != nil {
		t.Fatalf("SetupAdmin failed: %v", err)
	}
	if am.NeedsSetup() {
		t.Fatal("expected NeedsSetup=false after SetupAdmin")
	}
	if !strings.HasPrefix(am.credentials.PasswordHash, "$argon2id$v=19$") {
		t.Fatalf("expected Argon2id PHC hash, got %s", am.credentials.PasswordHash)
	}
	if u, ok := am.ValidateSession(tok); !ok || u != "admin" {
		t.Fatalf("expected valid session for admin, got ok=%v user=%q", ok, u)
	}

	// Prevent re-initialization
	if _, err := am.SetupAdmin("attacker", "AnotherPass#2026"); !errors.Is(err, ErrAlreadyInitialized) {
		t.Fatalf("expected ErrAlreadyInitialized, got %v", err)
	}

	// Reload persisted auth from disk
	am2, err := newAuthManagerWithParams(storePath, secCfg, testFastArgon2Params(), clock)
	if err != nil {
		t.Fatal(err)
	}
	if am2.NeedsSetup() {
		t.Fatal("expected reloaded AuthManager to be initialized")
	}

	// Rate limit after 3 failures
	for i := 1; i <= 2; i++ {
		if _, _, err := am2.Login("192.168.1.50", "admin", "wrong-pass"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("attempt %d: expected ErrInvalidCredentials, got %v", i, err)
		}
	}
	if _, retryAfter, err := am2.Login("192.168.1.50", "admin", "wrong-pass"); !errors.Is(err, ErrRateLimited) || retryAfter <= 0 {
		t.Fatalf("attempt 3: expected ErrRateLimited with positive retryAfter, got err=%v retry=%v", err, retryAfter)
	}

	// Even correct password is blocked during lockout window for that IP
	if _, _, err := am2.Login("192.168.1.50", "admin", "StrongPass#2026"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("expected locked IP to stay rate-limited, got %v", err)
	}

	// Advance clock past lockout window -> login succeeds
	now = now.Add(11 * time.Minute)
	sessionTok, _, err := am2.Login("192.168.1.50", "admin", "StrongPass#2026")
	if err != nil {
		t.Fatalf("expected login success after lockout expiry, got %v", err)
	}
	if _, ok := am2.ValidateSession(sessionTok); !ok {
		t.Fatal("expected valid session after login")
	}

	// Change password revokes previous sessions
	newTok, err := am2.ChangePassword("StrongPass#2026", "NewStrongPass#99")
	if err != nil {
		t.Fatalf("ChangePassword failed: %v", err)
	}
	if _, ok := am2.ValidateSession(sessionTok); ok {
		t.Fatal("expected old session to be revoked after password change")
	}
	if _, ok := am2.ValidateSession(newTok); !ok {
		t.Fatal("expected new session to be valid")
	}

	// Session expires after TTL
	now = now.Add(3 * time.Hour)
	if _, ok := am2.ValidateSession(newTok); ok {
		t.Fatal("expected session to expire after TTL")
	}
}
