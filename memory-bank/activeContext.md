# Active Context — HomeServerGUI

## Current State
Stable management UI, actively iterated. Recent work focused on the system
power/reboot flow and package operations, plus security hardening.

## Recently Modified Files (most recent first)
1. `web/package.json`, `web/package-lock.json` — dependency vulnerability fixes (HEAD, eb38c6e).
2. `internal/config/config.go`, `internal/server/server.go` — cookie collision fix (cdb6476).
3. `internal/server/packages_stream.go`, `web/index.html`, `web/src/App.vue`, `web/public/logo.svg` — logo + proxy request hardening (022a462).
4. `web/src/App.vue` — reboot popup fix / restart button changes (70eeada, ccdea90).
5. `internal/server/reboot.go`, `internal/packages/*`, `web/src/store/{packages,system}.ts` — shutdown button + progress visual (4ba73e9).

## Bug / Feature In Progress
- (empty) No task in progress. Record the current task here when starting work:
  - **Task**: <description>
  - **Status**: <started | debugging | testing | done>
  - **Files touched**: <list>

## Immediate Next Steps
- Run `make vet` and `make test` after the latest dependency bumps to confirm no regressions.
- Rebuild frontend (`cd web && npm ci && npm run build`) since package.json changed at HEAD.
- Verify cookie/session behavior after the cookie collision fix (multiple sessions / renamed cookie).

<!-- Update this file before finishing ANY code-modifying task: what changed + current state. -->
