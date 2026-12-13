#!/bin/sh
# LaudaLe installer — Termux, Linux and macOS. No sudo inside Termux.
#
#   curl -fsSL https://raw.githubusercontent.com/Anon4You/LaudaLe/main/install.sh | sh
#
# Tries a prebuilt release binary for your platform first (fast, no Go needed);
# falls back to building from source if no asset matches.
#
# Env overrides: REPO, LAUDALE_VERSION (default: latest release), PREFIX,
# TMPDIR, FORCE_BUILD=1 (skip prebuilt binaries)

set -eu

if [ -n "${TERMUX_VERSION:-}" ]; then
    PREFIX="${PREFIX:-/data/data/com.termux/files/usr}"
    # Termux already exports $TMPDIR (= $PREFIX/tmp); this is only a safety net.
    [ -n "${TMPDIR:-}" ] || TMPDIR="$PREFIX/tmp"
else
    PREFIX="${PREFIX:-/usr/local}"
    TMPDIR="${TMPDIR:-/tmp}"
fi
REPO="${REPO:-Anon4You/LaudaLe}"
BUILD_DIR="$TMPDIR/laudale-build"

# --- dependencies needed in all paths ---------------------------------------------
for tool in curl tar; do
    command -v "$tool" >/dev/null 2>&1 || {
        echo "✗ $tool not found — install it first (Termux: pkg install $tool)" >&2
        exit 1
    }
done

# sha256sum is GNU; macOS and BSD ship shasum instead.
if command -v sha256sum >/dev/null 2>&1; then
    sha256() { sha256sum "$1" | awk '{print $1}'; }
elif command -v shasum >/dev/null 2>&1; then
    sha256() { shasum -a 256 "$1" | awk '{print $1}'; }
else
    echo "✗ neither sha256sum nor shasum found" >&2
    exit 1
fi

# --- resolve latest release ---------------------------------------------------------
if [ -n "${LAUDALE_VERSION:-}" ]; then
    VERSION="$LAUDALE_VERSION"
else
    echo "==> resolving latest release"
    VERSION="$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" \
        | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -n 1)"
    [ -n "$VERSION" ] || {
        echo "✗ could not get latest version from GitHub — set LAUDALE_VERSION=vX.Y.Z manually" >&2
        exit 1
    }
fi

# --- sudo only outside Termux, only if needed -------------------------------------
SUDO=""
if [ ! -w "$PREFIX" ] && [ "$(id -u)" != "0" ] && command -v sudo >/dev/null 2>&1; then
    SUDO="sudo"
fi

install_binary() {
    if [ -n "$SUDO" ]; then
        $SUDO mkdir -p "${PREFIX%/}/bin"
        $SUDO install -m 755 "$1" "${PREFIX%/}/bin/laudale"
    else
        mkdir -p "${PREFIX%/}/bin"
        install -m 755 "$1" "${PREFIX%/}/bin/laudale"
    fi
}

# --- map machine → release targets -----------------------------------------------------
# Release assets are named laudale-<tag>-<target>.tar.gz, where <target> is one
# of the GOOS/GOARCH pairs the workflow builds.
detect_targets() {
    arch="$(uname -m)"
    if [ -n "${TERMUX_VERSION:-}" ]; then
        case "$arch" in
            aarch64)              echo "termux-aarch64"; return 0 ;;
            armv7l|armv8l|armv7)  echo "termux-arm";     return 0 ;;
            x86_64)               echo "termux-x86_64";  return 0 ;;
            i686|i386)            echo "termux-i686";    return 0 ;;
            *)                    return 1 ;;
        esac
    fi
    case "$(uname -s)/$arch" in
        Linux/x86_64)   echo "linux-amd64" ;;
        Linux/aarch64)  echo "linux-arm64" ;;
        Darwin/arm64)   echo "darwin-arm64" ;;
        *)              return 1 ;;
    esac
}

# --- prebuilt binary ------------------------------------------------------------------
# Returns 0 when laudale was installed, 1 when the caller should build from source.
try_prebuilt() {
    [ "${FORCE_BUILD:-0}" = "1" ] && return 1
    TARGET="$(detect_targets)" || return 1
    ASSET="laudale-${VERSION#v}-${TARGET}.tar.gz"
    BASE="https://github.com/${REPO}/releases/download/${VERSION}"

    echo "==> trying prebuilt binary: ${ASSET}"
    rm -rf "$BUILD_DIR"
    mkdir -p "$BUILD_DIR"
    # -f: a missing asset must fail here, not save an HTML page.
    curl -fL --connect-timeout 15 -o "$BUILD_DIR/$ASSET" "$BASE/$ASSET" || return 1

    # Verify against the release's SHA256SUMS (always published by CI).
    if curl -fsSL --connect-timeout 15 -o "$BUILD_DIR/SHA256SUMS" "$BASE/SHA256SUMS" \
        && grep -q " $ASSET\$" "$BUILD_DIR/SHA256SUMS"; then
        expected="$(grep " $ASSET\$" "$BUILD_DIR/SHA256SUMS" | awk '{print $1}')"
        actual="$(sha256 "$BUILD_DIR/$ASSET")"
        if [ "$expected" != "$actual" ]; then
            echo "✗ checksum mismatch for ${ASSET} — refusing to install." >&2
            echo "  Rerun with FORCE_BUILD=1 to build from source instead." >&2
            exit 1
        fi
        echo "==> checksum OK"
    else
        echo "✗ SHA256SUMS unavailable for ${VERSION} — refusing to install an unverified binary." >&2
        echo "  Rerun with FORCE_BUILD=1 to build from source instead." >&2
        exit 1
    fi

    tar -xzf "$BUILD_DIR/$ASSET" -C "$BUILD_DIR" || return 1
    [ -f "$BUILD_DIR/laudale" ] || return 1
    install_binary "$BUILD_DIR/laudale"
    echo "==> installed prebuilt binary: ${PREFIX%/}/bin/laudale"
    "${PREFIX%/}/bin/laudale" --version 2>/dev/null || true
    return 0
}

# --- build from source (fallback) -------------------------------------------------------
build_from_source() {
    command -v go >/dev/null 2>&1 || {
        echo "✗ go not found — install it first (Termux: pkg install golang)" >&2
        exit 1
    }
    rm -rf "$BUILD_DIR"
    mkdir -p "$BUILD_DIR"
    trap 'rm -rf "$BUILD_DIR"' EXIT INT TERM

    echo "==> downloading ${REPO}@${VERSION}"
    # -f so HTTP errors (missing tag, rate limit) fail instead of saving an HTML page.
    curl -fL -o "$BUILD_DIR/laudale.tar.gz" \
        "https://github.com/${REPO}/archive/refs/tags/${VERSION}.tar.gz"

    # Sanity-check the archive before extracting for a clearer failure message.
    tar -tzf "$BUILD_DIR/laudale.tar.gz" >/dev/null || {
        echo "✗ downloaded file is not a valid tar.gz — check the tag name" >&2
        exit 1
    }

    cd "$BUILD_DIR"
    tar -xzf laudale.tar.gz

    # GitHub names the root dir "<Repo>-<tag-without-leading-v>", but don't trust it.
    SRC_DIR="$(find . -maxdepth 1 -type d -name 'LaudaLe-*' | head -n 1)"
    [ -n "$SRC_DIR" ] || { echo "✗ unexpected archive layout — no LaudaLe-* directory" >&2; exit 1; }
    cd "$SRC_DIR"

    echo "==> building (this can take a minute)"
    # Termux needs cgo: a pure-Go build can't read Android's nameservers and
    # every lookup fails on [::1]:53. Bionic's resolver is only reachable
    # through cgo.
    if [ -n "${TERMUX_VERSION:-}" ]; then
        command -v clang >/dev/null 2>&1 || {
            echo "✗ clang not found — Termux needs it for cgo (pkg install clang)" >&2
            exit 1
        }
        CGO_ENABLED=1 go build -trimpath -ldflags "-s -w -X main.version=${VERSION#v}" -o laudale .
    else
        CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION#v}" -o laudale .
    fi

    [ -f laudale ] || { echo "✗ build finished but binary is missing" >&2; exit 1; }

    install_binary laudale

    echo "==> installed: ${PREFIX%/}/bin/laudale"
    "${PREFIX%/}/bin/laudale" --version 2>/dev/null || true
}

if try_prebuilt; then
    :
else
    echo "==> no prebuilt binary for this platform — building from source"
    build_from_source
fi
