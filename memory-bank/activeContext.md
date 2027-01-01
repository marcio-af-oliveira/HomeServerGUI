# Active Context — HomeServerGUI

## Current State
File Manager Copy/Move just shipped: recursive Copy, cross-filesystem Move,
`/api/files/move` endpoint, and a Copy/Move dialog in Files.vue with a
destination-folder select (current folder, Home, Root, pinned, custom path).
All Go tests pass (incl. new `internal/files` tests and a real cross-device
move test); frontend builds. `.clinerules` rewritten to prioritize saving
context tokens.

## Recently Modified Files (most recent first)
1. `internal/files/files.go` — Copy is now recursive (symlinks preserved,
   modes kept); new `Move` (rename + copy/delete fallback for EXDEV).
2. `internal/files/helper.go` — new `move` helper op; `internal/server/server.go` — `handleFilesMove` + `/api/files/move` route.
3. `internal/files/files_test.go` (NEW) — first files-package tests (copy mode/content, recursive dir copy, move refusals, cross-device move via /dev/shm).
4. `web/src/components/Files.vue` — Copy/Move row buttons + transfer dialog with destination `<select>`; `web/src/assets/icons/{copy,move}.svg` (NEW).
5. `.clinerules` — rewritten: context-token-saving priority.

## Bug / Feature In Progress
- **Task**: File Manager Copy/Move with destination select + context-saving .clinerules.
- **Status**: done (tests + build passed). Manual browser check still pending.
- **Files touched**: see list above.

## Immediate Next Steps
- Manual browser check: copy/move a file and a folder between pinned folders.
- Earlier open item: code-split Terminal.vue (main JS chunk ~600 kB).
- Next candidate work: items in `progress.md` roadmap / `testing.md` matrix.

<!-- Update this file before finishing ANY code-modifying task: what changed + current state. -->
