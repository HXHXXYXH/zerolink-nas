package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/HXHXXYXH/zerolink-nas/internal/audit"
	"github.com/HXHXXYXH/zerolink-nas/internal/config"
	"github.com/HXHXXYXH/zerolink-nas/internal/security"
)

const (
	demoDefaultUser = "admin"
	demoDefaultPass = "ZeroLinkDemo2026"
)

func runDemo(args []string) error {
	fs := flag.NewFlagSet("demo", flag.ExitOnError)
	port := fs.Int("port", 8780, "local HTTP port for the portable demo")
	dirFlag := fs.String("dir", "", "directory for the isolated demo sandbox (defaults to ./zerolink-demo-workspace)")
	openBrowser := fs.Bool("open", true, "automatically open Web UI in default browser")
	freshSetup := fs.Bool("fresh-setup", false, "skip preset demo password to experience first-boot admin setup")
	reset := fs.Bool("reset", false, "wipe and recreate the demo workspace before starting")
	_ = fs.Parse(args)

	demoRoot := strings.TrimSpace(*dirFlag)
	if demoRoot == "" {
		exe, err := os.Executable()
		if err == nil {
			demoRoot = filepath.Join(filepath.Dir(exe), "zerolink-demo-workspace")
		} else {
			demoRoot = "./zerolink-demo-workspace"
		}
	}
	absRoot, err := filepath.Abs(demoRoot)
	if err != nil {
		return fmt.Errorf("resolve demo dir: %w", err)
	}

	if *reset {
		_ = os.RemoveAll(absRoot)
	}

	cfgPath, volDir, err := prepareDemoWorkspace(absRoot, *port, *freshSetup)
	if err != nil {
		return fmt.Errorf("prepare demo workspace: %w", err)
	}

	url := fmt.Sprintf("http://127.0.0.1:%d", *port)
	fmt.Println("================================================================")
	fmt.Printf("  ZeroLink-NAS Portable Sandbox Demo (%s)\n", version)
	fmt.Println("================================================================")
	fmt.Printf("  Web UI URL  : %s\n", url)
	if *freshSetup {
		fmt.Println("  Auth Mode   : First-Boot Admin Setup (create password in browser)")
	} else {
		fmt.Printf("  Demo Login  : %s / %s\n", demoDefaultUser, demoDefaultPass)
	}
	fmt.Printf("  Demo Volume : %s\n", volDir)
	fmt.Println("  Safety Note : 100% isolated sandbox — will NEVER touch your real NAS files.")
	fmt.Println("  Press Ctrl+C to stop.")
	fmt.Println("================================================================")

	if *openBrowser {
		go func() {
			time.Sleep(900 * time.Millisecond)
			openSystemBrowser(url)
		}()
	}

	return runServe([]string{"--config", cfgPath})
}

func prepareDemoWorkspace(absRoot string, port int, freshSetup bool) (string, string, error) {
	volDir := filepath.Join(absRoot, "DataVol1")
	dataDir := filepath.Join(absRoot, "data")
	cfgPath := filepath.Join(dataDir, "config.json")

	mainLib := filepath.Join(volDir, "MainLibrary")
	moviesDir := filepath.Join(mainLib, "Movies")
	coursesDir := filepath.Join(mainLib, "Courses", "Go_Systems_Programming")
	softwareDir := filepath.Join(mainLib, "Software")
	privateDir := filepath.Join(mainLib, "Private")
	photosDir := filepath.Join(mainLib, "个人照片")
	sharedDir := filepath.Join(volDir, "Shared", "FromMain")
	tvDir := filepath.Join(volDir, "MediaTV")
	rcKDir := filepath.Join(dataDir, "rcK.d")

	for _, d := range []string{
		moviesDir, coursesDir, softwareDir, privateDir, photosDir,
		sharedDir, tvDir, rcKDir,
		filepath.Join(tvDir, "Movies_RO"),
		filepath.Join(sharedDir, "Courses_RO"),
		filepath.Join(sharedDir, "Software_Pending"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return "", "", err
		}
	}

	sampleFiles := map[string]string{
		filepath.Join(moviesDir, "Interstellar_4K_HDR.mkv"):            strings.Repeat("ZEROLINK-DEMO-4K-STREAM-", 2048),
		filepath.Join(moviesDir, "Dune_Part_Two_Remux.mkv"):            strings.Repeat("ZEROLINK-DEMO-DUNE-STREAM-", 1536),
		filepath.Join(moviesDir, "Blade_Runner_2049.mkv"):              strings.Repeat("ZEROLINK-DEMO-BR2049-", 1024),
		filepath.Join(coursesDir, "README.md"):                         "# Go Systems Programming\nZero-extra-storage demo course folder.\n",
		filepath.Join(coursesDir, "01_Introduction.mp4"):               strings.Repeat("DEMO-LESSON-01-", 512),
		filepath.Join(coursesDir, "02_Linux_VFS_Bind_Mount.mp4"):       strings.Repeat("DEMO-LESSON-02-", 768),
		filepath.Join(softwareDir, "NAS_Toolkit_v2.4.zip"):             strings.Repeat("DEMO-SOFTWARE-ARCHIVE-", 640),
		filepath.Join(privateDir, "Tax_Return_2026_Demo.pdf"):          "Simulated private document to test Privacy Blacklist 2nd confirmation.\n",
		filepath.Join(photosDir, "2026_家庭旅行合影.jpg"):               "Simulated personal photo to test Chinese privacy blacklist protection.\n",
	}
	for p, content := range sampleFiles {
		if _, err := os.Stat(p); os.IsNotExist(err) {
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				return "", "", err
			}
		}
	}

	// Pre-create 1 real hard link so users immediately see an interactive `Shared · 2` nlink badge!
	demoMovieSrc := filepath.Join(moviesDir, "Interstellar_4K_HDR.mkv")
	demoMovieLink := filepath.Join(tvDir, "Interstellar_4K_HDR.mkv")
	if _, err := os.Lstat(demoMovieLink); os.IsNotExist(err) {
		_ = os.Link(demoMovieSrc, demoMovieLink)
	}

	// Simulated mounts.conf + /proc/mounts showcasing Mounted (RO), Warning: RW!, Unmounted, and #DISABLED#
	mountsConfPath := filepath.Join(dataDir, "mounts.conf")
	procMountsPath := filepath.Join(dataDir, "proc_mounts")
	smbConfPath := filepath.Join(dataDir, "smb.conf")
	crontabPath := filepath.Join(dataDir, "crontab")

	roMoviesTarget := filepath.Join(tvDir, "Movies_RO")
	roCoursesTarget := filepath.Join(sharedDir, "Courses_RO")
	rwWarnTarget := filepath.Join(sharedDir, "Docs_RW_Demo")
	unmountedTarget := filepath.Join(sharedDir, "Software_Pending")
	disabledTarget := filepath.Join(sharedDir, "Archive_Disabled")

	if _, err := os.Stat(mountsConfPath); os.IsNotExist(err) {
		mountsConf := fmt.Sprintf(
			"# ZeroLink-NAS Portable Demo mounts.conf (Format: SOURCE|TARGET)\n"+
				"%s|%s\n"+
				"%s|%s\n"+
				"%s|%s\n"+
				"%s|%s\n"+
				"#DISABLED# %s|%s\n",
			moviesDir, roMoviesTarget,
			filepath.Join(mainLib, "Courses"), roCoursesTarget,
			softwareDir, rwWarnTarget,
			softwareDir, unmountedTarget,
			moviesDir, disabledTarget,
		)
		if err := os.WriteFile(mountsConfPath, []byte(mountsConf), 0o644); err != nil {
			return "", "", err
		}
	}

	if _, err := os.Stat(procMountsPath); os.IsNotExist(err) {
		procText := fmt.Sprintf(
			"/dev/mapper/cachedev1 %s ext4 ro,relatime,errors=remount-ro 0 0\n"+
				"/dev/mapper/cachedev1 %s ext4 ro,noatime 0 0\n"+
				"/dev/mapper/cachedev1 %s ext4 rw,relatime,errors=remount-ro 0 0\n",
			toProcPath(roMoviesTarget),
			toProcPath(roCoursesTarget),
			toProcPath(rwWarnTarget),
		)
		if err := os.WriteFile(procMountsPath, []byte(procText), 0o644); err != nil {
			return "", "", err
		}
	}

	if _, err := os.Stat(smbConfPath); os.IsNotExist(err) {
		smbConf := `[global]
workgroup = WORKGROUP
server string = ZeroLink Demo NAS
access based share enum = yes

[MainLibrary]
path = /share/CACHEDEV1_DATA/MainLibrary
read only = no
guest ok = no
access based share enum = yes

[Shared]
path = /share/CACHEDEV1_DATA/Shared
read only = no
guest ok = no
access based share enum = yes

[MediaTV]
path = /share/CACHEDEV1_DATA/MediaTV
read only = yes
guest ok = no
access based share enum = yes

[Public]
path = /share/CACHEDEV1_DATA/Public
read only = no
guest ok = no
invalid users = "guest","tv"
access based share enum = yes
`
		if err := os.WriteFile(smbConfPath, []byte(smbConf), 0o644); err != nil {
			return "", "", err
		}
	}

	if _, err := os.Stat(crontabPath); os.IsNotExist(err) {
		cron := "*/2 * * * * ZEROLINK_DATA_DIR=/share/CACHEDEV2_DATA/zerolink /bin/sh /share/CACHEDEV2_DATA/zerolink/zerolink-host-helper.sh ensure >/dev/null 2>&1\n"
		_ = os.WriteFile(crontabPath, []byte(cron), 0o644)
	}
	hookPath := filepath.Join(rcKDir, "K01zerolink_bind_umount")
	if _, err := os.Stat(hookPath); os.IsNotExist(err) {
		_ = os.WriteFile(hookPath, []byte("#!/bin/sh\n/bin/sh /share/CACHEDEV2_DATA/zerolink/zerolink-host-helper.sh umount\n"), 0o755)
	}

	cfg := config.Default()
	cfg.ListenAddr = fmt.Sprintf("127.0.0.1:%d", port)
	cfg.DataDir = dataDir
	cfg.AllowlistRoots = []string{volDir}
	cfg.ProtectedSourceRoots = []string{mainLib}
	cfg.TargetPresets = []config.TargetPreset{
		{
			ID:          "shared-ro",
			Name:        "Shared Read-Only (共用共享)",
			Path:        sharedDir,
			Description: "Family / team read-only reception directory",
		},
		{
			ID:          "media-tv",
			Name:        "Living Room TV (客厅影音)",
			Path:        tvDir,
			Description: "Pure read-only smart TV media entry",
		},
	}
	cfg.BindMount = config.BindMountConfig{
		Mode:               config.BindMountModeHostHelper,
		MountsConfPath:     mountsConfPath,
		ProcMountsPath:     procMountsPath,
		TriggerFilePath:    filepath.Join(dataDir, ".reload_trigger"),
		CrontabPath:        crontabPath,
		ShutdownHookDir:    rcKDir,
		ShutdownHookPrefix: "K01",
	}
	cfg.SMB.SMBConfPath = smbConfPath

	if err := config.Save(cfgPath, cfg); err != nil {
		return "", "", err
	}

	if !freshSetup {
		authMgr, err := security.NewAuthManager(filepath.Join(dataDir, "auth.json"), cfg.Security)
		if err == nil && authMgr.NeedsSetup() {
			_, _ = authMgr.SetupAdmin(demoDefaultUser, demoDefaultPass)
		}
	}

	auditPath := filepath.Join(dataDir, "audit.jsonl")
	if _, err := os.Stat(auditPath); os.IsNotExist(err) {
		if aud, err := audit.NewLogger(auditPath, 100); err == nil {
			_ = aud.Record(audit.Event{
				Action:     "bindmount.ensure",
				Actor:      "cron-ensure",
				TargetPath: mountsConfPath,
				Status:     "ok",
				Message:    "pure-memory /proc/mounts check: 2 mounted_ro, 0 disk wake-ups",
			})
			_ = aud.Record(audit.Event{
				Action:     "hardlink.create",
				Actor:      "admin",
				SourcePath: demoMovieSrc,
				TargetPath: tvDir,
				Count:      1,
				Status:     "ok",
				Message:    "created=1 planned=0 skipped=0 errors=0 (0 extra bytes)",
			})
		}
	}

	return cfgPath, volDir, nil
}

func toProcPath(p string) string {
	s := strings.ReplaceAll(filepath.Clean(p), "\\", "/")
	return strings.ReplaceAll(s, " ", `\040`)
}

func openSystemBrowser(url string) {
	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		_ = exec.Command("open", url).Start()
	default:
		_ = exec.Command("xdg-open", url).Start()
	}
}
