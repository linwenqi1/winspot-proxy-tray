# winspot-proxy-tray

Windows 移动热点透明代理的系统托盘工具，**零侵入复用** [winspot-proxy-cli](https://github.com/linwenqi1/winspot-proxy-cli) 作为内核（Sidecar 模式），上游 CLI 更新后一键同步即可生效。

## 核心特性

- **系统托盘常驻**：关闭窗口自动最小化至托盘；托盘 4 色状态图标（灰/蓝/绿/黄红）+ 悬停实时网速 + 单击显隐面板 + 右键一键启停与彻底退出。
- **聚焦核心开关**：主界面仅保留居中电源开关、2×2 实时监控与单行 SOCKS5 配置；「高级设置」与「日志」收进底栏低存在感入口，以侧滑面板打开。
- **优雅退出、不留孤儿**：停止或退出时向隐藏控制台子进程投递 `CTRL_BREAK_EVENT`，触发 `hotspot-cli.exe` 冲刷 TCP `RST` 并持久化 `fakeip-cache.json`，配合 Windows Job Object 确保异常退出也不残留进程。
- **配置持久化**：自动保存至 `%APPDATA%\winspot-proxy-tray\config.json`（同目录放置空文件 `portable` 可切换绿色便携模式存入 `data/`）。
- **纯 Go 零 CGO、零前端依赖**：基于 Wails v2 + 原生 HTML/CSS/JS + `fyne.io/systray`，无需 MinGW / Node.js 构建链。

## 目录结构

```text
winspot-proxy-tray/
├── main.go / app.go               # Wails 窗口、单实例唤醒、托盘与面板绑定
├── frontend/dist/                 # 原生 HTML/CSS/JS (//go:embed 打包)
├── build/windows/                 # UAC requireAdministrator 清单与程序图标
├── scripts/
│   ├── sync-core.ps1              # 从本地 ../hotspot-proxy 或 GitHub Release 同步内核
│   ├── build.ps1                  # 一键编译 dist/winspot-proxy-tray.exe + dist/core/
│   └── package-release.ps1        # 打包发布 .zip、SHA256SUMS.txt 与 Release Notes
├── .github/workflows/
│   └── release.yml                # 推送 v* tag 自动拉取编译 CLI 并发布 GitHub Release
├── core/                          # 同步后的 hotspot-cli.exe + WinDivert.dll + WinDivert64.sys
└── internal/
    ├── config/                    # 配置持久化、校验与 CLI 参数构建
    ├── parser/                    # slog/统计行解析、实时速率计算、日志环形缓冲
    ├── supervisor/                # Windows 子进程托管、Job Object、CTRL_BREAK 优雅退出
    └── tray/                      # 4 色动态托盘图标与右键菜单
```

## 快速构建与同步上游 CLI

```powershell
# 如访问 proxy.golang.org 超时，可先设置国内 Go 代理
$env:GOPROXY = "https://goproxy.cn,direct"

# 1. 仅同步上游 CLI 内核（默认从同级 ../hotspot-proxy 编译，不修改原目录）
.\scripts\sync-core.ps1

# 或者直接从 GitHub Releases 拉取最新版内核
.\scripts\sync-core.ps1 -FromRelease latest

# 2. 一键编译并打包到 dist/（生成 dist/winspot-proxy-tray.exe 与 dist/core/）
.\scripts\build.ps1

# 3. 运行单元测试与优雅退出集成测试
go test -v ./...
```

构建完成后直接双击 `dist\winspot-proxy-tray.exe`（会自动请求 Windows 管理员 UAC 提权）。首次打开填写 SOCKS5 端口（如 Clash Verge `7897`、Mihomo `7890`），点击主开关即可开启热点透明代理。

## 发布新版本（GitHub Actions）

更新 [CHANGELOG.md](CHANGELOG.md) 后推送 `v*` 标签即可自动测试、跨仓库编译最新 `winspot-proxy-cli` 内核并发布 `.zip` 与 `SHA256SUMS.txt`：

```powershell
git tag -a v0.1.0 -m "Release v0.1.0"
git push origin main --follow-tags
```
