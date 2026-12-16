# Memory Bank — HomeServerUI

Persistent context system for any AI model (Cline, Vibe, or other) working in
this repository. Read files in this order; stop when you have what you need.

## File Hierarchy (read top-down)
1. **projectbrief.md** — what the project is, core requirements, success criteria. Read first, always.
2. **productContext.md** — why it exists, target users, feature → code map.
3. **architecture.md** — tech stack, directory map, API surface, data flow.
4. **systemPatterns.md** — architectural decisions, auth model, error handling, frontend patterns.
5. **techContext.md** — stack versions, build/install, CI, constraints and gotchas.
6. **conventions.md** — exact build/test commands, code style rules.
7. **testing.md** — test inventory (currently zero), the mandatory
   test-every-change policy, and the required test matrix per package.
8. **activeContext.md** — the current task, files being touched, next steps. Read every session.
9. **progress.md** — what works, recent history, known issues, roadmap.

## Usage Rules
- **Session start:** read `projectbrief.md` + `activeContext.md` (minimum), then
  only the files needed for the task.
- **Never explore the whole repo.** Open only the 2–3 files directly related to
  the request. Never read `node_modules/`, `vendor/`, `dist/`, `build/`,
  `package-lock.json`, `go.sum`, or `internal/server/webdist/`.
- **Before running build/test commands:** check `conventions.md` / `techContext.md`.
- **Every code change ships with tests.** New features and fixes require tests
  for the changed behavior (fixes: a failing regression test first). Run
  `make test` before claiming done — see `testing.md`.
- **After any code change:** update `activeContext.md` (what changed, files,
  state). When a task completes a milestone, also update `progress.md`.
- **Keep this bank accurate:** if you discover a fact that contradicts these
  files, correct the memory bank file — it is the shared source of truth.
