<div align="center">

# ZeroLink-NAS

**Zero-Extra-Storage Hard Link & Kernel Read-Only Bind Mount Web GUI for QNAP QTS and Linux NAS**

~7.5 MB Single Static Binary · **100% Offline Zero-CDN UI** · **HDD Hibernation Safe** · **Docker + Native `.qpkg`**

[简体中文](./README.md) | [English](./README_EN.md)

[![CI](https://github.com/HXHXXYXH/zerolink-nas/actions/workflows/ci.yml/badge.svg)](https://github.com/HXHXXYXH/zerolink-nas/actions/workflows/ci.yml)
[![Release](https://github.com/HXHXXYXH/zerolink-nas/actions/workflows/release.yml/badge.svg)](https://github.com/HXHXXYXH/zerolink-nas/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-38bdf8.svg)](./LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8.svg)](https://go.dev/)
[![Docker Multi-Arch](https://img.shields.io/badge/Docker-amd64%20%7C%20arm64-2496ED.svg)](https://github.com/HXHXXYXH/zerolink-nas/pkgs/container/zerolink-nas)
[![QNAP QPKG](https://img.shields.io/badge/QNAP-Native%20.qpkg-10b981.svg)](https://github.com/HXHXXYXH/zerolink-nas/releases)

</div>

---

## Overview

**ZeroLink-NAS** solves a classic NAS dilemma: **sharing subsets of a single master data volume across multiple accounts (family, team, smart TV / Emby / Jellyfin, PT seeding) with zero duplicate storage and kernel-enforced safety against accidental deletion or modification.**

Instead of doubling disk consumption via copies or risking fragile symlinks blocked by SMB/File Station, ZeroLink-NAS provides a clean, offline-first Web UI uniting two Linux storage primitives:

1. **Engine A — Kernel Read-Only Bind Mounts (`mount --bind` + `mount -o remount,ro,bind`)**: Ideal for long-term live folder sharing (movies, courses, software). New files appear instantaneously with kernel `EROFS` write/delete protection and 0 extra bytes.
2. **Engine B — Same-Volume POSIX Hard Links (`os.Link` / `cp -al` semantics)**: Ideal for cherry-picking individual files from private directories or organizing PT seeding libraries with 0 extra bytes, strict `st_dev` validation, Dry-Run preview, optional `chmod a-w` protection, and on-demand **Inode Inspector + Safe Unlink**.

---

## Key Capabilities

- **Dashboard**: On-demand storage volume watermarks (`>= 90%` warning), live `Mounted (RO)` / `Warning: RW!` / `Unmounted` counts, cumulative hard-link counter, QTS boot/shutdown hook health, and recent audit trail.
- **Dual-Pane Hard Link Studio**: Single-level lazy source explorer (never polls HDDs in the background), live `st_dev` same-volume check, clickable `nlink > 1` shared badges, Dry-Run preview, `chmod a-w` toggle, conflict policies (`skip` / `rename` / `overwrite_same_inode`), and `flat` vs `preserve_tree` modes.
- **Inode Inspector & Safe Unlink**: On-demand same-volume peer discovery (instant zero-scan fast path when `nlink == 1`; automatically skips active read-only bind-mount subtrees). `SafeUnlink` strictly guards `nlink >= 2`, protected master roots, and live `(dev, inode)` matching.
- **Bind Mount Manager**: Visual editor for `SRC|DST` `mounts.conf` (with `#DISABLED#` toggle compatibility), cross-referenced live against pure-memory `/proc/mounts` (accurate octal unescaping & exact `ro` token parsing immune to `errors=remount-ro`).
- **Security & SMB ABE Helper**: First-boot admin setup (**Argon2id** + `HttpOnly` cookie + per-IP brute-force lockout), strict `realpath` allowlist sandbox, privacy blacklist guardrails, and read-only `smb.conf` Access-Based Share Enumeration (ABE) audit with safe QTS restart snippet.

---

## Quick Deployment

### Option 1: Docker Compose (Recommended Non-Privileged Host Helper Mode)

Runs **without `privileged` or `SYS_ADMIN`**:

```bash
mkdir -p /share/CACHEDEV2_DATA/zerolink
cp configs/config.docker.example.json /share/CACHEDEV2_DATA/zerolink/config.json
cp configs/mounts.conf.example /share/CACHEDEV2_DATA/zerolink/mounts.conf
cp scripts/zerolink-host-helper.sh /share/CACHEDEV2_DATA/zerolink/zerolink-host-helper.sh
chmod +x /share/CACHEDEV2_DATA/zerolink/zerolink-host-helper.sh

docker compose up -d
sh /share/CACHEDEV2_DATA/zerolink/zerolink-host-helper.sh install-hooks
```

Open `http://<NAS-IP>:8780` to complete first-boot admin setup. For direct container bind propagation (`rshared` + `SYS_ADMIN`), see [`docker-compose.rshared.yml`](./docker-compose.rshared.yml).

**Popular NAS Volume Paths (`allowlist_roots` & Docker bind mount):**

| NAS / OS | Typical Volume Root | Recommended Package |
|---|---|---|
| **QNAP QTS / QuTS hero** | `/share/CACHEDEV1_DATA` | Native `.qpkg` or Docker Host Helper |
| **Synology DSM** | `/volume1` | Docker (Host Helper / `rshared`) |
| **fnOS** | `/vol1` | Docker (Host Helper / `rshared`) |
| **UGREEN UGOS Pro** | `/volume1` | Docker (Host Helper / `rshared`) |
| **TrueNAS Scale / Unraid / Linux** | `/mnt/<pool>` or `/mnt/user` | Docker or Standalone Binary |

### Option 2: Native QNAP `.qpkg` (App Center, Zero Container Dependency)

1. Download `ZeroLinkNAS_<version>_x86_64.qpkg` or `ZeroLinkNAS_<version>_arm_64.qpkg` from **GitHub Releases**.
2. Install via QTS **App Center → Install Manually**.
3. Open **ZeroLink-NAS** on port `8780` running natively in the host Mount Namespace.

### Option 3: Build from Source

```bash
go vet ./...
go test -race -v ./...
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/zerolink ./cmd/zerolink
./bin/zerolink serve --config ./configs/config.example.json
```

---

## Engineering Principles for QTS & Linux NAS

- **Zero HDD Wake-Ups**: No background directory walkers. Boot/cron self-heal (`ensure`) checks pure-memory `/proc/mounts` first and executes zero disk I/O when all mounts are healthy RO.
- **No `autorun.sh` Mutations**: Uses `/etc/config/crontab` and `/etc/rcK.d/K01zerolink_bind_umount` to stay clean with QNAP Security Center and prevent `target is busy` on shutdown.
- **100% Offline Static Assets**: Embedded directly into the Go binary via `embed.FS` with strict zero-CDN CSP headers and automated test verification.

---

## Contributing & Security

- Found a bug or NAS compatibility quirk? Open an issue via [GitHub Issues](./.github/ISSUE_TEMPLATE/bug_report.yml).
- See [CONTRIBUTING.md](./CONTRIBUTING.md) and [SECURITY.md](./SECURITY.md).

## License

[MIT](./LICENSE)
