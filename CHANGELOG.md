# Changelog

本项目的所有重要变更都会记录在此文件中。

格式基于 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本号遵循 [语义化版本 (SemVer)](https://semver.org/lang/zh-CN/)；GitHub Actions / Release 脚本可按 `## [vX.Y.Z]` 标题自动提取对应版本的发布说明。

## [Unreleased]

## [v0.1.0] - 2026-12-08

### Added
- **Windows 系统托盘常驻**：支持 4 色状态图标（已停止 / 启动与停止中 / 正常运行 / 告警或异常）、悬停实时速率提示、左键单击显隐主面板、右键快捷启停与彻底退出；关闭窗口自动最小化至托盘，支持单实例双击唤醒。
- **零侵入 Sidecar 托管内核**：直接复用 [winspot-proxy-cli](https://github.com/linwenqi1/winspot-proxy-cli)（`core/hotspot-cli.exe` + `WinDivert.dll` + `WinDivert64.sys`），附带 `scripts/sync-core.ps1` 支持从本地目录或 GitHub Releases 一键同步上游内核。
- **优雅启停与进程守护**：以隐藏控制台方式拉起内核，绑定 Windows Job Object 防止异常残留孤儿进程；停止、退出托盘或系统关机时投递 `CTRL_BREAK_EVENT`，完整触发内核冲刷 TCP `RST` 与持久化 Fake-IP 缓存；启动前自动检测管理员权限与命令行单实例锁冲突。
- **极简控制面板与侧滑抽屉**：居中圆形电源主开关、固定占位 2×2 实时监控（下行/上行速率与累计、TCP 活跃/累计、DNS 劫持与 Fake-IP 池）、单行 SOCKS5 地址栏与 1 秒连通性探测；「高级设置」与「运行日志」收进底栏入口，以侧滑面板展示并支持按级别筛选、复制与清空。
- **配置持久化与便携模式**：配置自动防抖原子保存至 `%APPDATA%\winspot-proxy-tray\config.json`，Fake-IP 缓存保存在同目录 `fakeip-cache.json`；在程序同目录放置 `portable` 空文件可切换绿色便携模式。
- **纯 Go 零 CGO 一键打包与自动发版**：提供 `scripts/build.ps1` 与 `scripts/package-release.ps1`，自动生成多分辨率图标并嵌入 `requireAdministrator` UAC 与 PerMonitorV2 清单；新增 GitHub Actions 自动构建与 Release 工作流（推送 `v*` tag 自动跨仓库拉取编译 `winspot-proxy-cli`、运行测试门禁并发布 `.zip` 绿包与 `SHA256SUMS.txt`）。

[Unreleased]: https://github.com/linwenqi1/winspot-proxy-tray/compare/v0.1.0...HEAD
[v0.1.0]: https://github.com/linwenqi1/winspot-proxy-tray/releases/tag/v0.1.0
