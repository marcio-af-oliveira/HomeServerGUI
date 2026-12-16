# Tech Context — HomeServerUI

## Stack
| Layer | Technology | Notes |
|---|---|---|
| Backend | Go 1.24, **stdlib only** | `net/http`, `embed`, `encoding/json`; go.mod has zero requires |
| Frontend | Vue 3 + TypeScript | `web/src/main.ts` bootstraps app |
| Build | Vite 8 + @vitejs/plugin-vue | outputs to `../internal/server/webdist` (see `web/vite.config.js`) |
| State | Pinia 2 | `web/src/store/*.ts` |
| Routing | Vue Router 4, history mode | `web/src/router/index.ts` |
| HTTP client | Axios | 401 interceptor wired in main.ts |
| Styling | Tailwind CSS 3 + PostCSS + autoprefixer | `web/tailwind.config.js`, `web/postcss.config.js` |
| Node | >= 24 < 25 | build machine only, never on target |

## Build & Install
- `make build` — builds frontend then CGO-free binaries for amd64/arm64/armv7
  into `build/dist/` with a checksums.txt. Per-arch: `make build-amd64`,
  `make build-arm64`, `make build-armv7`. LDFLAGS inject `main.version`
  (`git describe --tags --always`) and strip symbols.
- `make install` — installs amd64 binary to `/usr/local/bin/homeserver-ui`.
- `build/install.sh` — one-line curl installer (also `--uninstall`).
- Runtime config: `/etc/homeserver-ui/config.json` (optional; defaults apply);
  `HOMESERVER_UI_PORT` env overrides the port.
- State file: `/etc/homeserver-ui/pinned.json` (pinned files feature).

## CI
- `.github/workflows/release.yml` — on tags `v*`: setup Go (from go.mod) +
  Node 24, `make build`, `make test`, smoke-tests each binary architecture,
  publishes GitHub release.

## Constraints & Gotchas
- **Never add Go dependencies.** The whole point is a dependency-free binary.
- **Never commit `internal/server/webdist/` changes by hand** — it is Vite
  output; run the frontend build instead.
- Frontend changes require rebuilding the SPA before they appear in the binary.
- The binary must keep working when re-invoked as the files helper
  (`os.Args[1] == files.HelperArg` path in `main.go`) — don't break arg parsing.
- Target users may run Debian/Ubuntu (sudo), Fedora (wheel), Arch (wheel), so
  group checks always consider both `sudo` and `wheel`.
- Config values that look numeric (port, default_port) may be JSON strings or
  numbers — `decodeStringOrNumber` handles both; preserve that.

## External Systems Touched at Runtime
- `/etc/shadow`, `/etc/group`, `/etc/passwd` (auth, users)
- `unix_chkpwd` helper (paths listed in `internal/auth/pam.go`)
- systemd (`systemctl`) for services and power actions
- Docker daemon via `unix:///var/run/docker.sock`
- System package manager: apt / dnf / yum / pacman / zypper / apk
- /proc and block devices for metrics and disks
