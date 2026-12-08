//go:build windows

package tray

import (
	"fmt"
	"runtime"
	"sync"

	"fyne.io/systray"

	"winspot-proxy-tray/internal/supervisor"
)

// Callbacks bridges user interactions from the Windows system tray to App.
type Callbacks struct {
	OnToggleWindow func()
	OnShowWindow   func()
	OnToggleProxy  func()
	OnQuit         func()
	OnSystemExit   func()
}

// Controller manages the Windows notification area icon and minimalist context menu.
type Controller struct {
	cb Callbacks

	mu          sync.Mutex
	ready       bool
	started     bool
	quitOnce    sync.Once
	lastIcon    IconKind
	lastTooltip string
	pending     *supervisor.Status

	statusItem *systray.MenuItem
	toggleItem *systray.MenuItem
	openItem   *systray.MenuItem
	quitItem   *systray.MenuItem
}

// New creates a new tray Controller.
func New(cb Callbacks) *Controller {
	return &Controller{cb: cb}
}

// Start launches fyne.io/systray on a dedicated OS-locked thread so CreateWindowExW
// and GetMessageW execute on the exact same Win32 thread alongside Wails.
func (c *Controller) Start() {
	c.mu.Lock()
	if c.started {
		c.mu.Unlock()
		return
	}
	c.started = true
	c.mu.Unlock()

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		systray.Run(c.onReady, c.onExit)
	}()
}

// Quit removes the tray icon and terminates the systray message loop.
func (c *Controller) Quit() {
	c.quitOnce.Do(func() {
		systray.Quit()
	})
}

// Update refreshes the tray icon color, hover tooltip, and menu labels from st.
func (c *Controller) Update(st supervisor.Status) {
	c.mu.Lock()
	if !c.ready {
		stCopy := st
		c.pending = &stCopy
		c.mu.Unlock()
		return
	}
	statusItem := c.statusItem
	toggleItem := c.toggleItem
	lastIcon := c.lastIcon
	lastTooltip := c.lastTooltip

	iconKind := pickIconKind(st)
	tooltip := formatTooltip(st)
	statusLabel := formatStatusMenuLabel(st)

	c.lastIcon = iconKind
	c.lastTooltip = tooltip
	c.mu.Unlock()

	if iconKind != lastIcon {
		systray.SetIcon(IconBytes(iconKind))
	}
	if tooltip != lastTooltip {
		systray.SetTooltip(tooltip)
	}
	if statusItem != nil {
		statusItem.SetTitle(statusLabel)
	}
	if toggleItem != nil {
		switch st.State {
		case supervisor.StateRunning:
			toggleItem.SetTitle("停止代理")
			toggleItem.Enable()
		case supervisor.StateStarting:
			toggleItem.SetTitle("正在启动...")
			toggleItem.Disable()
		case supervisor.StateStopping:
			toggleItem.SetTitle("正在停止...")
			toggleItem.Disable()
		default:
			toggleItem.SetTitle("开启代理")
			toggleItem.Enable()
		}
	}
}

func (c *Controller) onReady() {
	systray.SetIcon(IconBytes(IconStopped))
	systray.SetTooltip("winspot-proxy · 已停止")
	systray.SetOnTapped(func() {
		if c.cb.OnToggleWindow != nil {
			c.cb.OnToggleWindow()
		}
	})

	statusItem := systray.AddMenuItem("○ 已停止 · 热点直连", "当前代理状态")
	statusItem.Disable()
	systray.AddSeparator()
	toggleItem := systray.AddMenuItem("开启代理", "启动或停止热点透明代理")
	openItem := systray.AddMenuItem("打开主界面", "显示控制面板")
	systray.AddSeparator()
	quitItem := systray.AddMenuItem("退出", "优雅停止代理并退出程序")

	c.mu.Lock()
	c.statusItem = statusItem
	c.toggleItem = toggleItem
	c.openItem = openItem
	c.quitItem = quitItem
	c.lastIcon = IconStopped
	c.lastTooltip = "winspot-proxy · 已停止"
	c.ready = true
	pending := c.pending
	c.pending = nil
	c.mu.Unlock()

	if pending != nil {
		c.Update(*pending)
	}

	go func() {
		for {
			select {
			case _, ok := <-toggleItem.ClickedCh:
				if !ok {
					return
				}
				if c.cb.OnToggleProxy != nil {
					go c.cb.OnToggleProxy()
				}
			case _, ok := <-openItem.ClickedCh:
				if !ok {
					return
				}
				if c.cb.OnShowWindow != nil {
					go c.cb.OnShowWindow()
				}
			case _, ok := <-quitItem.ClickedCh:
				if !ok {
					return
				}
				if c.cb.OnQuit != nil {
					go c.cb.OnQuit()
				}
				return
			}
		}
	}()
}

func (c *Controller) onExit() {
	// Invoked on Quit() and Windows WM_ENDSESSION (logoff/shutdown).
	if c.cb.OnSystemExit != nil {
		c.cb.OnSystemExit()
	}
}

func pickIconKind(st supervisor.Status) IconKind {
	switch st.State {
	case supervisor.StateStarting, supervisor.StateStopping:
		return IconStarting
	case supervisor.StateRunning:
		if st.Warning != "" || st.Stats.UDPFallback || st.Stats.InjectErrors > 0 {
			return IconWarning
		}
		return IconRunning
	case supervisor.StateError:
		return IconError
	default:
		return IconStopped
	}
}

func formatStatusMenuLabel(st supervisor.Status) string {
	switch st.State {
	case supervisor.StateStarting:
		return "◌ 正在启动代理..."
	case supervisor.StateStopping:
		return "◌ 正在优雅停止..."
	case supervisor.StateRunning:
		addr := ""
		if st.ActiveConfig != nil {
			addr = st.ActiveConfig.SocksAddr()
		}
		if addr != "" {
			return fmt.Sprintf("● 运行中 · %s", addr)
		}
		return "● 运行中"
	case supervisor.StateError:
		return "✕ 启动或运行异常"
	default:
		return "○ 已停止 · 热点直连"
	}
}

func formatTooltip(st supervisor.Status) string {
	var tip string
	switch st.State {
	case supervisor.StateStarting:
		tip = "winspot-proxy · 正在启动..."
	case supervisor.StateStopping:
		tip = "winspot-proxy · 正在优雅停止..."
	case supervisor.StateRunning:
		tip = fmt.Sprintf("winspot-proxy · 运行中\n↓ %s  ↑ %s | TCP %d",
			st.Stats.DownlinkRateText,
			st.Stats.UplinkRateText,
			st.Stats.ActiveTCPConns,
		)
	case supervisor.StateError:
		tip = "winspot-proxy · 运行异常（点击查看日志）"
	default:
		tip = "winspot-proxy · 已停止（热点直连）"
	}
	// Windows NOTIFYICONDATA.szTip holds at most 127 UTF-16 code units + NUL.
	runes := []rune(tip)
	if len(runes) > 120 {
		return string(runes[:120])
	}
	return tip
}
