package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/HXHXXYXH/zerolink-nas/internal/audit"
	"github.com/HXHXXYXH/zerolink-nas/internal/bindmount"
	"github.com/HXHXXYXH/zerolink-nas/internal/config"
	"github.com/HXHXXYXH/zerolink-nas/internal/fsutil"
	"github.com/HXHXXYXH/zerolink-nas/internal/hardlink"
	"github.com/HXHXXYXH/zerolink-nas/internal/security"
	"github.com/HXHXXYXH/zerolink-nas/internal/smb"
)

type ctxKey string

const ctxKeyUsername ctxKey = "username"

// App bundles all core ZeroLink-NAS services and serves the REST API + embedded Web UI.
type App struct {
	Version    string
	Config     *config.Config
	Sandbox    *security.Sandbox
	Auth       *security.AuthManager
	HardLink   *hardlink.Engine
	Inspector  *hardlink.Inspector
	BindMount  *bindmount.Manager
	Audit      *audit.Logger
	StaticFS   fs.FS
	mux        *http.ServeMux
}

// NewApp wires up HTTP routes for all Milestone 1 & Milestone 2 capabilities.
func NewApp(
	version string,
	cfg *config.Config,
	sandbox *security.Sandbox,
	auth *security.AuthManager,
	hl *hardlink.Engine,
	ins *hardlink.Inspector,
	bm *bindmount.Manager,
	aud *audit.Logger,
	staticFS fs.FS,
) *App {
	app := &App{
		Version:   version,
		Config:    cfg,
		Sandbox:   sandbox,
		Auth:      auth,
		HardLink:  hl,
		Inspector: ins,
		BindMount: bm,
		Audit:     aud,
		StaticFS:  staticFS,
		mux:       http.NewServeMux(),
	}
	app.registerRoutes()
	return app
}

// Handler returns the root http.Handler wrapped with security headers.
func (a *App) Handler() http.Handler {
	return a.securityHeadersMiddleware(a.mux)
}

func (a *App) registerRoutes() {
	// Public / Auth endpoints
	a.mux.HandleFunc("GET /api/health", a.handleHealth)
	a.mux.HandleFunc("GET /api/auth/status", a.handleAuthStatus)
	a.mux.HandleFunc("POST /api/auth/setup", a.handleAuthSetup)
	a.mux.HandleFunc("POST /api/auth/login", a.handleAuthLogin)
	a.mux.HandleFunc("POST /api/auth/logout", a.handleAuthLogout)

	// Authenticated API endpoints
	a.mux.Handle("POST /api/auth/password", a.requireAuth(http.HandlerFunc(a.handleChangePassword)))
	a.mux.Handle("GET /api/dashboard", a.requireAuth(http.HandlerFunc(a.handleDashboard)))
	a.mux.Handle("GET /api/config", a.requireAuth(http.HandlerFunc(a.handleGetConfig)))
	a.mux.Handle("GET /api/fs/list", a.requireAuth(http.HandlerFunc(a.handleFSList)))
	a.mux.Handle("GET /api/fs/same-device", a.requireAuth(http.HandlerFunc(a.handleFSSameDevice)))
	a.mux.Handle("POST /api/fs/mkdir", a.requireAuth(http.HandlerFunc(a.handleFSMkdir)))
	a.mux.Handle("POST /api/hardlinks", a.requireAuth(http.HandlerFunc(a.handleHardLinkCreate)))
	a.mux.Handle("POST /api/inodes/inspect", a.requireAuth(http.HandlerFunc(a.handleInodeInspect)))
	a.mux.Handle("POST /api/inodes/unlink", a.requireAuth(http.HandlerFunc(a.handleInodeUnlink)))

	a.mux.Handle("GET /api/mounts", a.requireAuth(http.HandlerFunc(a.handleMountsList)))
	a.mux.Handle("POST /api/mounts", a.requireAuth(http.HandlerFunc(a.handleMountsAdd)))
	a.mux.Handle("PATCH /api/mounts/{id}", a.requireAuth(http.HandlerFunc(a.handleMountsToggle)))
	a.mux.Handle("DELETE /api/mounts/{id}", a.requireAuth(http.HandlerFunc(a.handleMountsDelete)))
	a.mux.Handle("POST /api/mounts/{id}/mount", a.requireAuth(http.HandlerFunc(a.handleMountsMountOne)))
	a.mux.Handle("POST /api/mounts/{id}/umount", a.requireAuth(http.HandlerFunc(a.handleMountsUmountOne)))
	a.mux.Handle("POST /api/mounts/reload", a.requireAuth(http.HandlerFunc(a.handleMountsReload)))
	a.mux.Handle("POST /api/mounts/ensure", a.requireAuth(http.HandlerFunc(a.handleMountsEnsure)))
	a.mux.Handle("GET /api/mounts/hooks", a.requireAuth(http.HandlerFunc(a.handleMountsHooks)))

	a.mux.Handle("GET /api/smb/abe", a.requireAuth(http.HandlerFunc(a.handleSMBABE)))
	a.mux.Handle("GET /api/audit", a.requireAuth(http.HandlerFunc(a.handleAuditRecent)))

	// Embedded Web UI static file server with SPA fallback (zero external CDN dependencies)
	if a.StaticFS != nil {
		a.mux.Handle("/", a.staticSPAHandler(a.StaticFS))
	}
}

func (a *App) securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; img-src 'self' data:; connect-src 'self'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.Auth.NeedsSetup() {
			writeError(w, http.StatusPreconditionRequired, "setup_required", security.ErrSetupRequired.Error())
			return
		}
		cookie, err := r.Cookie(security.SessionCookieName)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthorized", security.ErrUnauthorized.Error())
			return
		}
		username, ok := a.Auth.ValidateSession(cookie.Value)
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", security.ErrUnauthorized.Error())
			return
		}
		ctx := context.WithValue(r.Context(), ctxKeyUsername, username)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"service":        "zerolink-nas",
		"version":        a.Version,
		"bind_mode":      a.Config.BindMount.Mode,
		"setup_required": a.Auth.NeedsSetup(),
		"timestamp":      time.Now().UTC().Format(time.RFC3339),
	})
}

func (a *App) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	setupReq := a.Auth.NeedsSetup()
	authed := false
	username := ""
	if !setupReq {
		if c, err := r.Cookie(security.SessionCookieName); err == nil {
			if u, ok := a.Auth.ValidateSession(c.Value); ok {
				authed = true
				username = u
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"setup_required": setupReq,
		"authenticated":  authed,
		"username":       username,
	})
}

func (a *App) handleAuthSetup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	token, err := a.Auth.SetupAdmin(body.Username, body.Password)
	if err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, security.ErrAlreadyInitialized) {
			code = http.StatusConflict
		}
		writeError(w, code, "setup_failed", err.Error())
		return
	}
	a.Auth.SetSessionCookie(w, token)
	if a.Audit != nil {
		_ = a.Audit.Record(audit.Event{
			Action:  "auth.setup",
			Actor:   body.Username,
			Status:  "ok",
			Message: "initial administrator password configured",
		})
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"authenticated": true,
		"message":       "administrator initialized",
	})
}

func (a *App) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	ip := extractClientIP(r)
	token, retryAfter, err := a.Auth.Login(ip, body.Username, body.Password)
	if err != nil {
		if a.Audit != nil {
			_ = a.Audit.Record(audit.Event{
				Action:  "auth.login",
				Actor:   body.Username,
				Status:  "error",
				Message: fmt.Sprintf("login failed from %s: %v", ip, err),
			})
		}
		switch {
		case errors.Is(err, security.ErrSetupRequired):
			writeError(w, http.StatusPreconditionRequired, "setup_required", err.Error())
		case errors.Is(err, security.ErrRateLimited):
			w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())+1))
			writeError(w, http.StatusTooManyRequests, "rate_limited", err.Error())
		default:
			writeError(w, http.StatusUnauthorized, "invalid_credentials", err.Error())
		}
		return
	}
	a.Auth.SetSessionCookie(w, token)
	if a.Audit != nil {
		_ = a.Audit.Record(audit.Event{
			Action:  "auth.login",
			Actor:   body.Username,
			Status:  "ok",
			Message: fmt.Sprintf("logged in from %s", ip),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true})
}

func (a *App) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(security.SessionCookieName); err == nil {
		a.Auth.Logout(c.Value)
	}
	a.Auth.ClearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
}

func (a *App) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	token, err := a.Auth.ChangePassword(body.CurrentPassword, body.NewPassword)
	if err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, security.ErrInvalidCredentials) {
			code = http.StatusUnauthorized
		}
		writeError(w, code, "password_change_failed", err.Error())
		return
	}
	a.Auth.SetSessionCookie(w, token)
	if a.Audit != nil {
		_ = a.Audit.Record(audit.Event{
			Action:  "auth.change_password",
			Actor:   actorFromCtx(r.Context()),
			Status:  "ok",
			Message: "administrator password updated; prior sessions revoked",
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (a *App) handleDashboard(w http.ResponseWriter, r *http.Request) {
	includeDisk := r.URL.Query().Get("include_disk") != "false"
	volumes := make([]fsutil.DiskUsage, 0)
	if includeDisk {
		seenDev := make(map[uint64]struct{})
		for _, root := range a.Sandbox.Roots() {
			du, err := fsutil.GetDiskUsage(root)
			if err != nil {
				continue
			}
			if _, dup := seenDev[du.DevID]; dup {
				continue
			}
			seenDev[du.DevID] = struct{}{}
			volumes = append(volumes, du)
		}
	}

	rules, _ := a.BindMount.ListRules()
	var mountedRO, warningRW, unmounted, disabled int
	for _, rule := range rules {
		if !rule.Enabled {
			disabled++
			continue
		}
		switch rule.State {
		case bindmount.StateMountedRO:
			mountedRO++
		case bindmount.StateWarningRW:
			warningRW++
		default:
			unmounted++
		}
	}

	var recent []audit.Event
	hardLinksCreated := 0
	if a.Audit != nil {
		recent = a.Audit.Recent(20)
		hardLinksCreated = a.Audit.HardLinksCreatedCount()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"version":                 a.Version,
		"bind_mode":               a.Config.BindMount.Mode,
		"volumes":                 volumes,
		"hardlinks_created_count": hardLinksCreated,
		"mounts_summary": map[string]int{
			"total":      len(rules),
			"mounted_ro": mountedRO,
			"warning_rw": warningRW,
			"unmounted":  unmounted,
			"disabled":   disabled,
		},
		"hooks":        a.BindMount.InspectHooks(),
		"recent_audit": recent,
	})
}

func (a *App) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"language":                   a.Config.Language,
		"allowlist_roots":            a.Sandbox.Roots(),
		"protected_source_roots":     a.Config.ProtectedSourceRoots,
		"target_presets":             a.Config.TargetPresets,
		"privacy_blacklist_patterns": a.Config.PrivacyBlacklistPatterns,
		"bind_mount_mode":            a.Config.BindMount.Mode,
		"mounts_conf_path":           a.Config.BindMount.MountsConfPath,
	})
}

func (a *App) handleFSList(w http.ResponseWriter, r *http.Request) {
	dirPath := r.URL.Query().Get("path")
	if dirPath == "" {
		roots := a.Sandbox.Roots()
		if len(roots) == 0 {
			writeError(w, http.StatusForbidden, "empty_allowlist", security.ErrEmptyAllowlist.Error())
			return
		}
		dirPath = roots[0]
	}
	entries, dirMeta, err := a.HardLink.ListDirectory(dirPath, a.BindMount.ActiveTargets())
	if err != nil {
		writePathErr(w, err)
		return
	}
	parent := ""
	candParent := filepath.Dir(dirMeta.Path)
	if candParent != dirMeta.Path {
		if resolvedParent, pErr := a.Sandbox.ResolveExisting(candParent); pErr == nil {
			parent = resolvedParent
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":      dirMeta.Path,
		"parent":    parent,
		"separator": string(os.PathSeparator),
		"dev_id":    dirMeta.DevID,
		"entries":   entries,
	})
}

func (a *App) handleFSMkdir(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Parent string `json:"parent"`
		Name   string `json:"name"`
		Path   string `json:"path"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	target := strings.TrimSpace(body.Path)
	if target == "" {
		name := strings.TrimSpace(body.Name)
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
			writeError(w, http.StatusBadRequest, "invalid_name", "folder name must be a single valid directory segment")
			return
		}
		parent := strings.TrimSpace(body.Parent)
		if parent == "" {
			writeError(w, http.StatusBadRequest, "bad_request", "either path or parent+name is required")
			return
		}
		target = filepath.Join(parent, name)
	}

	resolved, err := a.Sandbox.ResolveTarget(target)
	if err != nil {
		writePathErr(w, err)
		return
	}
	if err := os.MkdirAll(resolved, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, "mkdir_failed", err.Error())
		return
	}
	if a.Audit != nil {
		_ = a.Audit.Record(audit.Event{
			Action:     "fs.mkdir",
			Actor:      actorFromCtx(r.Context()),
			TargetPath: resolved,
			Status:     "ok",
			Message:    "created directory inside sandbox",
		})
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"path": resolved,
	})
}

func (a *App) handleFSSameDevice(w http.ResponseWriter, r *http.Request) {
	src := r.URL.Query().Get("source")
	dst := r.URL.Query().Get("target")
	same, srcDev, dstDev, err := a.HardLink.CheckSameDevice(src, dst)
	if err != nil {
		writePathErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"same_device":   same,
		"source_dev_id": srcDev,
		"target_dev_id": dstDev,
	})
}

func (a *App) handleHardLinkCreate(w http.ResponseWriter, r *http.Request) {
	var req hardlink.CreateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	req.Actor = actorFromCtx(r.Context())
	resp, err := a.HardLink.Create(req)
	if err != nil {
		writePathErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (a *App) handleInodeInspect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SourcePath  string   `json:"source_path"`
		SearchRoots []string `json:"search_roots,omitempty"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	res, err := a.Inspector.Inspect(r.Context(), body.SourcePath, body.SearchRoots, a.BindMount.ActiveTargets())
	if err != nil {
		writePathErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *App) handleInodeUnlink(w http.ResponseWriter, r *http.Request) {
	var req hardlink.UnlinkRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	req.ActiveBindTargets = a.BindMount.ActiveTargets()
	req.Actor = actorFromCtx(r.Context())
	res, err := a.Inspector.SafeUnlink(req)
	if err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, security.ErrPathNotAllowed) || errors.Is(err, hardlink.ErrProtectedSource) ||
			errors.Is(err, hardlink.ErrLastRemainingLink) || errors.Is(err, hardlink.ErrInsideBindMount) {
			code = http.StatusForbidden
		} else if errors.Is(err, hardlink.ErrInodeMismatch) {
			code = http.StatusConflict
		}
		writeError(w, code, "unlink_rejected", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *App) handleMountsList(w http.ResponseWriter, r *http.Request) {
	rules, err := a.BindMount.ListRules()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "mounts_list_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mode":  a.Config.BindMount.Mode,
		"rules": rules,
	})
}

func (a *App) handleMountsAdd(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Source  string `json:"source"`
		Target  string `json:"target"`
		Enabled *bool  `json:"enabled"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	rule, err := a.BindMount.AddRule(body.Source, body.Target, enabled, actorFromCtx(r.Context()))
	if err != nil {
		writePathErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rule)
}

func (a *App) handleMountsToggle(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	rule, err := a.BindMount.SetRuleEnabled(id, body.Enabled, actorFromCtx(r.Context()))
	if err != nil {
		writeError(w, http.StatusBadRequest, "toggle_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (a *App) handleMountsDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	umount := r.URL.Query().Get("umount") != "false"
	removed, err := a.BindMount.DeleteRule(r.Context(), id, umount, actorFromCtx(r.Context()))
	if err != nil {
		writeError(w, http.StatusBadRequest, "delete_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, removed)
}

func (a *App) handleMountsMountOne(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	res, err := a.BindMount.MountRule(r.Context(), id, actorFromCtx(r.Context()))
	if err != nil {
		writeError(w, http.StatusBadRequest, "mount_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *App) handleMountsUmountOne(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	res, err := a.BindMount.UmountRule(r.Context(), id, actorFromCtx(r.Context()))
	if err != nil {
		writeError(w, http.StatusBadRequest, "umount_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *App) handleMountsReload(w http.ResponseWriter, r *http.Request) {
	res, err := a.BindMount.Reload(r.Context(), actorFromCtx(r.Context()))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "reload_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *App) handleMountsEnsure(w http.ResponseWriter, r *http.Request) {
	res, err := a.BindMount.Ensure(r.Context(), actorFromCtx(r.Context()))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "ensure_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *App) handleMountsHooks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.BindMount.InspectHooks())
}

func (a *App) handleSMBABE(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, smb.InspectABEFile(a.Config.SMB.SMBConfPath))
}

func (a *App) handleAuditRecent(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 500 {
			limit = n
		}
	}
	var events []audit.Event
	if a.Audit != nil {
		events = a.Audit.Recent(limit)
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}

func (a *App) staticSPAHandler(staticFS fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(staticFS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clean := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if clean == "" || clean == "." {
			fileServer.ServeHTTP(w, r)
			return
		}
		if f, err := staticFS.Open(clean); err == nil {
			_ = f.Close()
			fileServer.ServeHTTP(w, r)
			return
		}
		// SPA fallback to index.html for client-side routes (never for /api/*)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, http.StatusNotFound, "not_found", "api endpoint not found")
			return
		}
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/"
		fileServer.ServeHTTP(w, r2)
	})
}

func writePathErr(w http.ResponseWriter, err error) {
	code := http.StatusBadRequest
	errCode := "invalid_request"
	switch {
	case errors.Is(err, security.ErrPathNotAllowed),
		errors.Is(err, security.ErrEmptyAllowlist),
		errors.Is(err, security.ErrPrivacyBlocked):
		code = http.StatusForbidden
		errCode = "forbidden"
	}
	writeError(w, code, errCode, err.Error())
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{
			"code":    code,
			"message": msg,
		},
	})
}

func decodeJSON(r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20) // 1 MiB limit
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("invalid JSON payload: %w", err)
	}
	return nil
}

func actorFromCtx(ctx context.Context) string {
	if u, ok := ctx.Value(ctxKeyUsername).(string); ok {
		return u
	}
	return "unknown"
}

func extractClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
