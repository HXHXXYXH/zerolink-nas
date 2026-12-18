package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/HXHXXYXH/zerolink-nas/internal/audit"
	"github.com/HXHXXYXH/zerolink-nas/internal/bindmount"
	"github.com/HXHXXYXH/zerolink-nas/internal/config"
	"github.com/HXHXXYXH/zerolink-nas/internal/hardlink"
	"github.com/HXHXXYXH/zerolink-nas/internal/security"
	"github.com/HXHXXYXH/zerolink-nas/internal/server"
	"github.com/HXHXXYXH/zerolink-nas/web"
)

var (
	version = "0.1.0-dev"
	commit  = "local"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version", "-v", "--version":
			fmt.Printf("zerolink-nas %s (%s) %s/%s\n", version, commit, runtime.GOOS, runtime.GOARCH)
			return
		case "demo":
			if err := runDemo(os.Args[2:]); err != nil {
				fmt.Fprintf(os.Stderr, "demo error: %v\n", err)
				os.Exit(1)
			}
			return
		case "mount-ensure":
			if err := runMountEnsure(os.Args[2:]); err != nil {
				fmt.Fprintf(os.Stderr, "mount-ensure failed: %v\n", err)
				os.Exit(1)
			}
			return
		case "serve":
			if err := runServe(os.Args[2:]); err != nil {
				fmt.Fprintf(os.Stderr, "server error: %v\n", err)
				os.Exit(1)
			}
			return
		}
	}

	if err := runServe(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "server error: %v\n", err)
		os.Exit(1)
	}
}

func runMountEnsure(args []string) error {
	fs := flag.NewFlagSet("mount-ensure", flag.ExitOnError)
	cfgPath := fs.String("config", defaultConfigPath(), "path to config.json")
	_ = fs.Parse(args)

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	sandbox, err := security.NewSandbox(cfg.AllowlistRoots, cfg.ProtectedSourceRoots, cfg.PrivacyBlacklistPatterns)
	if err != nil {
		return err
	}
	aud, _ := audit.NewLogger(filepath.Join(cfg.DataDir, "audit.jsonl"), 100)
	bm := bindmount.NewManager(cfg.BindMount, sandbox, bindmount.ExecRunner{}, aud)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := bm.Ensure(ctx, "cron-ensure")
	if err != nil {
		return err
	}
	fmt.Println(res.Message)
	if len(res.Errors) > 0 {
		return fmt.Errorf("ensure completed with %d error(s): %v", len(res.Errors), res.Errors)
	}
	return nil
}

func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	cfgPath := fs.String("config", defaultConfigPath(), "path to config.json")
	listenOverride := fs.String("listen", "", "override listen address (e.g. 127.0.0.1:8780)")
	_ = fs.Parse(args)

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.LoadOrCreate(*cfgPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if *listenOverride != "" {
		cfg.ListenAddr = *listenOverride
	}

	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}

	sandbox, err := security.NewSandbox(cfg.AllowlistRoots, cfg.ProtectedSourceRoots, cfg.PrivacyBlacklistPatterns)
	if err != nil {
		return fmt.Errorf("init sandbox: %w", err)
	}
	authMgr, err := security.NewAuthManager(filepath.Join(cfg.DataDir, "auth.json"), cfg.Security)
	if err != nil {
		return fmt.Errorf("init auth: %w", err)
	}
	aud, err := audit.NewLogger(filepath.Join(cfg.DataDir, "audit.jsonl"), 500)
	if err != nil {
		return fmt.Errorf("init audit logger: %w", err)
	}

	hlEngine := hardlink.NewEngine(sandbox, nil, aud)
	inodeIns := hardlink.NewInspector(sandbox, nil, aud)
	bmMgr := bindmount.NewManager(cfg.BindMount, sandbox, bindmount.ExecRunner{}, aud)

	staticFS, err := web.StaticFS()
	if err != nil {
		return fmt.Errorf("load embedded web assets: %w", err)
	}

	app := server.NewApp(version, cfg, sandbox, authMgr, hlEngine, inodeIns, bmMgr, aud, staticFS)

	httpServer := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           app.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("ZeroLink-NAS listening",
			"addr", cfg.ListenAddr,
			"version", version,
			"bind_mode", cfg.BindMount.Mode,
			"setup_required", authMgr.NeedsSetup(),
		)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		return err
	case sig := <-sigCh:
		logger.Info("shutting down gracefully", "signal", sig.String())
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return httpServer.Shutdown(ctx)
	}
}

func defaultConfigPath() string {
	if env := os.Getenv("ZEROLINK_CONFIG"); env != "" {
		return env
	}
	return "./data/config.json"
}
