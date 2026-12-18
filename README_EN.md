<div align="center">

# ZeroLink-NAS

**Zero-Extra-Storage Hard Link & Kernel Read-Only Bind Mount Web GUI for QNAP QTS & Linux NAS**

Deeply optimized for **QNAP QTS**, compatible with **Synology DSM / fnOS / UGREEN UGOS / TrueNAS / Unraid / Linux**
**~8 MB Single Binary** · **100% Offline Zero-CDN UI** · **HDD Hibernation Safe** · **Portable Sandbox Demo**

[简体中文](./README.md) | [English](./README_EN.md)

[![CI](https://github.com/HXHXXYXH/zerolink-nas/actions/workflows/ci.yml/badge.svg)](https://github.com/HXHXXYXH/zerolink-nas/actions/workflows/ci.yml)
[![Release](https://github.com/HXHXXYXH/zerolink-nas/actions/workflows/release.yml/badge.svg)](https://github.com/HXHXXYXH/zerolink-nas/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-38bdf8.svg)](./LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8.svg)](https://go.dev/)
[![Docker Multi-Arch](https://img.shields.io/badge/Docker-amd64%20%7C%20arm64-2496ED.svg)](https://github.com/HXHXXYXH/zerolink-nas/pkgs/container/zerolink-nas)
[![QNAP QPKG](https://img.shields.io/badge/QNAP-Native%20.qpkg-10b981.svg)](https://github.com/HXHXXYXH/zerolink-nas/releases)

<br />

<img src="./docs/screenshots/06-light-theme-en.png" alt="ZeroLink-NAS Dashboard (Light English)" width="96%" />

</div>

---

## Screenshots (100% Offline Zero-CDN · Dark & Light Themes · Bilingual)

<table>
  <tr>
    <td width="50%">
      <strong>Dark Dashboard (Volumes, RO Mounts, Hooks &amp; Audit)</strong><br />
      <img src="./docs/screenshots/01-dashboard.png" alt="Dark Dashboard" />
    </td>
    <td width="50%">
      <strong>Dual-Pane Hard Link Studio (st_dev Check + Dry-Run)</strong><br />
      <img src="./docs/screenshots/02-hardlink-studio.png" alt="Hard Link Studio" />
    </td>
  </tr>
  <tr>
    <td width="50%">
      <strong>Inode Peer Inspector &amp; Guarded Safe Unlink</strong><br />
      <img src="./docs/screenshots/03-inode-inspector.png" alt="Inode Inspector" />
    </td>
    <td width="50%">
      <strong>Read-Only Bind Mount Manager &amp; QTS Hook Health</strong><br />
      <img src="./docs/screenshots/04-mount-manager.png" alt="Bind Mount Manager" />
    </td>
  </tr>
</table>

---

## Quick Start: 4 Frictionless Ways to Try or Install

### Option 0: Risk-Free Portable Sandbox Demo (10 Seconds, Zero NAS Risk!)

Want to test every feature (real hard links, Dry-Run, Inode Inspector, privacy guardrails, Bind Mount status, SMB ABE audit) on your desktop before touching your production NAS?

1. Download the Portable Demo Pack from [**GitHub Releases**](https://github.com/HXHXXYXH/zerolink-nas/releases):
   - **Windows**: `ZeroLink-NAS_<version>_Portable_Demo_Windows_amd64.zip` → double-click **`Start_Demo_双击启动体验.bat`**
   - **macOS (Apple Silicon)**: `ZeroLink-NAS_<version>_Portable_Demo_macOS_arm64.tar.gz` → double-click **`Start_Demo.command`**
   - **Linux**: `ZeroLink-NAS_<version>_Portable_Demo_Linux_amd64.tar.gz` → run `./start-demo.sh`
2. Your browser opens `http://127.0.0.1:8780` automatically (`admin` / `ZeroLinkDemo2026`). Everything stays strictly isolated inside `./zerolink-demo-workspace`.
3. Or launch a one-line Linux sandbox demo directly:
   ```bash
   curl -fsSL https://raw.githubusercontent.com/HXHXXYXH/zerolink-nas/main/scripts/install.sh | sh -s -- --mode demo
   ```

---

### Option 1: One-Line Installer (Auto-Detects QNAP / Synology / fnOS / Linux)

```bash
curl -fsSL https://raw.githubusercontent.com/HXHXXYXH/zerolink-nas/main/scripts/install.sh | sh
```

Automatically detects your NAS OS, volume root (`/share/CACHEDEV1_DATA`, `/volume1`, `/vol1`, `/mnt`), CPU architecture (`amd64`/`arm64`), and Docker binary, generates a non-privileged `docker-compose.yml` + `config.json` + `zerolink-host-helper.sh`, and starts the Web UI on port `8780`.

- Custom volume / port: `... | sh -s -- --mode docker --volume /volume1 --port 8780`
- Standalone static binary (no Docker): `... | sh -s -- --mode binary`
- Enable host-side read-only bind mounts & QTS shutdown hooks:
  ```bash
  sh /share/CACHEDEV2_DATA/zerolink/zerolink-host-helper.sh install-hooks
  ```

---

### Option 2: AI-Assisted Deployment Prompt (Copy & Paste to Any AI Assistant)

Fill in the `[brackets]` and paste into Antigravity, ChatGPT, Claude, or DeepSeek to get an exact config tailored to your NAS:

```text
Please help me deploy ZeroLink-NAS (https://github.com/HXHXXYXH/zerolink-nas) on my NAS.
My environment:
1. NAS OS & model: [e.g. QNAP QTS 5.2 / Synology DSM 7.2 / fnOS / TrueNAS Scale / Debian]
2. CPU architecture: [x86_64 or arm64]
3. Preferred mode: [Docker Compose Host Helper / Native QNAP .qpkg / Standalone Binary]
4. Data volume root: [e.g. /share/CACHEDEV1_DATA or /volume1 or /vol1]
5. Protected master source directory: [e.g. /share/CACHEDEV1_DATA/MainLibrary]
6. Subdirectories to bind-mount read-only: [e.g. Movies -> MediaTV/Movies, Courses -> Shared/Courses]
7. Private directories to strictly isolate: [e.g. Private, PersonalPhotos, Credentials]

Please generate a ready-to-use config.json, mounts.conf (SRC|DST format), and docker-compose.yml,
along with step-by-step verification commands (using Dry-Run first before creating hard links).
```

---

### Option 3: Native QNAP `.qpkg` (App Center, Zero Docker Dependency)

1. Download `ZeroLinkNAS_<version>_x86_64.qpkg` or `ZeroLinkNAS_<version>_arm_64.qpkg` from [**GitHub Releases**](https://github.com/HXHXXYXH/zerolink-nas/releases).
2. Install via QTS **App Center → Install Manually**.
3. Open **ZeroLink-NAS** on port `8780` (runs natively in host Mount Namespace with zero Container Station requirement).

---

## Popular NAS Volume Paths

| NAS / OS | Typical Volume Root | Recommended Delivery |
|---|---|---|
| **QNAP QTS / QuTS hero** | `/share/CACHEDEV1_DATA` | Native `.qpkg` or Docker Host Helper |
| **Synology DSM** | `/volume1` | Docker (Host Helper / `rshared`) |
| **fnOS** | `/vol1` | Docker (Host Helper / `rshared`) |
| **UGREEN UGOS Pro** | `/volume1` | Docker (Host Helper / `rshared`) |
| **TrueNAS Scale / Unraid / Linux** | `/mnt/<pool>` or `/mnt/user` | Docker or Standalone Binary |

---

## Core Engineering Guarantees

- **Zero HDD Wake-Ups**: Zero background volume scanning. Boot/cron self-heal checks pure-memory `/proc/mounts` first (exact `ro` token parsing, immune to `errors=remount-ro`).
- **No `autorun.sh` Mutations**: Uses `/etc/config/crontab` + `/etc/rcK.d/K01zerolink_bind_umount` to stay clean with QNAP Security Center and avoid `target is busy` on shutdown.
- **Defense-in-Depth Security**: First-boot Argon2id admin setup, `HttpOnly` session cookies, per-IP lockout, strict `realpath` allowlist sandbox, privacy blacklist guardrails, and `SafeUnlink` (`nlink >= 2` + protected master root guard).

## Build From Source

```bash
go vet ./...
go test -race -v ./...
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/zerolink ./cmd/zerolink
./bin/zerolink demo --port 8780
```

## Contributing & Security

- Issues & feature requests: [GitHub Issues](https://github.com/HXHXXYXH/zerolink-nas/issues/new/choose)
- See [CONTRIBUTING.md](./CONTRIBUTING.md) and [SECURITY.md](./SECURITY.md).

## License

[MIT](./LICENSE)
