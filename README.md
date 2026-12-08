# winspot-proxy-tray

English | [简体中文](README.zh-CN.md)

A lightweight Windows system tray app for transparently routing **Windows Mobile Hotspot** traffic through a SOCKS5 proxy — powered by [winspot-proxy-cli](https://github.com/linwenqi1/winspot-proxy-cli).

Connect your phone, tablet, or game console to your PC's Windows Mobile Hotspot with **zero client-side proxy setup** and **no TUN mode** required on your proxy client.

## Features

- **System tray first**: Minimizes to the notification area when closed; live 4-color status icon (idle / transitioning / running / warning or error), hover speed tooltip, single-click window toggle, and right-click start/stop/quit menu.
- **Clean, focused interface**: Centered power toggle, 2×2 live metrics (download/upload speed & totals, active TCP connections, DNS hijacks & Fake-IP pool), and a single-line SOCKS5 address bar with one-click connectivity test.
- **Out-of-the-way advanced controls**: DNS mode (`fakeip` / `upstream` / `off`), UDP policy (`drop-quic` / `socks5`), hotspot subnet settings, and real-time logs live in quiet footer slide-over panels.
- **Graceful shutdown & instant recovery**: Stopping the proxy or exiting the tray cleanly signals the underlying engine to flush active TCP connections (`RST`) and persist the Fake-IP cache, immediately restoring direct internet access for hotspot devices.
- **Zero-modification upstream core**: Bundles `hotspot-cli.exe` alongside `WinDivert.dll` and `WinDivert64.sys` as a managed sidecar process so core improvements from [winspot-proxy-cli](https://github.com/linwenqi1/winspot-proxy-cli) stay in sync.

## Requirements

- **Windows 10 / 11 (64-bit)** with **Mobile Hotspot** enabled
- **Administrator privileges** (requested automatically via UAC on launch, required by WinDivert)
- **A running SOCKS5 proxy** (e.g., Clash Verge on `127.0.0.1:7897`, Mihomo on `127.0.0.1:7890`, v2rayN, sing-box — turning **off** TUN mode is recommended to avoid route conflicts)
- Connected mobile devices should have Wi-Fi manual proxy set to **Off / None**

## Quick Start

1. Download the latest `winspot-proxy-tray-*-windows-amd64.zip` from [Releases](https://github.com/linwenqi1/winspot-proxy-tray/releases).
2. Extract the archive to any folder (keep `winspot-proxy-tray.exe` and the `core/` folder together).
3. Double-click `winspot-proxy-tray.exe` and approve the Administrator UAC prompt.
4. Enter your SOCKS5 IP and port (click **测试 / Test** to verify connectivity), then click the power button to start.

## Tray Behavior & Data Storage

- **Closing the window (`×`)** hides it to the system tray while keeping the proxy active. To stop the proxy and exit completely, right-click the tray icon and choose **退出 (Quit)**.
- **Settings & Fake-IP cache** are automatically saved in:
  - `%APPDATA%\winspot-proxy-tray\config.json`
  - `%APPDATA%\winspot-proxy-tray\fakeip-cache.json`
- **Portable mode**: Place an empty file named `portable` (no extension) next to `winspot-proxy-tray.exe` to store configuration and cache in a local `data/` directory instead.

## Troubleshooting

- **Port unreachable / connection refused**: Verify your proxy client is running and listening on the exact SOCKS5 port configured.
- **Already running conflict**: Close any standalone `hotspot-cli.exe` terminal before starting from the tray.
- **Host IP auto-detection picks the wrong adapter**: Open **Advanced Settings** from the bottom bar and explicitly set your physical outbound IPv4 address (`Host IP`).
- **Residual network issue after an abnormal kill**: Run `sc stop WinDivert` in an elevated PowerShell window.

## Contributing & Building from Source

Interested in building from source, syncing a custom `winspot-proxy-cli` version, or opening a pull request? See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

Released under the [MIT License](LICENSE). Powered by [winspot-proxy-cli](https://github.com/linwenqi1/winspot-proxy-cli) and official signed WinDivert binaries (see `THIRD_PARTY.md` in release packages for third-party license notices).
