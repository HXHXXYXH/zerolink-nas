#!/usr/bin/env bash
# Build authentic QNAP QTS .qpkg packages (x86_64 and arm_64) using official QNAP QDK2 (qbuild).
#
# Usage:
#   VERSION=1.0.0 COMMIT=$(git rev-parse --short HEAD) bash packaging/qpkg/build-qpkg.sh
#
# Requirements on Linux / GitHub Actions:
#   - Go toolchain (matching go.mod)
#   - QNAP QDK2 (`qbuild` in PATH, or set QDK_PATH=/path/to/QDK)

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
QPKG_SRC="${ROOT_DIR}/packaging/qpkg"
DIST_DIR="${ROOT_DIR}/dist"
VERSION="${VERSION:-0.1.0}"
VERSION_CLEAN="${VERSION#v}"
COMMIT="${COMMIT:-$(git -C "$ROOT_DIR" rev-parse --short HEAD 2>/dev/null || echo dev)}"

QBUILD_BIN="${QBUILD_BIN:-$(command -v qbuild || true)}"
if [[ -z "$QBUILD_BIN" && -n "${QDK_PATH:-}" && -x "${QDK_PATH}/bin/qbuild" ]]; then
    QBUILD_BIN="${QDK_PATH}/bin/qbuild"
fi
if [[ -z "$QBUILD_BIN" ]]; then
    echo "ERROR: qbuild (QNAP QDK2) not found in PATH or QDK_PATH." >&2
    echo "Install from https://github.com/qnap-dev/QDK and export QDK_PATH or PATH." >&2
    exit 1
fi

mkdir -p "$DIST_DIR"

build_arch() {
    local qnap_arch="$1"
    local go_arch="$2"
    local stage
    stage="$(mktemp -d)"
    trap 'rm -rf "$stage"' RETURN

    mkdir -p "${stage}/shared" "${stage}/icons" "${stage}/${qnap_arch}"

    cp "${QPKG_SRC}/qpkg.cfg" "${stage}/qpkg.cfg"
    cp "${QPKG_SRC}/package_routines" "${stage}/package_routines"
    sed -i "s/^QPKG_VER=.*/QPKG_VER=\"${VERSION_CLEAN}\"/" "${stage}/qpkg.cfg"

    cp "${QPKG_SRC}/shared/ZeroLinkNAS.sh" "${stage}/shared/ZeroLinkNAS.sh"
    chmod 755 "${stage}/shared/ZeroLinkNAS.sh"
    cp "${ROOT_DIR}/scripts/zerolink-host-helper.sh" "${stage}/shared/zerolink-host-helper.sh"
    chmod 755 "${stage}/shared/zerolink-host-helper.sh"

    cp "${QPKG_SRC}/icons/"*.gif "${stage}/icons/"

    echo "==> Compiling static Go binary for linux/${go_arch} (QNAP ${qnap_arch})..."
    (
        cd "$ROOT_DIR"
        CGO_ENABLED=0 GOOS=linux GOARCH="${go_arch}" \
            go build -trimpath \
            -ldflags="-s -w -X main.version=${VERSION_CLEAN} -X main.commit=${COMMIT}" \
            -o "${stage}/${qnap_arch}/zerolink" ./cmd/zerolink
    )
    chmod 755 "${stage}/${qnap_arch}/zerolink"

    echo "==> Packaging QPKG for ${qnap_arch} via ${QBUILD_BIN}..."
    (
        cd "$stage"
        "$QBUILD_BIN" --build-arch "${qnap_arch}" --build-dir "${stage}/build"
    )

    local built_qpkg
    built_qpkg="$(find "${stage}/build" -maxdepth 2 -name '*.qpkg' | head -n 1)"
    if [[ -z "$built_qpkg" ]]; then
        echo "ERROR: qbuild produced no .qpkg output for ${qnap_arch}" >&2
        exit 1
    fi

    local out_name="ZeroLinkNAS_${VERSION_CLEAN}_${qnap_arch}.qpkg"
    cp "$built_qpkg" "${DIST_DIR}/${out_name}"
    echo "==> Built ${DIST_DIR}/${out_name}"
}

build_arch "x86_64" "amd64"
build_arch "arm_64" "arm64"

(
    cd "$DIST_DIR"
    sha256sum ZeroLinkNAS_"${VERSION_CLEAN}"_*.qpkg > SHA256SUMS.qpkg.txt
)
echo "==> Done! QPKG artifacts are in ${DIST_DIR}"
