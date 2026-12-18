package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HXHXXYXH/zerolink-nas/internal/audit"
	"github.com/HXHXXYXH/zerolink-nas/internal/bindmount"
	"github.com/HXHXXYXH/zerolink-nas/internal/config"
	"github.com/HXHXXYXH/zerolink-nas/internal/hardlink"
	"github.com/HXHXXYXH/zerolink-nas/internal/security"
	"github.com/HXHXXYXH/zerolink-nas/web"
)

func TestServerEndToEndAuthHardLinkInodeAndMountsWorkflow(t *testing.T) {
	vol := t.TempDir()
	dataDir := filepath.Join(vol, ".data")
	srcDir := filepath.Join(vol, "MainLibrary", "Movies")
	dstDir := filepath.Join(vol, "MediaTV")
	_ = os.MkdirAll(srcDir, 0o755)
	_ = os.MkdirAll(dstDir, 0o755)
	_ = os.MkdirAll(dataDir, 0o755)

	sampleMovie := filepath.Join(srcDir, "SciFi.mkv")
	_ = os.WriteFile(sampleMovie, []byte("movie-bytes"), 0o644)

	cfg := config.Default()
	cfg.DataDir = dataDir
	cfg.AllowlistRoots = []string{vol}
	cfg.ProtectedSourceRoots = []string{filepath.Join(vol, "MainLibrary")}
	cfg.BindMount.Mode = config.BindMountModeHostHelper
	cfg.BindMount.MountsConfPath = filepath.Join(dataDir, "mounts.conf")
	cfg.BindMount.ProcMountsPath = filepath.Join(dataDir, "proc_mounts")
	cfg.BindMount.TriggerFilePath = filepath.Join(dataDir, ".reload_trigger")
	_ = os.WriteFile(cfg.BindMount.ProcMountsPath, []byte(""), 0o644)

	sb, err := security.NewSandbox(cfg.AllowlistRoots, cfg.ProtectedSourceRoots, cfg.PrivacyBlacklistPatterns)
	if err != nil {
		t.Fatal(err)
	}
	authMgr, err := security.NewAuthManager(filepath.Join(dataDir, "auth.json"), cfg.Security)
	if err != nil {
		t.Fatal(err)
	}
	aud, err := audit.NewLogger(filepath.Join(dataDir, "audit.jsonl"), 100)
	if err != nil {
		t.Fatal(err)
	}
	hl := hardlink.NewEngine(sb, nil, aud)
	ins := hardlink.NewInspector(sb, nil, aud)
	bm := bindmount.NewManager(cfg.BindMount, sb, nil, aud)
	staticFS, err := web.StaticFS()
	if err != nil {
		t.Fatal(err)
	}

	app := NewApp("0.1.0-test", cfg, sb, authMgr, hl, ins, bm, aud, staticFS)
	ts := httptest.NewServer(app.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	// 1. Static UI loads with strict CSP (no external CDN)
	resp, err := client.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "ZeroLink-NAS") {
		t.Fatalf("unexpected UI root response: status=%d", resp.StatusCode)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
		t.Fatalf("missing strict CSP header: %q", csp)
	}

	// 2. Protected API returns 428 Precondition Required before initial setup
	resp, err = client.Get(ts.URL + "/api/dashboard")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 before setup, got %d", resp.StatusCode)
	}

	// 3. Complete initial setup -> receives HttpOnly session cookie
	resp = postJSON(t, client, ts.URL+"/api/auth/setup", map[string]any{
		"username": "admin",
		"password": "ZeroLink#2026!",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("setup failed: status=%d", resp.StatusCode)
	}
	resp.Body.Close()

	// 4. Create Hard Link via HTTP API
	resp = postJSON(t, client, ts.URL+"/api/hardlinks", map[string]any{
		"sources":         []string{sampleMovie},
		"target_dir":      dstDir,
		"dry_run":         false,
		"conflict_policy": "skip",
		"structure_mode":  "flat",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("hardlink create failed: status=%d", resp.StatusCode)
	}
	var hlResp hardlink.CreateResponse
	_ = json.NewDecoder(resp.Body).Decode(&hlResp)
	resp.Body.Close()
	if hlResp.CreatedCount != 1 {
		t.Fatalf("expected CreatedCount=1, got %+v", hlResp)
	}

	// 5. Inspect Inode via HTTP API -> finds 2 peers (master + linked)
	resp = postJSON(t, client, ts.URL+"/api/inodes/inspect", map[string]any{
		"source_path": sampleMovie,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("inode inspect failed: status=%d", resp.StatusCode)
	}
	var insResp hardlink.InspectResult
	_ = json.NewDecoder(resp.Body).Decode(&insResp)
	resp.Body.Close()
	if insResp.Nlink != 2 || len(insResp.Peers) != 2 {
		t.Fatalf("expected nlink=2 and 2 peers, got %+v", insResp)
	}

	// 6. SafeUnlink secondary link via HTTP API
	resp = postJSON(t, client, ts.URL+"/api/inodes/unlink", map[string]any{
		"target_path":    filepath.Join(dstDir, "SciFi.mkv"),
		"expected_dev_id": insResp.DevID,
		"expected_inode":  insResp.Inode,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("safe unlink failed: status=%d", resp.StatusCode)
	}
	resp.Body.Close()

	// 7. Add Bind Mount rule via HTTP API
	resp = postJSON(t, client, ts.URL+"/api/mounts", map[string]any{
		"source": srcDir,
		"target": filepath.Join(dstDir, "Movies"),
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("add mount failed: status=%d", resp.StatusCode)
	}
	resp.Body.Close()

	// 7b. Create subfolder via POST /api/fs/mkdir (sandboxed)
	resp = postJSON(t, client, ts.URL+"/api/fs/mkdir", map[string]any{
		"parent": dstDir,
		"name":   "NewCollection",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("fs mkdir failed: status=%d", resp.StatusCode)
	}
	resp.Body.Close()

	// Reject traversal in mkdir name
	resp = postJSON(t, client, ts.URL+"/api/fs/mkdir", map[string]any{
		"parent": dstDir,
		"name":   "../escape",
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid mkdir name, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 8. Dashboard & Audit respond 200 OK and reflect hardlinks_created_count
	resp, err = client.Get(ts.URL + "/api/dashboard")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("dashboard failed: err=%v status=%d", err, resp.StatusCode)
	}
	var dash map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&dash)
	resp.Body.Close()
	if cnt, ok := dash["hardlinks_created_count"].(float64); !ok || int(cnt) != 1 {
		t.Fatalf("expected hardlinks_created_count=1, got %v", dash["hardlinks_created_count"])
	}

	// 9. Logout revokes cookie -> subsequent protected request gets 401
	resp = postJSON(t, client, ts.URL+"/api/auth/logout", map[string]any{})
	resp.Body.Close()
	resp, err = client.Get(ts.URL + "/api/dashboard")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", resp.StatusCode)
	}
}

func postJSON(t *testing.T, client *http.Client, url string, payload any) *http.Response {
	t.Helper()
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return resp
}
