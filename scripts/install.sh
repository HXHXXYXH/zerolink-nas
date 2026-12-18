#!/bin/sh
# ZeroLink-NAS One-Click Installer (POSIX /bin/sh — QNAP QTS / Synology DSM / fnOS / TrueNAS / Generic Linux)
#
# Quick Install:
#   curl -fsSL https://raw.githubusercontent.com/HXHXXYXH/zerolink-nas/main/scripts/install.sh | sh
#
# Non-interactive options:
#   curl -fsSL https://raw.githubusercontent.com/HXHXXYXH/zerolink-nas/main/scripts/install.sh | sh -s -- --mode docker
#   curl -fsSL https://raw.githubusercontent.com/HXHXXYXH/zerolink-nas/main/scripts/install.sh | sh -s -- --mode binary
#   curl -fsSL https://raw.githubusercontent.com/HXHXXYXH/zerolink-nas/main/scripts/install.sh | sh -s -- --mode demo

set -eu

REPO="HXHXXYXH/zerolink-nas"
IMAGE="ghcr.io/hxhxxyxh/zerolink-nas:latest"
RAW_BASE="https://raw.githubusercontent.com/${REPO}/main"
MODE="auto"
PORT="8780"
DATA_DIR=""
VOLUME_ROOT=""

while [ $# -gt 0 ]; do
    case "$1" in
        --mode)
            MODE="${2:-auto}"
            shift 2
            ;;
        --port)
            PORT="${2:-8780}"
            shift 2
            ;;
        --data-dir)
            DATA_DIR="${2:-}"
            shift 2
            ;;
        --volume)
            VOLUME_ROOT="${2:-}"
            shift 2
            ;;
        -h|--help)
            cat <<'EOF'
ZeroLink-NAS One-Click Installer

Usage:
  sh install.sh [--mode auto|docker|binary|demo] [--port 8780] [--volume /path/to/vol] [--data-dir /path/to/data]

Modes:
  auto    Detect Docker automatically; falls back to standalone static binary
  docker  Deploy non-privileged Docker Compose (Host Helper mode) + host companion script
  binary  Download latest static Linux binary (amd64 / arm64) from GitHub Releases
  demo    Download latest binary and launch an isolated risk-free Sandbox Demo
EOF
            exit 0
            ;;
        *)
            printf '[WARN] Unknown option ignored: %s\n' "$1" >&2
            shift
            ;;
    esac
done

detect_arch() {
    u="$(uname -m)"
    case "$u" in
        x86_64|amd64) printf 'amd64' ;;
        aarch64|arm64) printf 'arm64' ;;
        *)
            printf '[ERROR] Unsupported CPU architecture: %s\n' "$u" >&2
            exit 1
            ;;
    esac
}

detect_nas() {
    if [ -f /etc/config/qpkg.conf ] || [ -d /share/CACHEDEV1_DATA ]; then
        NAS_BRAND="QNAP QTS"
        DEFAULT_VOL="/share/CACHEDEV1_DATA"
        if [ -d /share/CACHEDEV2_DATA ]; then
            DEFAULT_DATA="/share/CACHEDEV2_DATA/zerolink"
        else
            DEFAULT_DATA="/share/CACHEDEV1_DATA/zerolink"
        fi
        SMB_CONF="/etc/config/smb.conf"
        CRON_FILE="/etc/config/crontab"
    elif [ -d /volume1 ] && [ -f /etc/synoinfo.conf ]; then
        NAS_BRAND="Synology DSM"
        DEFAULT_VOL="/volume1"
        DEFAULT_DATA="/volume1/docker/zerolink"
        SMB_CONF="/etc/samba/smb.conf"
        CRON_FILE="/etc/crontab"
    elif [ -d /vol1 ]; then
        NAS_BRAND="fnOS"
        DEFAULT_VOL="/vol1"
        DEFAULT_DATA="/vol1/docker/zerolink"
        SMB_CONF="/etc/samba/smb.conf"
        CRON_FILE="/etc/crontab"
    elif [ -d /volume1 ]; then
        NAS_BRAND="Linux NAS (/volume1)"
        DEFAULT_VOL="/volume1"
        DEFAULT_DATA="/volume1/docker/zerolink"
        SMB_CONF="/etc/samba/smb.conf"
        CRON_FILE="/etc/crontab"
    else
        NAS_BRAND="Generic Linux"
        DEFAULT_VOL="/mnt"
        DEFAULT_DATA="${HOME:-/opt}/zerolink-nas"
        SMB_CONF="/etc/samba/smb.conf"
        CRON_FILE="/etc/crontab"
    fi
}

find_docker() {
    if command -v docker >/dev/null 2>&1; then
        command -v docker
        return 0
    fi
    for p in \
        /share/CACHEDEV2_DATA/.qpkg/container-station/bin/docker \
        /share/CACHEDEV1_DATA/.qpkg/container-station/bin/docker \
        /usr/local/bin/docker; do
        if [ -x "$p" ]; then
            printf '%s' "$p"
            return 0
        fi
    done
    return 1
}

download_file() {
    url="$1"
    dest="$2"
    if command -v curl >/dev/null 2>&1; then
        curl -fsSL "$url" -o "$dest"
    elif command -v wget >/dev/null 2>&1; then
        wget -qO "$dest" "$url"
    else
        printf '[ERROR] Neither curl nor wget found.\n' >&2
        exit 1
    fi
}

fetch_latest_tag() {
    api_url="https://api.github.com/repos/${REPO}/releases/latest"
    if command -v curl >/dev/null 2>&1; then
        tag="$(curl -fsSL "$api_url" 2>/dev/null | sed -n 's/.*"tag_name":[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
    elif command -v wget >/dev/null 2>&1; then
        tag="$(wget -qO- "$api_url" 2>/dev/null | sed -n 's/.*"tag_name":[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
    else
        tag=""
    fi
    if [ -z "$tag" ]; then
        tag="v0.1.0"
    fi
    printf '%s' "$tag"
}

detect_nas
ARCH="$(detect_arch)"
[ -n "$VOLUME_ROOT" ] || VOLUME_ROOT="$DEFAULT_VOL"
[ -n "$DATA_DIR" ] || DATA_DIR="$DEFAULT_DATA"

printf '========================================================\n'
printf '  ZeroLink-NAS Installer\n'
printf '  Detected OS/NAS : %s (%s)\n' "$NAS_BRAND" "$ARCH"
printf '  Volume Root     : %s\n' "$VOLUME_ROOT"
printf '  Data Directory  : %s\n' "$DATA_DIR"
printf '  Web UI Port     : %s\n' "$PORT"
printf '========================================================\n'

DOCKER_BIN="$(find_docker || true)"
if [ "$MODE" = "auto" ]; then
    if [ -n "$DOCKER_BIN" ]; then
        MODE="docker"
    else
        MODE="binary"
    fi
fi

install_docker() {
    if [ -z "$DOCKER_BIN" ]; then
        printf '[ERROR] Docker not found. Retry with `--mode binary`.\n' >&2
        exit 1
    fi
    mkdir -p "$DATA_DIR"

    if [ ! -f "${DATA_DIR}/config.json" ]; then
        cat > "${DATA_DIR}/config.json" <<EOF
{
  "listen_addr": "0.0.0.0:8780",
  "data_dir": "/data",
  "language": "zh-CN",
  "allowlist_roots": [
    "${VOLUME_ROOT}"
  ],
  "protected_source_roots": [],
  "target_presets": [],
  "privacy_blacklist_patterns": [
    "(?i)(^|[/_ -])(private|secret|secrets|password|passwords|credential|credentials|vault|keychain|wallet)($|[/_ -])",
    "(?i)(个人照片|敏感凭证|隐私|密码库|证件)"
  ],
  "bind_mount": {
    "mode": "host_helper",
    "mounts_conf_path": "/data/mounts.conf",
    "proc_mounts_path": "/host/proc/mounts",
    "trigger_file_path": "/data/.reload_trigger",
    "crontab_path": "/host/etc/crontab",
    "shutdown_hook_dir": "/host/etc/rcK.d",
    "shutdown_hook_prefix": "K01"
  },
  "smb": {
    "smb_conf_path": "/host/etc/smb.conf"
  },
  "security": {
    "session_ttl_hours": 24,
    "login_max_attempts": 5,
    "login_lockout_minutes": 15,
    "cookie_secure": false
  }
}
EOF
        chmod 600 "${DATA_DIR}/config.json"
        printf '[OK] Generated %s/config.json\n' "$DATA_DIR"
    fi

    if [ ! -f "${DATA_DIR}/mounts.conf" ]; then
        printf '# ZeroLink-NAS mounts.conf (Format: SOURCE|TARGET)\n' > "${DATA_DIR}/mounts.conf"
    fi

    download_file "${RAW_BASE}/scripts/zerolink-host-helper.sh" "${DATA_DIR}/zerolink-host-helper.sh"
    chmod 755 "${DATA_DIR}/zerolink-host-helper.sh"

    cat > "${DATA_DIR}/docker-compose.yml" <<EOF
services:
  zerolink-nas:
    image: ${IMAGE}
    container_name: zerolink-nas
    restart: unless-stopped
    ports:
      - "${PORT}:8780"
    environment:
      - TZ=Asia/Shanghai
      - ZEROLINK_CONFIG=/data/config.json
    volumes:
      - ${DATA_DIR}:/data
      - ${VOLUME_ROOT}:${VOLUME_ROOT}
      - /proc/mounts:/host/proc/mounts:ro
EOF
    if [ -f "$SMB_CONF" ]; then
        printf '      - %s:/host/etc/smb.conf:ro\n' "$SMB_CONF" >> "${DATA_DIR}/docker-compose.yml"
    fi
    if [ -f "$CRON_FILE" ]; then
        printf '      - %s:/host/etc/crontab:ro\n' "$CRON_FILE" >> "${DATA_DIR}/docker-compose.yml"
    fi
    if [ -d /etc/rcK.d ]; then
        printf '      - /etc/rcK.d:/host/etc/rcK.d:ro\n' >> "${DATA_DIR}/docker-compose.yml"
    fi
    cat >> "${DATA_DIR}/docker-compose.yml" <<'EOF'
    security_opt:
      - no-new-privileges:true
EOF
    printf '[OK] Generated %s/docker-compose.yml\n' "$DATA_DIR"

    printf '[INFO] Starting ZeroLink-NAS container...\n'
    if "$DOCKER_BIN" compose version >/dev/null 2>&1; then
        "$DOCKER_BIN" compose -f "${DATA_DIR}/docker-compose.yml" up -d
    elif command -v docker-compose >/dev/null 2>&1; then
        docker-compose -f "${DATA_DIR}/docker-compose.yml" up -d
    else
        printf '[WARN] docker compose plugin not found; starting via docker run...\n'
        "$DOCKER_BIN" rm -f zerolink-nas >/dev/null 2>&1 || true
        "$DOCKER_BIN" run -d --name zerolink-nas --restart unless-stopped \
            -p "${PORT}:8780" \
            -e TZ=Asia/Shanghai \
            -e ZEROLINK_CONFIG=/data/config.json \
            -v "${DATA_DIR}:/data" \
            -v "${VOLUME_ROOT}:${VOLUME_ROOT}" \
            -v "/proc/mounts:/host/proc/mounts:ro" \
            "$IMAGE"
    fi

    printf '\n[DONE] ZeroLink-NAS is running! Open: http://<YOUR-NAS-IP>:%s\n' "$PORT"
    printf '[TIP]  To enable automatic host-side Read-Only Bind Mounts & QTS shutdown hooks, run:\n'
    printf '       ZEROLINK_DATA_DIR=%s sh %s/zerolink-host-helper.sh install-hooks\n' "$DATA_DIR" "$DATA_DIR"
}

install_binary() {
    run_demo_after="$1"
    TAG="$(fetch_latest_tag)"
    VER="${TAG#v}"
    TAR_NAME="zerolink_${VER}_linux_${ARCH}.tar.gz"
    URL="https://github.com/${REPO}/releases/download/${TAG}/${TAR_NAME}"

    mkdir -p "$DATA_DIR"
    TMP_TAR="${DATA_DIR}/${TAR_NAME}"
    printf '[INFO] Downloading %s ...\n' "$URL"
    download_file "$URL" "$TMP_TAR"
    tar -xzf "$TMP_TAR" -C "$DATA_DIR" --strip-components=1
    rm -f "$TMP_TAR"
    chmod 755 "${DATA_DIR}/zerolink"

    if [ "$run_demo_after" = "yes" ]; then
        printf '[INFO] Launching isolated ZeroLink-NAS Sandbox Demo on port %s ...\n' "$PORT"
        exec "${DATA_DIR}/zerolink" demo --port "$PORT" --open=false --dir "${DATA_DIR}/demo-sandbox"
    fi

    printf '\n[DONE] Installed static binary at %s/zerolink\n' "$DATA_DIR"
    printf '       Run: %s/zerolink serve --config %s/config.example.json\n' "$DATA_DIR" "$DATA_DIR"
}

case "$MODE" in
    docker) install_docker ;;
    binary) install_binary "no" ;;
    demo)   install_binary "yes" ;;
    *)
        printf '[ERROR] Unknown mode: %s (expected auto|docker|binary|demo)\n' "$MODE" >&2
        exit 1
        ;;
esac
