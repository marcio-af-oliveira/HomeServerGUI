# Active Context — HomeServerGUI

## Current State
Terminal UX fixes done: "New session" now clears the terminal buffer and the
old PTY session is killed on client disconnect (was leaking idle shells);
terminal panel now fills the viewport height instead of a fixed 32rem.
`make test` + `make vet` pass (incl. new regression test), frontend builds.

## Recently Modified Files (most recent first)
1. `web/src/components/Terminal.vue` — `term.clear()` on new session; root is
   now `flex h-[calc(100vh-7rem)]` column with the terminal card `flex-1`
   (header h-16 + main py-6 = 7rem budget), termEl `h-full`.
2. `internal/server/terminal.go` — `handleTerminalStream`: watchdog goroutine
   closes the session when `r.Context()` is canceled (client disconnect) so
   the blocking `Read` unblocks and `Remove` runs promptly.
3. `internal/server/terminal_test.go` — NEW `TestTerminalStreamCleanupOnClientDisconnect`
   (regression: handler must return and session must be removed after the
   request context is canceled; skips without /dev/ptmx).

## Bug / Feature In Progress
- **Task**: Terminal "New session" clear + height.
- **Status**: done (tests + build pass). Browser re-check pending: new session
  starts blank, terminal fills the page, no dead space at bottom.
- Note: frontend has no test runner; UI changes verified via `npm run build`
  only (vue-tsc not installed in the project).

## Immediate Next Steps
- Manual browser check: click "New session" mid-session — screen must clear;
  old shell gone (`ps`), terminal height fills viewport.
- Consider code-splitting the ~600 kB xterm chunk (Vite warns).
- Next candidate work: pick items from `progress.md` roadmap.

<!-- Update this file before finishing ANY code-modifying task: what changed + current state. -->
