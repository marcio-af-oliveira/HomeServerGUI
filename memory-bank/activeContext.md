# Active Context — HomeServerGUI

## Current State
Terminal UX fixes done: "New session" now clears the terminal buffer and the
old PTY session is killed on client disconnect (was leaking idle shells);
terminal panel now fills the viewport height instead of a fixed 32rem.
install.sh log-to-stdout bug fixed (corrupted release URL) + regression test.
`make test` + `make vet` pass (incl. new regression test), frontend builds,
`bash build/install_test.sh` passes.

## Recently Modified Files (most recent first)
1. `build/install.sh` — BUGFIX: `log_info`/`log_ok`/`log_warn` printed to
   stdout, so `version=$(get_latest_version)` captured the fallback WARN text
   and corrupted the release download URL ("bad range in URL"). All log
   helpers now write to stderr; functions return values on stdout only.
2. `build/install_test.sh` (NEW) — regression test: sources install.sh with
   `main "$@"` stripped, forces the GitHub API to fail (GITHUB_API=127.0.0.1:9)
   so the fallback path runs deterministically, and asserts the captured
   version is exactly `v1.0.0` and URL-safe. Verified: fails on old code,
   passes on new. Run: `bash build/install_test.sh`.
3. `web/src/components/Terminal.vue` — `term.clear()` on new session; root is
   now `flex h-[calc(100vh-7.25rem)]` column with the terminal card `flex-1`
   (header h-16 + 1px border + main py-6 ≈ 7.06rem; 7.25rem leaves slack so
   no page scrollbar), termEl `h-full p-2` — the 8px inset keeps text off the
   card's rounded-xl corners and FitAddon accounts for it (verified against
   installed addon-fit source: parent computed content-box size is used).
4. `internal/server/terminal.go` — `handleTerminalStream`: watchdog goroutine
   closes the session when `r.Context()` is canceled (client disconnect) so
   the blocking `Read` unblocks and `Remove` runs promptly.
5. `internal/server/terminal_test.go` — NEW `TestTerminalStreamCleanupOnClientDisconnect`
   (regression: handler must return and session must be removed after the
   request context is canceled; skips without /dev/ptmx).

## Bug / Feature In Progress
- **Task**: Terminal "New session" clear + height; install.sh URL corruption.
- **Status**: done (tests + build pass). Browser re-check pending: new session
  starts blank, terminal fills the page, no dead space at bottom.
- install.sh fix must be pushed to GitHub `main` for the curl one-liner to
  pick it up; locally the user can run `sudo bash build/install.sh`.
- Note: frontend has no test runner; UI changes verified via `npm run build`
  only (vue-tsc not installed in the project).

## Immediate Next Steps
- Manual browser check: click "New session" mid-session — screen must clear;
  old shell gone (`ps`), terminal height fills viewport.
- Consider code-splitting the ~600 kB xterm chunk (Vite warns).
- Next candidate work: pick items from `progress.md` roadmap.

<!-- Update this file before finishing ANY code-modifying task: what changed + current state. -->
