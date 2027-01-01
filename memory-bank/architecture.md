# Architecture — HomeServerGUI (HomeServerUI)

## Core Objective
Lightweight Linux home server management web UI (replacement for Webmin). A single
static Go binary serves an embedded Vue 3 SPA and talks directly to the host OS
(PAM auth, systemd, apt/dnf/pacman/zypper/apk, Docker, disks).

## Tech Stack
- **Backend**: Go 1.24, stdlib only (zero external Go deps — `go.mod` has no requires).
- **Frontend**: Vue 3 + TypeScript + Vite + Pinia + Vue Router + Tailwind CSS + Axios. Node >= 24 required only at build time; the built SPA is embedded into the Go binary (`internal/server/webdist`).
- **Realtime**: SSE (`/api/metrics/stream`, `/api/packages/stream`-style logs, `/ws`).
- **Targets**: linux amd64, arm64, armv7 (CGO_ENABLED=0). Installed to `/etc/homeserver-ui/config.json` config path.

## Directory Map
- `cmd/homeserver-ui/main.go` — Go entry point. Loads config, starts HTTP server, graceful shutdown. Also re-invokes itself as a **file helper** (`files.HelperArg`) to run file ops with the signed-in Linux user's permissions.
- `internal/` — ALL Go backend code:
  - `server/` — HTTP mux, all handlers (`server.go`), ops, reboot, package streaming. Serves embedded SPA.
  - `auth/` — PAM/`/etc/shadow` login; session cookie.
  - `config/` — JSON config load.
  - `disks/`, `files/`, `docker/`, `metrics/`, `network/`, `packages/`, `services/`, `users/`, `terminal/` — one package per domain; `terminal/` runs a real shell on a PTY (stdlib ioctl PTY, no external deps) as the session user.
- `web/` — ALL Node/JS/TS code (Vue app): `src/components/*.vue` (one per page), `src/store/*.ts` (Pinia), `src/router/index.ts`, `src/main.ts`.
- `build/` — install.sh, release packaging. `Makefile` — build orchestration.

## API Surface (all under `/api`, registered in `internal/server/server.go`)
- auth: `/auth/login|logout|me` — branding: `/branding` — settings: `/settings`
- metrics: `/metrics`, `/metrics/stream` (SSE)
- files: `/files/browse|read|write|create|mkdir|delete|rename|copy|move|chmod|chown|upload|download|pinned...` — copy is recursive, move works across filesystems
- disks: `/disks`, `/disks/usage|fstab|mount|unmount|permissions|tools|partition/...` (mutating = `privileged()`)
- packages: `/packages`, `/packages/search|status|updates|update|upgrade|clean`
- docker: `/docker/info`, `/docker/containers`, `/containers/start|stop|restart|logs`
- system: `/system/network`, `/system/reboot`, `/system/reboot-required`, `/system/shutdown`
- users: `/users`, `/users/groups` — services: `/services/`
- terminal: `POST /terminal` (start shell as session user), `GET /terminal/stream?id` (SSE raw output), `POST /terminal/input`, `POST /terminal/resize` — gated by `features.terminal`; sessions owned by the opening user
- Access control via `s.privileged()` / `s.allow(handler, groups...)` middleware.

## Data Flow
Browser (Vue SPA, Axios) → HTTP/JSON + SSE → Go mux in `internal/server` → domain package (`internal/<domain>`) → host OS (shell commands, PAM, docker engine, /proc, /etc/fstab). No external database; state lives on the host filesystem. No Node↔Go runtime communication — Node exists only to compile `web/` into the embedded `webdist`.

## External Dependencies
- Go: none (stdlib only). Frontend npm: vue, pinia, vue-router, axios, tailwindcss, vite.
- Host system: PAM, systemd, package manager, Docker daemon (optional), lsblk/mount tools.
