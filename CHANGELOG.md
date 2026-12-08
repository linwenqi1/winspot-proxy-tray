# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
GitHub Actions extracts release notes automatically by matching `## [vX.Y.Z]` headings.

## [Unreleased]

## [v0.1.0] - 2026-12-08

### Added
- **Windows system tray app**: Dynamic 4-color status icon (idle / transitioning / running / warning or error), live throughput hover tooltip, single-click window toggle, right-click start/stop/quit menu, minimize-to-tray on window close, and single-instance window focus.
- **Decoupled sidecar core management**: Runs `core/hotspot-cli.exe` alongside `WinDivert.dll` and `WinDivert64.sys` from [winspot-proxy-cli](https://github.com/linwenqi1/winspot-proxy-cli) without modifying the upstream CLI repository; includes `scripts/sync-core.ps1` for local or GitHub Release synchronization.
- **Graceful shutdown & process safety**: Launches the core engine with a hidden console, attaches a Windows Job Object (`KILL_ON_JOB_CLOSE`) to prevent orphan processes, detects `Global\winspot-proxy-cli-singleton` conflicts before launch, and sends `CTRL_BREAK_EVENT` on stop/exit/system shutdown so active TCP flows receive `RST` and the Fake-IP cache is persisted cleanly.
- **Minimalist control panel & slide-over sheets**: Centered circular power button, fixed 2×2 live metrics (download/upload throughput & totals, active/total TCP connections, DNS hijacks & Fake-IP pool), single-line SOCKS5 address bar with 1-second connectivity probe, and low-profile footer links opening slide-over sheets for Advanced Settings and real-time Logs (with level filtering, copy, and clear).
- **Persistent configuration & portable mode**: Debounced atomic persistence to `%APPDATA%\winspot-proxy-tray\config.json` and `%APPDATA%\winspot-proxy-tray\fakeip-cache.json`, with optional portable mode when a sibling `portable` file is present.
- **Zero-CGO build & automated GitHub Releases**: Added `scripts/build.ps1` (embeds multi-resolution `.ico` + UAC `requireAdministrator` and PerMonitorV2 DPI manifest), `scripts/package-release.ps1`, and `.github/workflows/release.yml` to run tests, build the latest upstream CLI core, and publish `.zip` + `SHA256SUMS.txt` on `v*` tags.

[Unreleased]: https://github.com/linwenqi1/winspot-proxy-tray/compare/v0.1.0...HEAD
[v0.1.0]: https://github.com/linwenqi1/winspot-proxy-tray/releases/tag/v0.1.0
