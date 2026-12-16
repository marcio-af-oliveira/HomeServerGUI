# Conventions — HomeServerGUI

## Commands (Node / frontend — run inside `web/`)
- Install: `cd web && npm ci` (fallback `npm install`; Node >= 24 < 25)
- Dev server: `cd web && npm run dev` (Vite)
- Build frontend: `cd web && npm run build`
- No JS test runner configured yet — target is Vitest; when adding it, use `npm run test` and cover the matrix in `memory-bank/testing.md`.

## Commands (Go — repo root)
- Build all (frontend + all arches): `make build`
- Build single arch: `make build-amd64` / `make build-arm64` / `make build-armv7`
- Vet: `make vet` (runs `go vet ./...`)
- Test: `make test` (runs `go test ./...`) — **MANDATORY after every code change**; see `memory-bank/testing.md`
- Coverage: `go test ./... -cover`
- Tidy: `make mod-tidy` — Install to /usr/local/bin: `make install`

## Go Patterns
- Stdlib only: `net/http` + `http.ServeMux` (no frameworks). Zero external deps in `go.mod` — keep it that way.
- Handlers live in `internal/server/*.go`; register with `mux.HandleFunc("/api/...", s.handleX)`.
- Wrap privileged mutations: `s.privileged(handler)`; group-restricted: `s.allow(handler, groups...)`.
- One package per domain under `internal/<domain>/` (disks, files, docker, packages, services, users, metrics, network, auth, config).
- Errors: return `error` up the stack; in handlers respond with JSON error / proper HTTP status; `log.Fatalf` only in `main.go` at startup.
- Version/buildDate injected via `-ldflags -X main.version=...`; keep CGO_ENABLED=0.

## Vue/TS Patterns
- One component per page in `web/src/components/` (Dashboard, Disks, Docker, Files, Packages, Services, Settings, Users, Login).
- State in Pinia stores, one per concern (`web/src/store/*.ts`: auth, branding, main, packages, system, theme, ui).
- Routes in `web/src/router/index.ts`; API calls with Axios; types in TypeScript (`.ts`), strict, no `any` unless needed.

## Naming
- Go: standard Go style — exported `HandleX`/`RunX` style methods on server structs, `camelCase` locals.
- HTTP: kebab-case path segments under `/api/<domain>/<action>`.
- Vue components: PascalCase files; Pinia stores: lowercase domain names.

## Notes
- Frontend is embedded into the Go binary at `internal/server/webdist` during `make build` — always rebuild frontend before testing UI changes via the binary.
