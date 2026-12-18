# ZeroLink-NAS

[简体中文](./README.md) | [English](./README_EN.md)

[![CI](https://github.com/HXHXXYXH/zerolink-nas/actions/workflows/ci.yml/badge.svg)](https://github.com/HXHXXYXH/zerolink-nas/actions/workflows/ci.yml)
[![Release](https://github.com/HXHXXYXH/zerolink-nas/actions/workflows/release.yml/badge.svg)](https://github.com/HXHXXYXH/zerolink-nas/releases)
[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-blue.svg)](./LICENSE)

A lightweight self-hosted web UI for managing **same-volume hard links** and **kernel read-only bind mounts** on **QNAP QTS** and generic Linux NAS systems (Synology DSM, fnOS, UGREEN UGOS, TrueNAS Scale, Unraid, Debian/Ubuntu).

<img src="./docs/screenshots/06-light-theme-en.png" alt="ZeroLink-NAS Overview" width="94%" />

---

## Why

When keeping movies, courses, software, and personal photos on one main NAS volume, sharing selected folders with family accounts or a living-room TV without duplicating terabytes of data—and without risking accidental deletion or exposing private folders—usually means maintaining shell scripts, `ln`, `mount --bind`, and cron jobs manually over SSH.

ZeroLink-NAS puts both workflows into a single ~8 MB offline Go binary with an embedded web UI and zero background disk polling (so sleeping HDDs stay asleep):

- **Folder Read-Only Share (`mount --bind` + `remount,ro,bind`)**: Mirrors folders in real time with kernel-enforced read-only protection and zero extra disk usage.
- **Zero-Space File Share (Hard Links)**: Cherry-picks individual files or trees on the same volume (`st_dev` checked), with dry-run preview, on-demand inode peer lookup, and safe removal (`nlink >= 2` and protected master root checks).

---

## Screenshots

<table>
  <tr>
    <td width="50%">
      <strong>Dark Overview</strong><br />
      <img src="./docs/screenshots/01-dashboard.png" alt="Overview" />
    </td>
    <td width="50%">
      <strong>File Share (Same-Volume Check + Dry-Run)</strong><br />
      <img src="./docs/screenshots/02-hardlink-studio.png" alt="File Share" />
    </td>
  </tr>
  <tr>
    <td width="50%">
      <strong>Copy Tracker &amp; Safe Removal</strong><br />
      <img src="./docs/screenshots/03-inode-inspector.png" alt="Copy Tracker" />
    </td>
    <td width="50%">
      <strong>Folder Read-Only Shares &amp; QTS Hooks</strong><br />
      <img src="./docs/screenshots/04-mount-manager.png" alt="Folder RO Share" />
    </td>
  </tr>
</table>

---

## Try & Install

### 1. Portable Desktop Demo (Isolated Sandbox)

Download from [GitHub Releases](https://github.com/HXHXXYXH/zerolink-nas/releases) to try it locally without touching your NAS:
- **Windows**: `ZeroLink-NAS_<ver>_Portable_Demo_Windows_amd64.zip` → double-click `Start_Demo_双击启动体验.bat`
- **macOS (Apple Silicon)**: `ZeroLink-NAS_<ver>_Portable_Demo_macOS_arm64.tar.gz` → double-click `Start_Demo.command`
- **Linux**: `ZeroLink-NAS_<ver>_Portable_Demo_Linux_amd64.tar.gz` → run `./start-demo.sh`

Browser opens `http://127.0.0.1:8780`. Default demo login: `admin` / `123` (real NAS installs require setting an 8+ character password on first boot).

### 2. One-Line Install (Linux NAS)

```bash
curl -fsSL https://raw.githubusercontent.com/HXHXXYXH/zerolink-nas/main/scripts/install.sh | sh
```

Auto-detects QNAP (`/share/CACHEDEV1_DATA`), Synology (`/volume1`), fnOS (`/vol1`), generic Linux, architecture (`amd64`/`arm64`), and Docker. Open `http://<NAS-IP>:8780` after install.

- Binary-only mode (no Docker): `... | sh -s -- --mode binary`
- Enable host-side read-only bind-mount recovery & QTS shutdown hooks:
  ```bash
  sh /share/CACHEDEV2_DATA/zerolink/zerolink-host-helper.sh install-hooks
  ```

### 3. Native QNAP `.qpkg` (No Docker Required)

Download `ZeroLinkNAS_<ver>_x86_64.qpkg` or `ZeroLinkNAS_<ver>_arm_64.qpkg` from [Releases](https://github.com/HXHXXYXH/zerolink-nas/releases) and install via QTS **App Center → Install Manually**.

### 4. Docker Image

```bash
docker pull ghcr.io/hxhxxyxh/zerolink-nas:latest
```

See [`docker-compose.yml`](./docker-compose.yml) (default non-privileged Host Helper mode) or [`docker-compose.rshared.yml`](./docker-compose.rshared.yml) (direct `rshared` mode).

---

## Build From Source

```bash
go vet ./...
go test -race -v ./...
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/zerolink ./cmd/zerolink
./bin/zerolink demo --port 8780
```

## License

Licensed under the **[GNU AGPL-3.0](./LICENSE)** (see [NOTICE](./NOTICE)).

Personal and self-hosted use is free. Any commercial vendor or third party that modifies, redistributes, embeds, or runs this software as a hosted/network service must preserve attribution to this repository and release their corresponding source code under AGPL-3.0.
