# Contributing to winspot-proxy-tray

Thank you for your interest in contributing! This guide covers project architecture, local development, syncing the upstream CLI core, and the automated release workflow.

## Architecture Overview

`winspot-proxy-tray` is a pure-Go (zero CGO) Windows tray shell built with **Wails v2** (WebView2), vanilla embedded HTML/CSS/JS, and **`fyne.io/systray`**.

It deliberately keeps the core proxy engine completely decoupled by running `core/hotspot-cli.exe` from [winspot-proxy-cli](https://github.com/linwenqi1/winspot-proxy-cli) as a managed **sidecar process**:

- **Zero edits to `winspot-proxy-cli`**: Upstream bug fixes and protocol improvements flow directly into new tray releases without duplicating engine code.
- **Process supervision (`internal/supervisor`)**: Launches `hotspot-cli.exe` with a hidden console (`CREATE_NEW_PROCESS_GROUP | CREATE_NEW_CONSOLE` + `HideWindow` when detached), binds a Windows Job Object (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`) to prevent orphan processes, detects conflicts against `Global\winspot-proxy-cli-singleton`, and delivers `CTRL_BREAK_EVENT` on shutdown so the engine flushes TCP `RST` packets and saves `fakeip-cache.json`.
- **Real-time metrics (`internal/parser`)**: Parses `hotspot-cli.exe`'s unbuffered `stdout`/`stderr` (`slog` logfmt events + 1s periodic stats lines) into live state snapshots, instantaneous throughput rates, and a bounded 1000-line ring buffer.

## Directory Structure

```text
winspot-proxy-tray/
├── main.go / app.go               # Wails v2 entry point, single-instance lock, frontend bindings
├── frontend/dist/                 # Vanilla HTML/CSS/JS UI embedded via //go:embed (no Node.js build)
├── build/windows/
│   └── app.manifest               # UAC requireAdministrator + PerMonitorV2 DPI manifest
├── cmd/genicon/                   # Generates multi-resolution build/windows/icon.ico
├── core/                          # Runtime core binaries (gitignored; populated via sync-core.ps1)
├── internal/
│   ├── config/                    # Atomic JSON persistence, validation, CLI argument builder
│   ├── parser/                    # Stream logfmt & stats parser, throughput calculator, ring buffer
│   ├── supervisor/                # Windows process manager, Job Object, CTRL_BREAK graceful stop
│   └── tray/                      # Dynamic 4-color .ico renderer & Windows system tray controller
├── scripts/
│   ├── sync-core.ps1              # Sync core/ from ../hotspot-proxy or GitHub Releases
│   ├── build.ps1                  # Zero-CGO build of dist/winspot-proxy-tray.exe + dist/core/
│   └── package-release.ps1        # Creates release .zip, SHA256SUMS.txt, and release-notes.md
└── .github/workflows/
    └── release.yml                # Automated test, cross-repo CLI build, and GitHub Release
```

## Prerequisites for Development

- **Windows 10 / 11 (64-bit)** with Microsoft Edge WebView2 Runtime (preinstalled on modern Windows)
- **Go 1.27.3+** (`CGO_ENABLED=0` — no MinGW/GCC or Node.js required)
- Optional local checkout of [winspot-proxy-cli](https://github.com/linwenqi1/winspot-proxy-cli) placed alongside this repo as `../hotspot-proxy`

> If direct access to `proxy.golang.org` is slow in your region, set `$env:GOPROXY = "https://goproxy.cn,direct"` before running Go commands.

## Local Development, Sync & Build

```powershell
# 1. Sync upstream CLI binaries into core/
#    Default: builds from sibling ../hotspot-proxy (read-only, never modifies upstream repo)
.\scripts\sync-core.ps1

#    Or download prebuilt assets from a GitHub Release of winspot-proxy-cli:
.\scripts\sync-core.ps1 -FromRelease latest

# 2. Run static checks and all unit/integration tests (no admin rights required)
go vet ./...
go test -count=1 -v ./...

# 3. Build dist/winspot-proxy-tray.exe + dist/core/
.\scripts\build.ps1

#    Pass -SkipSyncCore when core/ is already up to date:
.\scripts\build.ps1 -SkipSyncCore

# 4. (Optional) Test release packaging locally
.\scripts\package-release.ps1 -Version v0.1.0
```

## Release Workflow

Releases are automated via [.github/workflows/release.yml](.github/workflows/release.yml):

1. Update `CHANGELOG.md` (in English, Keep a Changelog format) with a new `## [vX.Y.Z] - YYYY-MM-DD` section and bottom comparison link.
2. Commit the changes on `main`, then create and push an annotated `v*` tag:

   ```powershell
   git tag -a v0.2.0 -m "Release v0.2.0"
   git push origin main --follow-tags
   ```

3. GitHub Actions automatically:
   - Checks out this repo and `linwenqi1/winspot-proxy-cli` (`main` by default, or any ref via manual `workflow_dispatch`)
   - Runs `go vet ./...` and `go test -count=1 -v ./...`
   - Builds `winspot-proxy-tray.exe` and `hotspot-cli.exe` with `CGO_ENABLED=0`
   - Packages `winspot-proxy-tray-<tag>-windows-amd64.zip` + `SHA256SUMS.txt`
   - Extracts matching notes from `CHANGELOG.md`, appends the bundled `winspot-proxy-cli` commit link and SHA256 hash, and publishes the GitHub Release

You can also run a dry-run build from the **Actions → Release → Run workflow** button without creating a GitHub Release.

## Pull Request Guidelines

- Keep `winspot-proxy-tray` decoupled from `winspot-proxy-cli` (do not fork or copy core networking packages into this repository).
- Ensure `go vet ./...` and `go test -count=1 ./...` pass before opening a PR.
- Keep user-facing docs concise in `README.md` / `README.zh-CN.md`, and place developer or build details in `CONTRIBUTING.md`.
- Prefer Conventional Commits (`feat:`, `fix:`, `refactor:`, `docs:`, `ci:`, `chore:`).
