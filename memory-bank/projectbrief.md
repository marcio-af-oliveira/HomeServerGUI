# Project Brief — HomeServerGUI (HomeServerUI)

**The single source of truth for project scope. All other memory-bank files derive from this.**

## What This Is
A lightweight, fast, responsive **Linux home server management web UI** — a modern
replacement for heavy tools like Webmin. Single Go binary, zero external
runtime dependencies, embedded web frontend.

- Repo: https://github.com/marcio-af-oliveira/HomeServerGUI
- Module: `github.com/marcio-af-oliveira/HomeServerGUI` (Go 1.24)
- License: MIT

## Core Requirements
1. Manage a Linux home server from a browser: metrics, files, disks, packages,
   systemd services, users/groups, Docker containers, network, power (reboot/shutdown).
2. Authenticate against **host Linux credentials** (/etc/shadow / unix_chkpwd) —
   no separate user database, no separate admin password.
3. Ship as a **single static binary** (amd64, arm64, armv7) installable via a
   one-line curl installer. Node.js is needed only on the build machine.
4. Zero external Go dependencies — stdlib only. Keep it that way.
5. Real-time feedback via SSE (metrics, package operations, container logs) and WebSocket.
6. Configurable via one JSON file (`/etc/homeserver-ui/config.json`), with
   per-feature toggles and group-based authorization.

## Success Criteria
- Runs on low-power devices (Raspberry Pi class, ARMv7+).
- No database to install, no agent to deploy — talks directly to the host OS.
- Every mutating endpoint is protected by session auth + group membership.
