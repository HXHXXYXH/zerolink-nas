package security

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/HXHXXYXH/zerolink-nas/internal/config"
)

const (
	SessionCookieName = "zerolink_session"
	minPasswordLength = 8
	maxActiveSessions = 256
)

var (
	ErrSetupRequired      = errors.New("initial administrator setup required")
	ErrAlreadyInitialized = errors.New("administrator account already initialized")
	ErrInvalidCredentials = errors.New("invalid username or password")
	ErrWeakPassword       = errors.New("password must be at least 8 characters long")
	ErrRateLimited        = errors.New("too many failed login attempts; please try again later")
	ErrUnauthorized       = errors.New("authentication required")
)

type argon2Params struct {
	Time    uint32
	Memory  uint32 // KiB
	Threads uint8
	KeyLen  uint32
	SaltLen uint32
}

var defaultArgon2Params = argon2Params{
	Time:    3,
	Memory:  64 * 1024, // 64 MiB (OWASP recommended minimum for Argon2id)
	Threads: 4,
	KeyLen:  32,
	SaltLen: 16,
}

type persistedAuth struct {
	Username     string    `json:"username"`
	PasswordHash string    `json:"password_hash"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type sessionRecord struct {
	Username  string
	CreatedAt time.Time
	ExpiresAt time.Time
}

type loginAttemptState struct {
	Failures    int
	LockedUntil time.Time
	LastFailure time.Time
}

// AuthManager handles first-boot admin setup, Argon2id password verification,
// HttpOnly session tokens, and per-IP brute-force rate limiting.
type AuthManager struct {
	mu          sync.Mutex
	storePath   string
	cfg         config.SecurityConfig
	hashParams  argon2Params
	nowFunc     func() time.Time
	credentials *persistedAuth
	sessions    map[string]sessionRecord
	attempts    map[string]*loginAttemptState
}

// NewAuthManager initializes the AuthManager and loads persisted admin credentials if present.
func NewAuthManager(storePath string, cfg config.SecurityConfig) (*AuthManager, error) {
	return newAuthManagerWithParams(storePath, cfg, defaultArgon2Params, time.Now)
}

func newAuthManagerWithParams(
	storePath string,
	cfg config.SecurityConfig,
	params argon2Params,
	nowFunc func() time.Time,
) (*AuthManager, error) {
	if cfg.SessionTTLHours <= 0 {
		cfg.SessionTTLHours = 24
	}
	if cfg.LoginMaxAttempts <= 0 {
		cfg.LoginMaxAttempts = 5
	}
	if cfg.LoginLockoutMinutes <= 0 {
		cfg.LoginLockoutMinutes = 15
	}
	if nowFunc == nil {
		nowFunc = time.Now
	}

	am := &AuthManager{
		storePath:  storePath,
		cfg:        cfg,
		hashParams: params,
		nowFunc:    nowFunc,
		sessions:   make(map[string]sessionRecord),
		attempts:   make(map[string]*loginAttemptState),
	}

	if storePath != "" {
		if err := am.load(); err != nil {
			return nil, err
		}
	}
	return am, nil
}

func (a *AuthManager) load() error {
	raw, err := os.ReadFile(a.storePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read auth store: %w", err)
	}
	var cred persistedAuth
	if err := json.Unmarshal(raw, &cred); err != nil {
		return fmt.Errorf("parse auth store: %w", err)
	}
	if strings.TrimSpace(cred.Username) != "" && strings.TrimSpace(cred.PasswordHash) != "" {
		a.credentials = &cred
	}
	return nil
}

func (a *AuthManager) saveLocked() error {
	if a.storePath == "" || a.credentials == nil {
		return nil
	}
	dir := filepath.Dir(a.storePath)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create auth store dir: %w", err)
	}
	data, err := json.MarshalIndent(a.credentials, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".auth-*.tmp")
	if err != nil {
		return err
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
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, a.storePath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// NeedsSetup returns true until the initial administrator password has been configured.
func (a *AuthManager) NeedsSetup() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.credentials == nil
}

// SetupAdmin creates the initial administrator credentials and returns a logged-in session token.
func (a *AuthManager) SetupAdmin(username, password string) (string, error) {
	if len(password) < minPasswordLength {
		return "", ErrWeakPassword
	}
	return a.setupAdminInternal(username, password)
}

// SetupDemoAdmin initializes a local isolated demo account without enforcing production
// password length rules (e.g. demo password "123"). Never exposed over HTTP.
func (a *AuthManager) SetupDemoAdmin(username, password string) (string, error) {
	if strings.TrimSpace(password) == "" {
		return "", ErrWeakPassword
	}
	return a.setupAdminInternal(username, password)
}

func (a *AuthManager) setupAdminInternal(username, password string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.credentials != nil {
		return "", ErrAlreadyInitialized
	}
	username = strings.TrimSpace(username)
	if username == "" {
		username = "admin"
	}

	encoded, err := hashPasswordArgon2id(password, a.hashParams)
	if err != nil {
		return "", err
	}
	a.credentials = &persistedAuth{
		Username:     username,
		PasswordHash: encoded,
		UpdatedAt:    a.nowFunc().UTC(),
	}
	if err := a.saveLocked(); err != nil {
		a.credentials = nil
		return "", err
	}
	return a.issueSessionLocked(username)
}

// Login authenticates credentials with per-IP lockout rate limiting and issues a session token.
func (a *AuthManager) Login(clientIP, username, password string) (string, time.Duration, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.credentials == nil {
		return "", 0, ErrSetupRequired
	}
	now := a.nowFunc().UTC()

	state := a.attempts[clientIP]
	if state != nil && now.Before(state.LockedUntil) {
		return "", state.LockedUntil.Sub(now), ErrRateLimited
	}

	userMatch := subtle.ConstantTimeCompare([]byte(strings.TrimSpace(username)), []byte(a.credentials.Username)) == 1
	passMatch, err := verifyPasswordArgon2id(password, a.credentials.PasswordHash)
	if err != nil || !userMatch || !passMatch {
		if state == nil {
			state = &loginAttemptState{}
			a.attempts[clientIP] = state
		}
		if !state.LockedUntil.IsZero() && now.After(state.LockedUntil) {
			state.Failures = 0
			state.LockedUntil = time.Time{}
		}
		state.Failures++
		state.LastFailure = now
		if state.Failures >= a.cfg.LoginMaxAttempts {
			lockDur := time.Duration(a.cfg.LoginLockoutMinutes) * time.Minute
			state.LockedUntil = now.Add(lockDur)
			return "", lockDur, ErrRateLimited
		}
		return "", 0, ErrInvalidCredentials
	}

	// Successful login resets failure counter for this IP.
	delete(a.attempts, clientIP)

	token, err := a.issueSessionLocked(a.credentials.Username)
	if err != nil {
		return "", 0, err
	}
	return token, 0, nil
}

// ChangePassword verifies currentPassword, updates the Argon2id hash, and revokes all active sessions.
func (a *AuthManager) ChangePassword(currentPassword, newPassword string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.credentials == nil {
		return "", ErrSetupRequired
	}
	ok, err := verifyPasswordArgon2id(currentPassword, a.credentials.PasswordHash)
	if err != nil || !ok {
		return "", ErrInvalidCredentials
	}
	if len(newPassword) < minPasswordLength {
		return "", ErrWeakPassword
	}

	encoded, err := hashPasswordArgon2id(newPassword, a.hashParams)
	if err != nil {
		return "", err
	}
	old := *a.credentials
	a.credentials.PasswordHash = encoded
	a.credentials.UpdatedAt = a.nowFunc().UTC()
	if err := a.saveLocked(); err != nil {
		*a.credentials = old
		return "", err
	}

	// Invalidate all existing sessions and issue one fresh session for the caller.
	a.sessions = make(map[string]sessionRecord)
	return a.issueSessionLocked(a.credentials.Username)
}

// ValidateSession verifies a session cookie token and returns the authenticated username.
func (a *AuthManager) ValidateSession(token string) (string, bool) {
	if strings.TrimSpace(token) == "" {
		return "", false
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	rec, ok := a.sessions[token]
	if !ok {
		return "", false
	}
	if a.nowFunc().UTC().After(rec.ExpiresAt) {
		delete(a.sessions, token)
		return "", false
	}
	return rec.Username, true
}

// Logout revokes the given session token.
func (a *AuthManager) Logout(token string) {
	if token == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.sessions, token)
}

// SetSessionCookie writes an HttpOnly SameSite=Lax cookie to the HTTP response.
func (a *AuthManager) SetSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   a.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   a.cfg.SessionTTLHours * 3600,
	})
}

// ClearSessionCookie instructs the browser to discard the session cookie.
func (a *AuthManager) ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   a.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (a *AuthManager) issueSessionLocked(username string) (string, error) {
	now := a.nowFunc().UTC()
	// Prune expired sessions first.
	for tok, rec := range a.sessions {
		if now.After(rec.ExpiresAt) {
			delete(a.sessions, tok)
		}
	}
	// Evict oldest session if capped.
	if len(a.sessions) >= maxActiveSessions {
		var oldestTok string
		var oldestTime time.Time
		for tok, rec := range a.sessions {
			if oldestTok == "" || rec.CreatedAt.Before(oldestTime) {
				oldestTok = tok
				oldestTime = rec.CreatedAt
			}
		}
		if oldestTok != "" {
			delete(a.sessions, oldestTok)
		}
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate session token: %w", err)
	}
	token := hex.EncodeToString(raw)
	a.sessions[token] = sessionRecord{
		Username:  username,
		CreatedAt: now,
		ExpiresAt: now.Add(time.Duration(a.cfg.SessionTTLHours) * time.Hour),
	}
	return token, nil
}

// hashPasswordArgon2id encodes an Argon2id hash in standard PHC string format:
// $argon2id$v=19$m=<memory>,t=<time>,p=<threads>$<b64salt>$<b64hash>
func hashPasswordArgon2id(password string, p argon2Params) (string, error) {
	salt := make([]byte, p.SaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	hash := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, p.KeyLen)
	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Hash := base64.RawStdEncoding.EncodeToString(hash)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.Memory, p.Time, p.Threads, b64Salt, b64Hash), nil
}

func verifyPasswordArgon2id(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("unsupported password hash format")
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errors.New("unsupported argon2 version")
	}

	var memory, iterations uint32
	var threads uint8
	for _, kv := range strings.Split(parts[3], ",") {
		pair := strings.SplitN(kv, "=", 2)
		if len(pair) != 2 {
			continue
		}
		v, err := strconv.ParseUint(pair[1], 10, 32)
		if err != nil {
			return false, err
		}
		switch pair[0] {
		case "m":
			memory = uint32(v)
		case "t":
			iterations = uint32(v)
		case "p":
			threads = uint8(v)
		}
	}
	if memory == 0 || iterations == 0 || threads == 0 {
		return false, errors.New("invalid argon2 parameters")
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, err
	}
	expectedHash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, err
	}

	computed := argon2.IDKey([]byte(password), salt, iterations, memory, threads, uint32(len(expectedHash)))
	return subtle.ConstantTimeCompare(computed, expectedHash) == 1, nil
}
