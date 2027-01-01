# Progress — HomeServerUI

**Read `activeContext.md` for the current task. This file tracks the longer arc.**

## What Works (implemented and shipped)
- Auth: /etc/shadow login, sessions with re-validation, cookie naming per
  instance, failed-login rate limiting, logout, /api/auth/me.
- Dashboard: live CPU/RAM/temperature/network via SSE (`/api/metrics/stream`).
- Files: browse, read/write, create/mkdir, delete, rename, copy, chmod/chown,
  upload/download, pinned files (persisted in /etc/homeserver-ui/pinned.json),
  all executed as the signed-in user via the self-invoked helper.
- Disks: list, usage, mount/unmount, fstab, partition create/delete/format/
  label/name, permissions — privileged operations gated to root group.
- Packages: universal manager (apt/dnf/yum/pacman/zypper/apk), search, status,
  updates, update/upgrade/clean with SSE progress, background auto-check.
- Services: systemd list/start/stop/restart/status.
- Users: manage system users and groups.
- Docker: info, container list/start/stop/restart, logs; gated to docker group.
- System: network info, reboot, shutdown, reboot-required indicator.
- Terminal: interactive shell on a PTY as the signed-in user (SSE output +
  POST input/resize, xterm.js UI at /terminal), gated by features.terminal.
- Files: Copy (recursive, symlink-preserving) and Move (cross-filesystem
  fallback) with a destination-folder select in the Files UI.
- Settings & branding: title, accent color, logo, dark mode; feature toggles.
- Build: multi-arch release pipeline (Makefile + GitHub Actions, tag-driven).

## In Progress
- See `activeContext.md` (kept empty when nothing is active).

## Recent History (newest first)
- eb38c6e — dependency vulnerability fixes (web/package.json).
- cdb6476 — fixed cookie collision (per-instance session cookie name).
- 022a462 — logo + hardened proxy requests; favicon/logo assets.
- 70eeada / ccdea90 — reboot popup and restart button UX fixes.
- 4ba73e9 — shutdown button, better operation progress visuals.
- c0c8049 — UI tidy across Dashboard/Disks/Login + PAM auth work.
- 9a9042b — services feature + disks/network/packages updates.

## Known Issues / Watch Items
- **Zero tests until 2025-12-14**; `internal/terminal` + `internal/server`
  now have the first tests. The rest of the matrix in `testing.md` is still open.
- Main JS bundle is ~600 kB minified since xterm.js joined — consider
  code-splitting Terminal.vue (Vite emits a chunk-size warning).
- No frontend test runner configured; only `go test ./...` exists beyond the
  new terminal tests.
- Version-dependent: Node 24 required (engines pin `>=24 <25`).
- `go.mod.bak` sits in the repo root (leftover artifact).
- Legacy `session` cookie fallback exists for old deployments — keep until
  all installs have migrated.

## Roadmap / Candidate Next Steps
- Add frontend tests (e.g. Vitest) once a CI gate for them is agreed.
- Expand Docker view (images/volumes overview is advertised but thin).
- Consider hardening WebSocket auth parity with SSE endpoints.
