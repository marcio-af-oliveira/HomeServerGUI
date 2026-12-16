# Product Context — HomeServerUI

## Why It Exists
Home servers are typically managed via SSH or heavy web panels (Webmin). This
project gives a modern, fast, low-footprint UI that a hobbyist installs in one
command and that never gets in the way: it reads the real system state, not a
copy of it.

## Target Users
Self-hosters and homelab owners running Linux (Debian/Ubuntu, Fedora/RHEL,
Arch, Alpine, openSUSE) on x86_64 or ARM boards, including Raspberry Pi.

## Problems Solved
- One panel instead of many SSH sessions and CLI tools.
- Works with the system's real users and groups — no in-app accounts to manage.
- Runs on weak hardware: single static Go binary, no runtime deps, no DB.
- Safe delegation: capabilities tied to existing Unix groups (docker, sudo/wheel, root).

## Feature Map (one Vue page per feature, one Go package per domain)
| Feature | Frontend (`web/src/components/`) | Backend (`internal/`) | Backing system tools |
|---|---|---|---|
| Dashboard (CPU/RAM/temp/net) | Dashboard.vue | metrics | /proc, SSE stream |
| File manager (browse/edit/upload/chmod/pins) | Files.vue | files | runs as the logged-in user via a self-invoked helper process |
| Disks (mount, fstab, partition, format, label) | Disks.vue | disks | lsblk, mount, mkfs, etc. |
| Packages (search/update/upgrade/clean) | Packages.vue | packages | apt, dnf/yum, pacman, zypper, apk (auto-detected) |
| Services (systemd) | Services.vue | services | systemctl |
| Users & groups | Users.vue | users | useradd/groupadd et al. |
| Docker (containers, logs, start/stop/restart) | Docker.vue | docker | Docker daemon via unix socket |
| Network info | — | network | ip/hostname data |
| Power (reboot/shutdown, reboot-required) | App.vue (header) | server/reboot.go | systemctl reboot/poweroff |
| Settings & branding | Settings.vue | server (settings/branding) | config.json |

## UX Principles
- Session cookie auth; any 401 on an API call redirects to the login page (Axios interceptor in `web/src/main.ts`).
- Router guard only decides which screen to show — **the server is the source of truth** for authorization.
- Dark mode default; theme + accent color persisted client-side; branding (title/logo/accent) served publicly from `/api/branding`.
- Long operations (package ops) stream progress to the UI via SSE.
