# HomeServerUI

Lightweight, fast, and responsive Linux Home Server Management Web UI — a modern replacement for heavy tools like Webmin.

[![GitHub](https://img.shields.io/badge/go-1.22+-blue.svg)](https://golang.org/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Releases](https://img.shields.io/github/release/homeserver-ui/homeserver-ui.svg)](https://github.com/homeserver-ui/homeserver-ui/releases)

## Features

- **Dashboard**: Real-time CPU, memory, temperature, and network metrics
- **Package Manager**: Universal support for apt, dnf/yum, pacman, zypper, apk
- **File Manager**: Full filesystem browser with text editor, image/video preview
- **Disk Management**: Mount/unmount drives, fstab management
- **User Management**: Create, modify, delete system users and groups
- **Docker Management**: Container lifecycle, live logs
- **Authentication**: PAM / /etc/shadow authentication with secure HTTP-only session cookies
- **Arch**: Native binaries for armv7, arm64, amd64 (single static executable)
- **Real-time Updates**: SSE and WebSocket for live metrics and container logs

## Installation

### One-Line Installer (Recommended)

```bash
sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/homeserver-ui/homeserver-ui/main/build/install.sh)"
```

Or with a custom port:

```bash
sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/homeserver-ui/homeserver-ui/main/build/install.sh)" -- --port 9090
```

### Uninstall

```bash
sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/homeserver-ui/homeserver-ui/main/build/install.sh)" -- --uninstall
```

### Manual Build from Source

```bash
# Build all architectures
make build

# Build specific architecture
make build-armv7   # 32-bit ARM (ARMv7, GOARM=7)
make build-arm64   # 64-bit ARM (ARMv8, Raspberry Pi 4/5, etc.)
make build-amd64   # x86_64

# Create release tarballs
make release

# Install locally (amd64 only)
make install
```

## Architecture Support

| Architecture | GOARCH | GOARM | Notes |
|-------------|--------|-------|-------|
| ARMv7 (32-bit) | arm | 7 | Raspberry Pi 2/3, 32-bit ARM boards |
| ARMv8/ARM64 (64-bit) | arm64 | - | Raspberry Pi 4/5, 64-bit ARM servers |
| AMD64 (x86_64) | amd64 | - | Intel/AMD 64-bit servers and desktops |

## Security

- Authentication against host Linux credentials (`/etc/shadow`)
- HTTP-only, secure session cookies
- Only users with sudo/root privileges can log in
- All system operations require authenticated session

## License

MIT License
