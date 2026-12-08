# winspot-proxy-tray

[English](README.md) | 简体中文

基于 [winspot-proxy-cli](https://github.com/linwenqi1/winspot-proxy-cli) 的 Windows 移动热点透明代理**系统托盘工具**。

让连接到 Windows 移动热点的手机、平板、游戏机等设备**无需配置任何手动代理或客户端**，且**无需开启代理软件的 TUN 模式**，即可将流量透明转发至 SOCKS5 代理。

## 核心特性

- **系统托盘常驻**：关闭窗口自动最小化至托盘；4 色状态图标（已停止 / 启停中 / 运行中 / 告警或异常）、悬停查看实时网速、左键单击显隐面板、右键快捷启停与彻底退出。
- **聚焦核心操作**：主界面仅保留居中电源主开关、固定占位 2×2 实时监控（下行/上行速率与累计、TCP 连接数、DNS 劫持与 Fake-IP 池）以及单行 SOCKS5 地址栏与连通性测试。
- **低存在感高级设置**：DNS 策略（`fakeip` / `upstream` / `off`）、UDP 策略（`drop-quic` / `socks5`）、热点网段与实时日志均收进底栏侧滑面板，日常使用清爽不打扰。
- **优雅退出、立刻恢复直连**：停止代理或从托盘退出时自动通知内核冲刷活跃 TCP 连接（`RST`）并保存 Fake-IP 缓存，热点设备瞬间恢复默认直连。
- **同步复用上游内核**：以 Sidecar 模式零侵入托管 `core/hotspot-cli.exe` 与官方签名 `WinDivert` 驱动，无缝跟进 [winspot-proxy-cli](https://github.com/linwenqi1/winspot-proxy-cli) 更新。

## 运行前提

- **Windows 10 / 11（64 位）**，已开启系统自带**移动热点**
- **管理员权限**（双击启动时自动弹出 UAC 提权，加载 WinDivert 驱动必需）
- **已启动可用的 SOCKS5 代理**（如 Clash Verge 默认 `127.0.0.1:7897`、Mihomo `127.0.0.1:7890`、v2rayN、sing-box 等；**建议关闭 TUN 模式**避免路由冲突）
- 连接热点的手机/设备请将对应 Wi-Fi 的**手动代理设为「关闭 / 无」**

## 快速开始

1. 前往 [Releases](https://github.com/linwenqi1/winspot-proxy-tray/releases) 下载最新的 `winspot-proxy-tray-*-windows-amd64.zip`。
2. 解压至任意目录（保持 `winspot-proxy-tray.exe` 与 `core/` 目录处于同一层级）。
3. 双击 `winspot-proxy-tray.exe` 并允许管理员 UAC 提权。
4. 填入 SOCKS5 地址与端口（可点「测试」确认连通），点击上方电源按钮即可开启代理。

## 托盘行为与数据保存

- **点击窗口右上角 `×`**：隐藏窗口到系统托盘，代理继续后台运行；彻底退出请**右键托盘图标 → 退出**。
- **配置与缓存路径**：修改配置后自动保存，默认位于：
  - `%APPDATA%\winspot-proxy-tray\config.json`
  - `%APPDATA%\winspot-proxy-tray\fakeip-cache.json`
- **绿色便携模式**：在 `winspot-proxy-tray.exe` 同目录新建一个名为 `portable` 的空文件（无后缀），配置与缓存将自动改存到同级 `data/` 目录中。

## 常见问题

- **提示端口无法连接**：确认本地代理软件已启动，且 SOCKS5 端口填写无误。
- **提示已有实例运行**：先关闭命令行窗口中手动运行的 `hotspot-cli.exe`。
- **宿主机多网卡导致自动探测 IP 偏差**：点击底栏「高级设置」，手动填写物理出网网卡的 IPv4 地址。
- **异常强杀后出现网络残留**：在管理员 PowerShell 中执行 `sc stop WinDivert` 即可恢复。

## 源码构建与参与贡献

源码编译、目录结构、内核同步脚本与发版流程请查阅 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 开源许可

本项目基于 [MIT License](LICENSE) 开源；代理内核来自 [winspot-proxy-cli](https://github.com/linwenqi1/winspot-proxy-cli)，随发行包附带 `THIRD_PARTY.md` 第三方组件许可说明。
