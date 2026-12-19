#!/bin/sh
# Installs cake-stats on OpenWrt (procd), on Linux with systemd, or as a plain
# binary on any other Linux.
# Usage: sh install.sh [--port PORT] [--interval INTERVAL]
#
# Requirements: tc (iproute2), and one of wget, curl or uclient-fetch.

set -e

SERVICE_NAME="cake-stats"
BINARY_PATH="/usr/bin/${SERVICE_NAME}"
REPO_URL="https://github.com/galpt/cake-stats"
RAW_URL="https://raw.githubusercontent.com/galpt/cake-stats/main"
SCRIPT_DIR=$(dirname "$0")
DEFAULT_PORT="11112"
DEFAULT_INTERVAL="1s"

PORT="${CAKE_STATS_PORT:-$DEFAULT_PORT}"
INTERVAL="${CAKE_STATS_INTERVAL:-$DEFAULT_INTERVAL}"
TMP_DIR=""

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

log_info()  { printf "${BLUE}[INFO]${NC} %s\n" "$1"; }
log_ok()    { printf "${GREEN}[OK]${NC}   %s\n" "$1"; }
log_warn()  { printf "${YELLOW}[WARN]${NC} %s\n" "$1"; }
log_error() { printf "${RED}[ERROR]${NC} %s\n" "$1" >&2; }

die() {
    log_error "$1"
    exit 1
}

# ---- Options --------------------------------------------------------------

usage() {
    echo "Usage: $0 [--port PORT] [--interval INTERVAL]"
    echo "  --port PORT          TCP port of the web interface (default: $DEFAULT_PORT)"
    echo "  --interval INTERVAL  time between polls, e.g., 1s or 500ms (default: $DEFAULT_INTERVAL)"
}

parse_options() {
    while [ "$#" -gt 0 ]; do
        case "$1" in
            --port|--interval)
                [ "$#" -ge 2 ] || die "$1 requires a value."
                if [ "$1" = "--port" ]; then PORT="$2"; else INTERVAL="$2"; fi
                shift 2
                ;;
            --help|-h) usage; exit 0 ;;
            *) die "Unknown option: $1" ;;
        esac
    done
    # The values are written to service files, so nothing else may pass.
    case "$PORT" in
        ''|*[!0-9]*|??????*) die "Invalid port: $PORT" ;;
    esac
    if [ "$PORT" -lt 1 ] || [ "$PORT" -gt 65535 ]; then
        die "Invalid port: $PORT"
    fi
    case "$INTERVAL" in
        [0-9]*[smh]) ;;
        *) die "Invalid interval: $INTERVAL" ;;
    esac
    case "$INTERVAL" in
        *[!0-9.smh]*) die "Invalid interval: $INTERVAL" ;;
    esac
}

# ---- Pre-flight checks ----------------------------------------------------

check_root() {
    [ "$(id -u)" -eq 0 ] || die "This script must be run as root."
}

check_deps() {
    command -v tc > /dev/null 2>&1 || [ -x /sbin/tc ] || [ -x /usr/sbin/tc ] ||
        die "tc (iproute2) is required, but was not found."
    log_ok "The dependencies are present."
}

# ---- Architecture detection -----------------------------------------------

# Prints "le" on a little-endian MIPS system, and nothing on a big-endian one.
# The output completes the name of a release asset, e.g., linux-mipsle. It
# cannot be derived from "uname -m", which prints "mips" for both.
detect_mips_endianness() {
    # DISTRIB_ARCH starts with mipsel or mips64el on a little-endian system.
    if [ -f /etc/openwrt_release ]; then
        local dist_arch
        dist_arch=$(grep '^DISTRIB_ARCH=' /etc/openwrt_release 2>/dev/null | head -1 | cut -d"'" -f2)
        case "$dist_arch" in
            mipsel*|mips64el*) echo "le"; return ;;
            mips*) return ;;
        esac
    fi

    # Some MIPS kernels report the byte order.
    if [ -r /proc/cpuinfo ]; then
        local order
        order=$(grep -i 'byte order' /proc/cpuinfo 2>/dev/null | head -1 | tr '[:upper:]' '[:lower:]')
        case "$order" in
            *little*) echo "le"; return ;;
            *big*)    return ;;
        esac
    fi

    # The header of any native binary states the byte order.
    if command -v readelf >/dev/null 2>&1 && [ -r /bin/sh ]; then
        if readelf -h /bin/sh 2>/dev/null | grep -qi 'little endian'; then
            echo "le"; return
        elif readelf -h /bin/sh 2>/dev/null | grep -qi 'big endian'; then
            return
        fi
    fi
}

detect_arch() {
    local arch suffix
    arch=$(uname -m)
    case "$arch" in
        x86_64)           echo "linux-amd64" ;;
        aarch64|arm64)    echo "linux-arm64" ;;
        armv7l)           echo "linux-armv7" ;;
        armv6l)           echo "linux-armv6" ;;
        i386|i686)        echo "linux-386" ;;
        mips)
            suffix=$(detect_mips_endianness)
            echo "linux-mips${suffix}" ;;
        mipsel|mipsle)    echo "linux-mipsle" ;;
        mips64)
            suffix=$(detect_mips_endianness)
            echo "linux-mips64${suffix}" ;;
        mips64el|mips64le) echo "linux-mips64le" ;;
        *)
            die "Unsupported architecture: $arch"
            ;;
    esac
}

detect_os() {
    if [ -f /etc/openwrt_release ]; then
        echo "openwrt"
    elif command -v systemctl > /dev/null 2>&1; then
        echo "systemd"
    else
        echo "linux"
    fi
}

# ---- Download & installation ----------------------------------------------

# Saves a URL to a file with the first tool that succeeds. Some versions of wget
# on OpenWrt lack HTTPS support, so a failure does not rule out the next tool.
fetch() {
    local url="$1" file="$2"
    if command -v curl > /dev/null 2>&1 && curl -fsSL "$url" -o "$file"; then return 0; fi
    if command -v wget > /dev/null 2>&1 && wget -q -O "$file" "$url"; then return 0; fi
    if command -v uclient-fetch > /dev/null 2>&1 && uclient-fetch -q -O "$file" "$url"; then return 0; fi
    die "The download failed: $url"
}

# Replaces a file in one step, as a running program cannot be overwritten.
install_file() {
    local source="$1" target="$2"
    mkdir -p "$(dirname "$target")"
    cp "$source" "${target}.new"
    chmod 755 "${target}.new"
    mv "${target}.new" "$target"
}

install_binary() {
    local name
    name="${SERVICE_NAME}-$(detect_arch)"
    log_info "Downloading ${name}..."
    fetch "${REPO_URL}/releases/latest/download/${name}.tar.gz" "${TMP_DIR}/archive.tar.gz"
    tar -xzf "${TMP_DIR}/archive.tar.gz" -C "$TMP_DIR" || die "The archive could not be extracted."
    install_file "${TMP_DIR}/${name}" "$BINARY_PATH"
    log_ok "The binary was installed at ${BINARY_PATH}."
}

# ---- OpenWrt ----------------------------------------------------------------

# Installs a file of the repository at the same path on the device. The file is
# taken from the clone that holds this script, or else from GitHub.
install_openwrt_file() {
    local path="$1" source="${SCRIPT_DIR}/$1"
    if [ ! -f "$source" ]; then
        source="${TMP_DIR}/$(basename "$path").script"
        fetch "${RAW_URL}/${path}" "$source"
    fi
    sed -e "s/^PORT=.*/PORT=\"${PORT}\"/" -e "s/^INTERVAL=.*/INTERVAL=\"${INTERVAL}\"/" \
        "$source" > "${TMP_DIR}/edited"
    install_file "${TMP_DIR}/edited" "/${path}"
}

install_openwrt_service() {
    local init="/etc/init.d/${SERVICE_NAME}"
    log_info "Installing the procd service..."
    install_openwrt_file "etc/init.d/${SERVICE_NAME}"
    install_openwrt_file "etc/hotplug.d/iface/99-${SERVICE_NAME}"
    "$init" enable || die "The service could not be enabled."
    "$init" stop 2> /dev/null || true
    "$init" start || die "The service could not be started."
    "$init" enabled || die "The service was started, but is not enabled at boot."
    log_ok "The service was enabled and started."
}

# ---- systemd ----------------------------------------------------------------

install_systemd_service() {
    log_info "Installing the systemd service..."

    cat > /etc/systemd/system/${SERVICE_NAME}.service << SVCEOF
[Unit]
Description=Live statistics of CAKE
After=network.target
Wants=network.target

[Service]
Type=simple
ExecStart=${BINARY_PATH} -port ${PORT} -interval ${INTERVAL}
Restart=on-failure
RestartSec=5
StandardOutput=journal
StandardError=journal
SyslogIdentifier=${SERVICE_NAME}

[Install]
WantedBy=multi-user.target
SVCEOF

    systemctl daemon-reload
    systemctl enable "$SERVICE_NAME"
    systemctl restart "$SERVICE_NAME"
    log_ok "The service was enabled and started."
}

# ---- Main -----------------------------------------------------------------

main() {
    parse_options "$@"
    check_root
    check_deps
    TMP_DIR=$(mktemp -d)
    trap 'rm -rf "$TMP_DIR"' EXIT
    trap 'exit 1' INT TERM

    install_binary
    case "$(detect_os)" in
        openwrt) install_openwrt_service ;;
        systemd) install_systemd_service ;;
        linux)
            log_warn "No supported service manager was found."
            log_info "Start the program with: ${BINARY_PATH} -port ${PORT} -interval ${INTERVAL}"
            ;;
    esac
    log_info "The web interface is at http://<device-ip>:${PORT}."
}

main "$@"
