# Testing — HomeServerUI

## Current Test Inventory
First tests landed with the terminal feature (2025-12-14):
- `internal/terminal/terminal_test.go` — passwd shell parsing, parseUint32,
  account resolution, manager owner isolation, close idempotency, and a real
  PTY integration test (spawns a shell, echoes a probe, resizes; skips when
  /dev/ptmx is unavailable).
- `internal/server/terminal_test.go` — parseTerminalDim table, disabled
  feature 403, method 405, unauthenticated 401, invalid body 400, unknown
  session 404 on all four terminal handlers, plus
  `TestTerminalStreamCleanupOnClientDisconnect` (PTY stream handler must
  return and remove the session when the request context is canceled).
- `internal/files/files_test.go` — copy content/mode preservation, recursive
  directory copy with symlinks, move within a filesystem, move refusals,
  and a real cross-device move via /dev/shm (skips when unavailable).
Everything else is still untested; `make test` covers only `internal/terminal`,
`internal/server`, and `internal/files`.

## MANDATE — Non-Negotiable
1. **Every new feature or bugfix MUST include tests** covering the changed
   behavior, before the task is considered complete.
2. **Every code change MUST run `make test` (Go) before completion** — and
   `cd web && npx vue-tsc --noEmit && npm run build` when frontend code changed.
   Never claim "done" without a passing test run in the trajectory.
3. **Every bugfix MUST first include a failing test** that reproduces the bug
   (regression test), then the fix that makes it pass.
4. Tests, fixes, and refactors ship in the same change set — no "tests later".

## Commands
- Go: `make test` (runs `go test ./...`) · coverage: `go test ./... -cover`
- Go vet (run with tests): `make vet`
- Frontend (once a runner is added): `cd web && npm run test` (target: Vitest;
  `npm ci` first — Node >= 24 < 25).

## Go Test Rules
- **Stdlib `testing` only.** No testify/gomock — the project has zero external
  dependencies by design (`projectbrief.md`). Use table-driven tests
  (`tests := []struct{ name string; ... }{...}` + `t.Run`).
- Test files live next to the code: `internal/<pkg>/<file>_test.go`.
- No tests may shell out to real system tools (`systemctl`, `apt`) or read real
  `/etc/shadow` — inject paths/handlers (the structs already take paths, e.g.
  `Verifier.shadowPath`, `files.NewPins(path)`); use `httptest` for handlers.
- Never test the network by binding the real port; use `httptest.NewServer`.

## Required Test Matrix (by package — build these as each area is touched)
| Package / area | Tests required |
|---|---|
| `internal/terminal` | DONE (first real tests): passwd parsing, manager ownership, PTY echo integration test |
| `internal/files` | DONE (copy/move): content+mode, recursive copy, symlinks, move refusals, cross-device move via /dev/shm |
| `internal/config` | Load with missing file → defaults; port/`default_port` as string AND number; invalid JSON → error; Save round-trip |
| `internal/auth` | `Verifier`: valid/invalid credentials, `AccountValid` after user change, username regexp, password length cap; `SessionManager`: create/get/expiry/remove; failed-login rate limiting (`failedLogins`/`blockedUntil`) |
| `internal/server` | `authMiddleware`: protects `/api/*`, exempts `/api/auth/login` + `/api/branding` + `/ws` handling; `allow`/`privileged` 403 vs 200 by group; session cookie name slugging (incl. collision avoidance + legacy fallback); `writeError` JSON shape; SPA fallback serving |
| `internal/files` | `Pins` Load/Save round-trip; helper arg dispatch (`files.HelperArg`) |
| `internal/packages` | Package-manager detection per distro; parsing of apt/dnf/pacman/zypper/apk output (fixture strings, no real binaries); auto-check interval honored / 0 disables |
| `internal/disks` | lsblk/mount output parsing (fixtures); fstab generation/validation |
| `internal/metrics` | /proc parsing with fixture data; collector aggregation |
| `internal/users`, `services`, `docker`, `network` | Output parsing with fixtures; enabled/disabled guards (docker disabled → clean 503-style error) |
| `cmd/homeserver-ui` | `-version` flag; helper-mode dispatch via `os.Args` |

## Frontend Test Matrix (target state, Vitest)
- `store/auth.ts`: login/logout state transitions, 401 handling.
- Axios interceptor in `main.ts`: 401 on non-auth URL → redirect to login with `redirect` query.
- `store/theme.ts` + `store/branding.ts`: persistence from/to localStorage.
- `utils/format.ts`, `utils/color.ts`: pure functions — full unit coverage.
- Router guard: unauthenticated → login, `meta.public` behavior.

## Coverage Targets
- New/changed code: 100% of new branches covered by the accompanying tests.
- Repo-wide (aspiration): keep `go test ./... -cover` rising with every task;
  never let a merge reduce coverage.
