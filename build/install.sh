#!/usr/bin/env bash
#
# HomeServerUI One-Line Installer
# curl -fsSL https://raw.githubusercontent.com/marcio-af-oliveira/HomeServerGUI/main/build/install.sh | sudo bash
#
set -euo pipefail

# Configuration
BINARY_NAME="homeserver-ui"
INSTALL_DIR="/usr/local/bin"
CONFIG_DIR="/etc/homeserver-ui"
DATA_DIR="/var/lib/homeserver-ui"
SERVICE_NAME="homeserver-ui"
DEFAULT_PORT="4500"
GITHUB_API="https://api.github.com"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Diagnostics go to stderr so functions can return values on stdout
# (e.g. get_latest_version is captured via $(...)).
log_info()  { echo -e "${BLUE}[INFO]${NC} $*" >&2; }
log_ok()    { echo -e "${GREEN}[OK]${NC} $*" >&2; }
log_warn()  { echo -e "${YELLOW}[WARN]${NC} $*" >&2; }
log_err()   { echo -e "${RED}[ERR]${NC} $*" >&2; }

# Detect Architecture
detect_arch() {
    local arch
    arch=$(uname -m)
    case "$arch" in
        armv7l|armv7)    echo "armv7" ;;
        aarch64|armv8)   echo "arm64" ;;
        x86_64|amd64)    echo "amd64" ;;
        i386|i686)       echo "386" ;;
        *)               log_err "Unsupported architecture: $arch"; exit 1 ;;
    esac
}

# Detect OS
detect_os() { echo "linux"; }

# Install Go if not present
install_go() {
    local arch="$1"
    log_info "Go is not installed. Installing Go..."
    
    # Try apt-get first (Debian/Ubuntu/Raspberry Pi OS)
    if command -v apt-get &>/dev/null; then
        if apt-get update -qq 2>/dev/null && apt-get install -y -qq golang-go 2>/dev/null; then
            log_ok "Go installed via apt-get"
            return 0
        fi
    fi
    
    # Fallback: manual Go download for ARM
    local go_version="1.24"
    local go_dir="/usr/local/go"
    if [ -d "$go_dir" ]; then
        rm -rf "$go_dir"
    fi
    
    cd /tmp
    if [ "$arch" = "arm64" ]; then
        curl -fsSL "https://go.dev/dl/go${go_version}.linux-arm64.tar.gz" -o go.tar.gz
    else
        curl -fsSL "https://go.dev/dl/go${go_version}.linux-armv6l.tar.gz" -o go.tar.gz
    fi
    tar -C /usr/local -xzf go.tar.gz
    export PATH="/usr/local/go/bin:$PATH"
    go version && return 0
    
    log_err "Failed to install Go"
    exit 1
}

# Get Latest Version (from GitHub release)
get_latest_version() {
    local version
    # Use grep -oP to extract just the tag name, redirect stderr to suppress warnings
    version=$(curl -fsSL "${GITHUB_API}/repos/marcio-af-oliveira/HomeServerGUI/releases/latest" 2>/dev/null | \
        grep -oP ' "tag_name": "\K[^"]+' || true)
    
    if [ -z "$version" ]; then
        log_warn "Could not fetch latest release from GitHub, falling back to 'v1.0.0'"
        version="v1.0.0"
    fi
    echo "$version"
}

# Download Binary
download_binary() {
    local arch="$1" version="$2"
    local os
    os=$(detect_os)
    local filename="${BINARY_NAME}-${os}-${arch}"
    local url="https://github.com/marcio-af-oliveira/HomeServerGUI/releases/download/${version}/${filename}"

    log_info "Downloading ${BINARY_NAME} ${version} for ${os}/${arch}..."
    curl -fsSL -o "/tmp/${BINARY_NAME}" "${url}" || {
        log_err "Failed to download from ${url}"
        log_info "Attempting to build from source..."
        build_from_source "$arch"
    }
    chmod +x "/tmp/${BINARY_NAME}"
}

# Build from Source (fallback)
build_from_source() {
    local arch="$1"

    if ! command -v npm &>/dev/null; then
        log_err "Source build requires Node.js/npm to compile frontend assets."
        log_err "Install Node.js and retry, or use a published release binary."
        exit 1
    fi

    if ! command -v go &>/dev/null; then
        log_info "Go not installed. Installing Go..."
        install_go "$arch"
    fi
    
    log_info "Building ${BINARY_NAME} from source for ${arch}..."
    local tmpdir
    tmpdir=$(mktemp -d)
    git clone --depth 1 "https://github.com/marcio-af-oliveira/HomeServerGUI.git" "${tmpdir}" 2>/dev/null || {
        log_err "Failed to clone repository."
        exit 1
    }
    cd "${tmpdir}"

    log_info "Building frontend assets for embed..."
    (cd web && npm ci && npm run build)

    case "$arch" in
        armv7)   CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -o "/tmp/${BINARY_NAME}" ./cmd/homeserver-ui/ ;;
        arm64)   CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o "/tmp/${BINARY_NAME}" ./cmd/homeserver-ui/ ;;
        amd64)   CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o "/tmp/${BINARY_NAME}" ./cmd/homeserver-ui/ ;;
        *) log_err "Unsupported arch for source build: $arch"; exit 1 ;;
    esac
    cd - >/dev/null
    rm -rf "${tmpdir}"
}

# Install Binary
install_binary() {
    log_info "Installing ${BINARY_NAME} to ${INSTALL_DIR}/..."
    install -D -m 0755 "/tmp/${BINARY_NAME}" "${INSTALL_DIR}/${BINARY_NAME}"
    rm -f "/tmp/${BINARY_NAME}"
    log_ok "${BINARY_NAME} installed to ${INSTALL_DIR}/${BINARY_NAME}"
}

# Create Directories
create_dirs() {
    log_info "Creating configuration and data directories..."
    mkdir -p "${CONFIG_DIR}"
    mkdir -p "${DATA_DIR}"
    chmod 0755 "${CONFIG_DIR}" "${DATA_DIR}"
}

# Create Default Config with port 4500
create_config() {
    local port="$1"
    local config_file="${CONFIG_DIR}/config.json"
    if [ ! -f "${config_file}" ]; then
        log_info "Creating default configuration at ${config_file}..."
        cat > "${config_file}" <<EOF
{
  "version": "1.0.0",
  "server": {
    "host": "0.0.0.0",
        "port": "${port}",
    "read_timeout": 30,
    "write_timeout": 30,
    "idle_timeout": 120
  },
  "auth": {
    "session_timeout": 86400,
    "require_sudo": true,
    "default_port": "4500"
  },
  "ui": {
    "title": "HomeServerUI",
    "accent_color": "#3b82f6",
    "dark_mode": true
  },
  "docker": {
    "enabled": true,
    "host": "unix:///var/run/docker.sock"
  },
  "features": {
    "metrics": true,
    "packages": true,
    "files": true,
    "disks": true,
    "users": true,
    "docker": true
  }
}
EOF
        chmod 0640 "${config_file}"
        log_ok "Default configuration created."
    else
        log_warn "Configuration already exists at ${config_file}, skipping."
    fi
}

# Create Systemd Service
create_systemd_service() {
    local port="$1"
    local service_file="/etc/systemd/system/${SERVICE_NAME}.service"
    log_info "Creating systemd service at ${service_file}..."
    cat > "${service_file}" <<EOF
[Unit]
Description=HomeServerUI - Lightweight Linux Home Server Management Web UI
After=network.target docker.service
Wants=network.target

[Service]
Type=simple
ExecStart=${INSTALL_DIR}/${BINARY_NAME} --config ${CONFIG_DIR}/config.json
Restart=always
RestartSec=5
WorkingDirectory=${DATA_DIR}
Environment=HOMESERVER_UI_PORT=${port}

[Install]
WantedBy=multi-user.target
EOF
    systemctl daemon-reload
    systemctl enable "${SERVICE_NAME}"
    if systemctl is-active --quiet "${SERVICE_NAME}"; then
        systemctl restart "${SERVICE_NAME}"
        log_ok "Systemd service restarted with the new binary."
    else
        systemctl start "${SERVICE_NAME}"
        log_ok "Systemd service created, enabled, and started."
    fi
}

# Uninstall
uninstall() {
    log_warn "Uninstalling ${BINARY_NAME}..."
    systemctl stop "${SERVICE_NAME}" 2>/dev/null || true
    systemctl disable "${SERVICE_NAME}" 2>/dev/null || true
    rm -f "/etc/systemd/system/${SERVICE_NAME}.service"
    systemctl daemon-reload
    rm -f "${INSTALL_DIR}/${BINARY_NAME}"
    rm -rf "${CONFIG_DIR}"
    rm -rf "${DATA_DIR}"
    log_ok "${BINARY_NAME} uninstalled successfully."
}

# Login verifies Linux passwords through the PAM unix_chkpwd helper (needed for
# yescrypt hashes, the default on Debian 12 / Raspberry Pi OS Bookworm).
check_auth_helper() {
    local p
    for p in /usr/sbin/unix_chkpwd /sbin/unix_chkpwd /usr/bin/unix_chkpwd /bin/unix_chkpwd /usr/lib/unix_chkpwd; do
        [[ -x "$p" ]] && return 0
    done
    log_warn "unix_chkpwd not found: only MD5/SHA-256/SHA-512 password hashes can be verified (needs openssl)."
    log_warn "On Debian/Ubuntu/Raspberry Pi OS install it with: apt-get install libpam-modules-bin"
}

# Get Local IP
get_local_ip() {
    ip -o -4 addr show | awk '{print $4}' | cut -d/ -f1 | grep -v '127.0.0.1' | head -1 || echo "localhost"
}

# Main
main() {
    local arch version port=""
    local from_source="false"

    # Parse arguments
    while [[ $# -gt 0 ]]; do
        case "$1" in
            --uninstall)
                uninstall
                exit 0
                ;;
            --port)
                port="$2"
                shift 2
                ;;
            --from-source)
                from_source="true"
                shift
                ;;
            --help|-h)
                echo "Usage: $0 [--port PORT] [--from-source] [--uninstall] [--help]"
                echo ""
                echo "Options:"
                echo "  --port PORT    Set the listening port (default: ${DEFAULT_PORT})"
                echo "  --from-source  Build from source instead of downloading release binary"
                echo "  --uninstall    Remove HomeServerUI completely"
                echo "  --help         Show this help message"
                exit 0
                ;;
            *)
                log_err "Unknown option: $1"
                exit 1
                ;;
        esac
    done

    # Must run as root
    if [[ $EUID -ne 0 ]]; then
        log_err "This installer must be run as root (use sudo)."
        exit 1
    fi

    arch=$(detect_arch)
    log_info "Detected architecture: ${arch}"

    if [[ -n "${port:-}" ]]; then
        # Validate port
        if ! [[ "$port" =~ ^[0-9]+$ ]] || [ "$port" -lt 1 ] || [ "$port" -gt 65535 ]; then
            log_err "Invalid port: $port"
            exit 1
        fi
    else
        port="${DEFAULT_PORT}"
        log_info "No port specified, using default: ${port}"
    fi

    version=$(get_latest_version)
    log_info "Latest version: ${version}"

    if [[ "$from_source" == "true" ]]; then
        log_info "Building from source by request (--from-source)."
        build_from_source "$arch"
    else
        download_binary "$arch" "$version"
    fi
    install_binary
    create_dirs
    create_config "$port"
    check_auth_helper
    create_systemd_service "$port"

    local ip
    ip=$(get_local_ip)
    echo ""
    echo "============================================================="
    log_ok "HomeServerUI installed successfully!"
    echo ""
    echo "  Access URL: http://${ip}:${port}"
    echo "  Config:     ${CONFIG_DIR}/config.json"
    echo "  Service:    systemctl status ${SERVICE_NAME}"
    echo "  Logs:       journalctl -u ${SERVICE_NAME} -f"
    echo ""
    echo "============================================================="
}

main "$@"
