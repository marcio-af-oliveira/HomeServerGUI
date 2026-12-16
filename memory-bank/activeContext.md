# Active Context — HomeServerGUI

## Current State
Terminal feature just implemented end to end (backend PTY sessions + SSE
transport + xterm.js UI + nav/router entries + tests). All Go tests pass,
frontend builds, live binary smoke-tested.

## Recently Modified Files (most recent first)
1. `internal/terminal/terminal.go`, `pty_linux.go`, `pty_other.go` (NEW) — PTY shell sessions as the signed-in user; stdlib-only (unsafe/syscall ioctls).
2. `internal/server/terminal.go` (NEW) — handlers: POST /api/terminal, GET /api/terminal/stream (SSE), POST /api/terminal/input, POST /api/terminal/resize.
3. `internal/server/server.go` — terminal routes registered, `terminals` manager on Server, CloseAll on Shutdown.
4. `internal/config/config.go` — `features.terminal` toggle (default true).
5. `internal/terminal/terminal_test.go`, `internal/server/terminal_test.go` (NEW) — the first real tests in the repo.
6. `web/src/components/Terminal.vue` (NEW), `web/src/nav.ts`, `web/src/router/index.ts` — xterm.js UI, "Terminal" nav entry, /terminal route.
7. `web/package.json` — added @xterm/xterm and @xterm/addon-fit.

## Bug / Feature In Progress
- **Task**: In-app terminal (shell as session user) with left-menu entry.
- **Status**: done (tests + build + smoke test passed). Not yet exercised
  end-to-end by a human in a browser with a real login.
- **Files touched**: see list above.

## Immediate Next Steps
- Manual browser check: log in, open Terminal, run commands, resize, close tab.
- Note: main JS chunk is now ~600 kB (xterm) — Vite suggests code-splitting;
  consider dynamic-importing Terminal.vue or manualChunks.
- Next candidate work: pick items from `progress.md` roadmap.

<!-- Update this file before finishing ANY code-modifying task: what changed + current state. -->
