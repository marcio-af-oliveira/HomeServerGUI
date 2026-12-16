# System Patterns — HomeServerUI

## Overall Architecture
**Single Go binary = API server + static file host + auth + domain logic.**
The Vue SPA is compiled by Vite into `internal/server/webdist/` and embedded
with `//go:embed all:webdist` (see `init()` in `internal/server/server.go`).
The frontend is served by the same process that serves `/api/*` — there is no
separate frontend server in production.

```
Browser (Vue SPA)
  │  Axios JSON + SSE/WS
  ▼
internal/server.Server  ── middleware chain: CORS → logging → auth → mux
  │                        (authMiddleware protects all /api/* except /api/auth/* and /api/branding, plus /ws)
  ├─ internal/auth       Verifier (/etc/shadow) + SessionManager (cookie)
  ├─ internal/config     JSON config (defaults if file missing)
  ├─ internal/<domain>   disks, files, docker, metrics, packages, services, users, network
  ▼
Host OS: /proc, /etc/shadow|fstab, systemctl, package manager, docker.sock, lsblk/mount
```

## Key Structural Decisions
1. **Manager structs per domain.** Each `internal/<domain>` package exposes a
   `Manager` (e.g. `packages.NewManager()`, `docker.NewManager(host, enabled)`)
   constructed once in `server.New()` and held on the `Server` struct.
2. **Defense in depth on authorization.** Route-level middleware (`s.privileged`,
   `s.allow(h, groups...)`) wraps mutating routes; capability = root group or a
   named group (`docker` → docker routes, `sudo`/`wheel` → package routes).
   Root group grants everything; file access runs as the logged-in user instead.
3. **Sessions are re-validated every request** (`sessionFor`): cookie → session
   lookup → `AccountValid(username, uid)` so sessions die with deleted accounts.
   Failed logins are rate-limited per IP/user (`failedLogins`, `blockedUntil`).
4. **Cookie naming avoids collisions** when several instances run on one host:
   the cookie name is derived from `auth.session_cookie_name` or a slug of the
   UI title/host (with legacy fallback cookie `session`).
5. **Privilege helper pattern.** `main.go` re-executes itself with
   `files.HelperArg` to run file operations with the signed-in user's
   permissions; the server process itself runs elevated.
6. **Background work** (package update auto-check) runs on a cancellable
   context (`bgCancel`), interval read from config each tick.
7. **SSE for progress.** Metrics stream, package operation progress, and
   container logs stream over SSE/WebSocket (`packages_stream.go`, `ops.go`).

## Config Model (`/etc/homeserver-ui/config.json`)
Sections: `server` (host/port/timeouts; port also overridable via
`HOMESERVER_UI_PORT` env), `auth` (session_timeout, require_sudo,
session_cookie_name), `ui` (title/accent/dark), `packages`
(check_interval_minutes, 0 = off), `docker` (enabled, host — default
`unix:///var/run/docker.sock`), `features` (metrics/packages/files/disks/
users/docker toggles). Defaults in `config.DefaultConfig()`, port default 4500.

## Error Handling Pattern
- Domain packages return `error`; sentinel errors where meaningful
  (`auth.ErrInvalidCredentials`, `auth.ErrAccountDisabled`).
- Handlers convert to HTTP via `writeError(w, status, msg)` JSON helper.
- `log.Fatalf` only in `main.go` at startup; the server logs and returns errors otherwise.
- Graceful shutdown: SIGINT/SIGTERM → `srv.Shutdown` with 10s context.

## Frontend Patterns
- Axios response interceptor: any non-auth 401 clears the user and redirects
  to `login` with a `redirect` query (implemented in `web/src/main.ts`).
- Router guard calls `auth.ensureLoaded()` then redirects based on
  `isAuthenticated`; `meta.public` marks login route.
- Pinia stores per concern: `auth`, `branding`, `main`, `packages`, `system`,
  `theme`, `ui`. Components are one page each under `web/src/components/`.
