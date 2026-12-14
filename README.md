# HomeServerUI

Lightweight, fast, and responsive Linux Home Server Management Web UI — a modern replacement for heavy tools like Webmin.

[![GitHub](https://img.shields.io/badge/go-1.24+-blue.svg)](https://golang.org/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

Repository: https://github.com/marcio-af-oliveira/HomeServerGUI

## Features

- **Dashboard**: Real-time CPU, memory, temperature, and network metrics
- **Package Manager**: Universal support for apt, dnf/yum, pacman, zypper, apk
- **File Manager**: Full filesystem browser with text editor, image/video preview
- **Disk Management**: Mount/unmount drives, fstab management, disk encryption
- **User Management**: Create, modify, delete system users and groups
- **Docker Management**: Container lifecycle, live logs, image/volume overview
- **Authentication**: Authenticate users directly against host Linux system credentials (via PAM / `/etc/shadow`)
- **Arch**: Native binaries for armv7, arm64, amd64 (single static executable)
- **Real-time Updates**: SSE for live metrics and container logs

## Installation

### One-Line Installer (Recommended)

```bash
sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/marcio-af-oliveira/HomeServerGUI/main/build/install.sh)"
```

Or with a custom port:

```bash
sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/marcio-af-oliveira/HomeServerGUI/main/build/install.sh)" -- -p 9090
```

### Uninstall

```bash
sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/marcio-af-oliveira/HomeServerGUI/main/build/install.sh)" -- --uninstall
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

The frontend is embedded into the Go binary during build. Node.js is required only on the build machine and is not required on target devices.

## Architecture Support

| Architecture | GOARCH | GOARM | Notes |
|-------------|--------|-------|-------|
| ARMv7 (32-bit) | arm | 7 | Raspberry Pi 2/3, 32-bit ARM boards |
| ARMv8/ARM64 (64-bit) | arm64 | - | Raspberry Pi 4/5, 64-bit ARM servers |
| AMD64 (x86_64) | amd64 | - | Intel/AMD 64-bit servers and desktops |

## Security

- Authentication against the host's Linux accounts (`/etc/shadow`, verified through the PAM `unix_chkpwd` helper, so yescrypt hashes work; falls back to `openssl` for older hash types). Every account with a usable password can sign in; locked accounts cannot
- **Files are accessed as the signed-in user.** Each file operation runs in a short-lived child process that first drops to that user's UID, GID and groups, so the kernel decides what is allowed and anything else fails with a permission error
- System-wide actions need a group, checked on every request: **Docker** needs the `docker` group, **package updates and rebooting** need `sudo` (or `wheel`), and **mounting disks, user management and changing settings** need the `root` group (`sudo usermod -aG root <user>`). Members of the `root` group may do everything. Everyone else can look but not change
- Pinned folders are stored per user; pinning only saves a path and never grants access
- When installed updates need a reboot (for example a new kernel), a notice appears for everyone and users allowed to reboot get a button for it in the top bar
- Every API route except login and the public title/colour requires a session, re-checked on every request (a deleted account is locked out immediately); routes added in the future are protected by default
- HTTP-only, SameSite=Strict session cookies (marked Secure when served over HTTPS)
- Failed logins are rate limited per client address
- The server runs as root so it can verify passwords and switch to other users; keep it on a trusted network or behind an HTTPS reverse proxy, since the built-in server speaks plain HTTP

## Running Multiple Instances Behind One Domain

If you publish more than one HomeServerUI instance through the same browser origin (for example one domain with different proxy paths), HomeServerUI now generates a unique cookie name per instance automatically.

The generated name is deterministic and based on the configured server identity (UI title, host, port), so each instance keeps an independent session by default.

You can still override it manually in `/etc/homeserver-ui/config.json` if needed:

```json
{
	"auth": {
		"session_cookie_name": "homeserver_ui_session_a"
	}
}
```

Use a different value on the other server, for example `homeserver_ui_session_b`, then restart both services.

## License

MIT License
