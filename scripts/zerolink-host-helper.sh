#!/bin/sh
# ZeroLink-NAS Host Helper Script (POSIX /bin/sh & BusyBox QTS 100% Compatible)
#
# Purpose:
#   Applies kernel read-only bind mounts (`mount --bind` + `mount -o remount,ro,bind`)
#   in the host Mount Namespace while keeping the ZeroLink-NAS Docker container
#   strictly non-privileged!
#
# Key QNAP QTS / Linux NAS Engineering Guarantees:
#   1. 100% compatible with `SRC|DST` mounts.conf (skips `#` comments and `#DISABLED#` rules).
#   2. `ensure` checks pure-memory `/proc/mounts` FIRST (exact `ro` option token check, immune to
#      `errors=remount-ro`). When all rules are healthy RO, executes ZERO disk I/O -> HDDs stay asleep!
#   3. Consumes `.reload_trigger` written by the Docker Web UI on Reload / Mount / Umount clicks.
#   4. Never modifies QTS `autorun.sh` (avoids Security Center warnings); uses `/etc/config/crontab`
#      + `/etc/rcK.d/K01zerolink_bind_umount` for clean reboot self-heal and shutdown unmounting.
#
# Usage:
#   sh zerolink-host-helper.sh <mount|umount|reload|status|ensure|install-hooks|uninstall-hooks>
#
# Optional Environment Overrides:
#   ZEROLINK_DATA_DIR=/share/CACHEDEV2_DATA/zerolink
#   ZEROLINK_MOUNTS_CONF=/share/CACHEDEV2_DATA/zerolink/mounts.conf
#   ZEROLINK_TRIGGER_FILE=/share/CACHEDEV2_DATA/zerolink/.reload_trigger

set -eu

DATA_DIR="${ZEROLINK_DATA_DIR:-/share/CACHEDEV2_DATA/zerolink}"
MOUNTS_CONF="${ZEROLINK_MOUNTS_CONF:-${DATA_DIR}/mounts.conf}"
TRIGGER_FILE="${ZEROLINK_TRIGGER_FILE:-${DATA_DIR}/.reload_trigger}"
PROC_MOUNTS="/proc/mounts"
CRONTAB_FILE="/etc/config/crontab"
SHUTDOWN_HOOK="/etc/rcK.d/K01zerolink_bind_umount"

trim() {
    printf '%s' "$1" | sed 's/^[[:space:]]*//; s/[[:space:]]*$//'
}

# Check target mount state strictly from pure-memory /proc/mounts.
# Prints: mounted_ro | warning_rw | unmounted
get_mount_state() {
    target="$1"
    awk -v tgt="$target" '
    function unescape(s,    out, i, c, oct, val) {
        out = ""
        for (i = 1; i <= length(s); i++) {
            c = substr(s, i, 1)
            if (c == "\\" && i + 3 <= length(s)) {
                oct = substr(s, i + 1, 3)
                if (oct ~ /^[0-7][0-7][0-7]$/) {
                    val = (substr(oct,1,1)+0)*64 + (substr(oct,2,1)+0)*8 + (substr(oct,3,1)+0)
                    out = out sprintf("%c", val)
                    i += 3
                    continue
                }
            }
            out = out c
        }
        return out
    }
    BEGIN { state = "unmounted" }
    {
        mp = unescape($2)
        if (mp == tgt) {
            n = split($4, opts, ",")
            is_ro = 0
            for (k = 1; k <= n; k++) {
                if (opts[k] == "ro") {
                    is_ro = 1
                    break
                }
            }
            state = is_ro ? "mounted_ro" : "warning_rw"
        }
    }
    END { print state }
    ' "$PROC_MOUNTS"
}

mount_one_ro() {
    src="$1"
    dst="$2"
    if [ ! -d "$src" ]; then
        printf '[WARN] Source directory missing: %s\n' "$src" >&2
        return 1
    fi
    if [ ! -d "$dst" ]; then
        mkdir -p "$dst"
    fi
    mount --bind "$src" "$dst"
    if ! mount -o remount,ro,bind "$dst"; then
        # Roll back immediately to avoid leaving an unintended RW bind mount
        umount "$dst" >/dev/null 2>&1 || true
        printf '[ERROR] remount,ro,bind failed for %s (rolled back)\n' "$dst" >&2
        return 1
    fi
    printf '[OK] Mounted RO: %s -> %s\n' "$src" "$dst"
}

umount_one() {
    dst="$1"
    state="$(get_mount_state "$dst")"
    if [ "$state" = "unmounted" ]; then
        return 0
    fi
    if umount "$dst"; then
        printf '[OK] Unmounted: %s\n' "$dst"
    else
        printf '[WARN] Failed to unmount (busy?): %s\n' "$dst" >&2
        return 1
    fi
}

do_mount() {
    [ -f "$MOUNTS_CONF" ] || { printf '[INFO] mounts.conf not found: %s\n' "$MOUNTS_CONF"; return 0; }
    while IFS= read -r raw || [ -n "$raw" ]; do
        line="$(trim "$raw")"
        case "$line" in
            ""|\#*) continue ;;
        esac
        src="$(trim "${line%%|*}")"
        dst="$(trim "${line#*|}")"
        if [ -z "$src" ] || [ -z "$dst" ]; then
            continue
        fi
        state="$(get_mount_state "$dst")"
        case "$state" in
            mounted_ro) ;;
            warning_rw)
                mount -o remount,ro,bind "$dst" && printf '[OK] Upgraded RW -> RO: %s\n' "$dst"
                ;;
            unmounted)
                mount_one_ro "$src" "$dst" || true
                ;;
        esac
    done < "$MOUNTS_CONF"
}

do_umount() {
    [ -f "$MOUNTS_CONF" ] || return 0
    # Unmount both active rules and #DISABLED# rules safely
    while IFS= read -r raw || [ -n "$raw" ]; do
        line="$(trim "$raw")"
        case "$line" in
            "") continue ;;
            \#DISABLED\#*)
                line="$(trim "${line#\#DISABLED\#}")"
                ;;
            \#*) continue ;;
        esac
        dst="$(trim "${line#*|}")"
        if [ -z "$dst" ] || [ "$dst" = "$line" ]; then
            continue
        fi
        umount_one "$dst" || true
    done < "$MOUNTS_CONF"
}

do_reload() {
    [ -f "$MOUNTS_CONF" ] || return 0
    # 1. Unmount any #DISABLED# rules that are still mounted
    while IFS= read -r raw || [ -n "$raw" ]; do
        line="$(trim "$raw")"
        case "$line" in
            \#DISABLED\#*)
                rest="$(trim "${line#\#DISABLED\#}")"
                dst="$(trim "${rest#*|}")"
                if [ -n "$dst" ] && [ "$dst" != "$rest" ]; then
                    umount_one "$dst" || true
                fi
                ;;
        esac
    done < "$MOUNTS_CONF"
    # 2. Ensure all active rules are mounted RO
    do_mount
}

do_ensure() {
    # If the Docker Web UI requested an explicit reload/ensure, consume the trigger file first
    if [ -f "$TRIGGER_FILE" ]; then
        action="$(awk -F= '$1=="action"{print $2}' "$TRIGGER_FILE" 2>/dev/null || printf 'reload')"
        rm -f "$TRIGGER_FILE"
        if [ "$action" = "reload" ]; then
            do_reload
            return 0
        fi
    fi
    # Pure-memory /proc/mounts check: ZERO disk touches when all enabled rules are already mounted_ro
    do_mount
}

do_status() {
    [ -f "$MOUNTS_CONF" ] || { printf 'mounts.conf not found: %s\n' "$MOUNTS_CONF"; return 1; }
    while IFS= read -r raw || [ -n "$raw" ]; do
        line="$(trim "$raw")"
        disabled=0
        case "$line" in
            "") continue ;;
            \#DISABLED\#*)
                disabled=1
                line="$(trim "${line#\#DISABLED\#}")"
                ;;
            \#*) continue ;;
        esac
        src="$(trim "${line%%|*}")"
        dst="$(trim "${line#*|}")"
        state="$(get_mount_state "$dst")"
        if [ "$disabled" -eq 1 ]; then
            printf '[DISABLED | %-10s] %s -> %s\n' "$state" "$src" "$dst"
        else
            printf '[ACTIVE   | %-10s] %s -> %s\n' "$state" "$src" "$dst"
        fi
    done < "$MOUNTS_CONF"
}

do_install_hooks() {
    script_abs="$(cd "$(dirname "$0")" && pwd)/$(basename "$0")"
    cron_line="*/2 * * * * ZEROLINK_DATA_DIR=${DATA_DIR} /bin/sh ${script_abs} ensure >/dev/null 2>&1"

    if [ -f "$CRONTAB_FILE" ]; then
        if ! grep -Fq "${script_abs} ensure" "$CRONTAB_FILE"; then
            printf '%s\n' "$cron_line" >> "$CRONTAB_FILE"
            if command -v crontab >/dev/null 2>&1; then
                crontab "$CRONTAB_FILE"
            fi
            if [ -x /etc/init.d/crond.sh ]; then
                /etc/init.d/crond.sh restart >/dev/null 2>&1 </dev/null || true
            fi
            printf '[OK] Installed crontab self-heal hook in %s\n' "$CRONTAB_FILE"
        else
            printf '[INFO] Crontab hook already present in %s\n' "$CRONTAB_FILE"
        fi
    else
        printf '[INFO] %s not found (non-QTS Linux); add this line to root crontab manually:\n  %s\n' "$CRONTAB_FILE" "$cron_line"
    fi

    if [ -d /etc/rcK.d ]; then
        cat > "$SHUTDOWN_HOOK" <<EOF
#!/bin/sh
ZEROLINK_DATA_DIR="${DATA_DIR}" /bin/sh "${script_abs}" umount >/dev/null 2>&1
EOF
        chmod 755 "$SHUTDOWN_HOOK"
        printf '[OK] Installed QTS shutdown unmount hook: %s\n' "$SHUTDOWN_HOOK"
    fi
}

do_uninstall_hooks() {
    script_abs="$(cd "$(dirname "$0")" && pwd)/$(basename "$0")"
    if [ -f "$CRONTAB_FILE" ]; then
        tmp_cron="${CRONTAB_FILE}.zerolink.tmp"
        grep -Fv "${script_abs} ensure" "$CRONTAB_FILE" > "$tmp_cron" || true
        mv "$tmp_cron" "$CRONTAB_FILE"
        if command -v crontab >/dev/null 2>&1; then
            crontab "$CRONTAB_FILE"
        fi
        printf '[OK] Removed crontab hook from %s\n' "$CRONTAB_FILE"
    fi
    if [ -f "$SHUTDOWN_HOOK" ]; then
        rm -f "$SHUTDOWN_HOOK"
        printf '[OK] Removed shutdown hook: %s\n' "$SHUTDOWN_HOOK"
    fi
}

cmd="${1:-status}"
case "$cmd" in
    mount)           do_mount ;;
    umount)          do_umount ;;
    reload)          do_reload ;;
    ensure)          do_ensure ;;
    status)          do_status ;;
    install-hooks)   do_install_hooks ;;
    uninstall-hooks) do_uninstall_hooks ;;
    *)
        printf 'Usage: %s <mount|umount|reload|ensure|status|install-hooks|uninstall-hooks>\n' "$0" >&2
        exit 2
        ;;
esac
