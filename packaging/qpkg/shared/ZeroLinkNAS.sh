#!/bin/sh
# QNAP QTS App Center Service Script for ZeroLink-NAS (Native Mode)
# - Runs natively in host Mount Namespace (direct kernel RO bind mounts + st_dev hard links)
# - Zero Python / Container Station dependency (~7.5MB static Go binary)
# - Never modifies QTS autorun.sh (avoids Security Center alerts)

CONF=/etc/config/qpkg.conf
QPKG_NAME="ZeroLinkNAS"
QPKG_ROOT="$(/sbin/getcfg "$QPKG_NAME" Install_Path -f "$CONF" 2>/dev/null || true)"
if [ -z "$QPKG_ROOT" ]; then
    QPKG_ROOT="$(cd "$(dirname "$0")" && pwd)"
fi

BIN="${QPKG_ROOT}/zerolink"
DATA_DIR="${QPKG_ROOT}/data"
CONFIG_FILE="${DATA_DIR}/config.json"
PID_FILE="/var/run/zerolink-nas.pid"
LOG_FILE="${DATA_DIR}/zerolink.log"
SHUTDOWN_HOOK="/etc/rcK.d/K01zerolink_bind_umount"

init_default_config() {
    mkdir -p "$DATA_DIR"
    if [ ! -f "$CONFIG_FILE" ]; then
        cat > "$CONFIG_FILE" <<EOF
{
  "listen_addr": "0.0.0.0:8780",
  "data_dir": "${DATA_DIR}",
  "language": "zh-CN",
  "allowlist_roots": [
    "/share/CACHEDEV1_DATA"
  ],
  "protected_source_roots": [],
  "target_presets": [],
  "privacy_blacklist_patterns": [
    "(?i)(^|[/_ -])(private|secret|secrets|password|passwords|credential|credentials|vault|keychain|wallet)($|[/_ -])",
    "(?i)(个人照片|敏感凭证|隐私|密码库|证件)"
  ],
  "bind_mount": {
    "mode": "native",
    "mounts_conf_path": "${DATA_DIR}/mounts.conf",
    "proc_mounts_path": "/proc/mounts",
    "crontab_path": "/etc/config/crontab",
    "shutdown_hook_dir": "/etc/rcK.d",
    "shutdown_hook_prefix": "K01"
  },
  "smb": {
    "smb_conf_path": "/etc/config/smb.conf"
  },
  "security": {
    "session_ttl_hours": 24,
    "login_max_attempts": 5,
    "login_lockout_minutes": 15,
    "cookie_secure": false
  }
}
EOF
        chmod 600 "$CONFIG_FILE"
    fi
}

install_shutdown_hook() {
    if [ -d /etc/rcK.d ]; then
        cat > "$SHUTDOWN_HOOK" <<EOF
#!/bin/sh
# Unmount ZeroLink-NAS managed bind mounts prior to QTS volume teardown
MOUNTS_CONF="${DATA_DIR}/mounts.conf"
[ -f "\$MOUNTS_CONF" ] || exit 0
while IFS= read -r raw || [ -n "\$raw" ]; do
    line="\$(printf '%s' "\$raw" | sed 's/^[[:space:]]*//; s/[[:space:]]*\$//')"
    case "\$line" in
        ""|\#*) continue ;;
    esac
    dst="\$(printf '%s' "\${line#*|}" | sed 's/^[[:space:]]*//; s/[[:space:]]*\$//')"
    if [ -n "\$dst" ]; then
        umount "\$dst" >/dev/null 2>&1 || true
    fi
done < "\$MOUNTS_CONF"
EOF
        chmod 755 "$SHUTDOWN_HOOK"
    fi
}

is_running() {
    if [ -f "$PID_FILE" ]; then
        pid="$(cat "$PID_FILE" 2>/dev/null || true)"
        if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
            return 0
        fi
    fi
    return 1
}

case "${1:-}" in
    start)
        ENABLED="$(/sbin/getcfg "$QPKG_NAME" Enable -u -d FALSE -f "$CONF" 2>/dev/null || printf 'TRUE')"
        if [ "$ENABLED" != "TRUE" ]; then
            printf '%s is disabled.\n' "$QPKG_NAME"
            exit 1
        fi
        init_default_config
        install_shutdown_hook

        if is_running; then
            printf '%s is already running.\n' "$QPKG_NAME"
            exit 0
        fi

        # Heal any missing read-only bind mounts on boot (pure-memory /proc/mounts check)
        "$BIN" mount-ensure --config "$CONFIG_FILE" >>"$LOG_FILE" 2>&1 || true

        # Start ZeroLink-NAS HTTP server cleanly with closed stdio
        nohup "$BIN" serve --config "$CONFIG_FILE" </dev/null >>"$LOG_FILE" 2>&1 &
        printf '%s\n' "$!" > "$PID_FILE"
        printf '%s started (pid %s).\n' "$QPKG_NAME" "$(cat "$PID_FILE")"
        ;;

    stop)
        if is_running; then
            pid="$(cat "$PID_FILE")"
            kill "$pid" 2>/dev/null || true
            i=0
            while kill -0 "$pid" 2>/dev/null && [ "$i" -lt 10 ]; do
                sleep 1
                i=$((i + 1))
            done
            if kill -0 "$pid" 2>/dev/null; then
                kill -9 "$pid" 2>/dev/null || true
            fi
        fi
        rm -f "$PID_FILE"
        printf '%s stopped.\n' "$QPKG_NAME"
        ;;

    restart)
        "$0" stop
        sleep 1
        "$0" start
        ;;

    status)
        if is_running; then
            printf '%s is running (pid %s).\n' "$QPKG_NAME" "$(cat "$PID_FILE")"
            exit 0
        fi
        printf '%s is not running.\n' "$QPKG_NAME"
        exit 3
        ;;

    *)
        printf 'Usage: %s {start|stop|restart|status}\n' "$0"
        exit 1
        ;;
esac

exit 0
