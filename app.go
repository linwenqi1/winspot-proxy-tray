//go:build windows

package main

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"winspot-proxy-tray/internal/config"
	"winspot-proxy-tray/internal/parser"
	"winspot-proxy-tray/internal/supervisor"
	"winspot-proxy-tray/internal/tray"
)

// BootstrapData is returned on initial frontend load so the UI renders in one round-trip.
type BootstrapData struct {
	Config       config.Config      `json:"config"`
	ConfigExists bool               `json:"config_exists"`
	ConfigPath   string             `json:"config_path"`
	Status       supervisor.Status  `json:"status"`
	Logs         []parser.LogEntry  `json:"logs"`
}

// UINotice notifies the frontend of tray-initiated feedback (e.g. missing SOCKS5 port).
type UINotice struct {
	Level   string `json:"level"`   // info, warn, error
	Message string `json:"message"`
	Focus   string `json:"focus,omitempty"`
}

// App binds backend capabilities to the Wails WebView2 UI and coordinates the system tray.
type App struct {
	ctx   context.Context
	store *config.Store
	sup   *supervisor.Supervisor
	tray  *tray.Controller

	cfgMu        sync.RWMutex
	cfg          config.Config
	configExists bool

	windowVisible atomic.Bool
	quitting      atomic.Bool
	shutdownOnce  sync.Once
}

func NewApp(startHidden bool) *App {
	store := config.NewStore("")
	cfg, existed, err := store.Load()
	if err != nil {
		cfg = config.Default()
	}

	a := &App{
		store:        store,
		cfg:          cfg,
		configExists: existed,
	}
	a.windowVisible.Store(!startHidden)

	a.sup = supervisor.New(supervisor.Options{
		CoreDir:         supervisor.ResolveCoreDir(),
		FakeIPCachePath: store.FakeIPCachePath(),
		StatsInterval:   time.Second,
		OnStatus:        a.handleStatusUpdate,
		OnLog:           a.handleLogEntry,
	})

	a.tray = tray.New(tray.Callbacks{
		OnToggleWindow: a.ToggleWindow,
		OnShowWindow:   a.ShowWindow,
		OnToggleProxy:  a.ToggleProxyFromTray,
		OnQuit:         a.RequestQuit,
		OnSystemExit:   a.cleanupOnExit,
	})
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.tray.Start()
	a.tray.Update(a.sup.Status())
}

func (a *App) beforeClose(ctx context.Context) bool {
	if a.quitting.Load() {
		return false
	}
	// Closing the window minimizes it to the system tray while keeping the proxy running.
	a.windowVisible.Store(false)
	wailsRuntime.WindowHide(ctx)
	return true
}

func (a *App) shutdown(_ context.Context) {
	a.cleanupOnExit()
	a.tray.Quit()
}

func (a *App) cleanupOnExit() {
	a.shutdownOnce.Do(func() {
		_ = a.sup.Stop()
	})
}

// RequestQuit gracefully stops the proxy sidecar and exits both tray and window.
func (a *App) RequestQuit() {
	if !a.quitting.CompareAndSwap(false, true) {
		return
	}
	a.cleanupOnExit()
	a.tray.Quit()
	if a.ctx != nil {
		wailsRuntime.Quit(a.ctx)
	}
}

// ShowWindow brings the main window to the foreground.
func (a *App) ShowWindow() {
	if a.ctx == nil {
		return
	}
	a.windowVisible.Store(true)
	wailsRuntime.WindowUnminimise(a.ctx)
	wailsRuntime.WindowShow(a.ctx)
}

// HideWindow hides the main window to the system tray.
func (a *App) HideWindow() {
	if a.ctx == nil {
		return
	}
	a.windowVisible.Store(false)
	wailsRuntime.WindowHide(a.ctx)
}

// ToggleWindow toggles main window visibility when left-clicking the tray icon.
func (a *App) ToggleWindow() {
	if a.windowVisible.Load() {
		a.HideWindow()
		return
	}
	a.ShowWindow()
}

// ToggleProxyFromTray starts or stops the proxy from the tray context menu.
func (a *App) ToggleProxyFromTray() {
	st := a.sup.Status()
	switch st.State {
	case supervisor.StateRunning:
		_ = a.sup.Stop()
	case supervisor.StateStarting, supervisor.StateStopping:
		return
	default:
		a.cfgMu.RLock()
		cfg := a.cfg
		a.cfgMu.RUnlock()
		if err := cfg.ValidateForStart(); err != nil {
			a.ShowWindow()
			a.emitNotice(UINotice{
				Level:   "warn",
				Message: err.Error(),
				Focus:   "socks_port",
			})
			return
		}
		if err := a.sup.Start(cfg); err != nil {
			a.ShowWindow()
			a.emitNotice(UINotice{
				Level:   "error",
				Message: err.Error(),
			})
		}
	}
}

// GetBootstrap returns initial configuration, current status, and buffered logs.
func (a *App) GetBootstrap() BootstrapData {
	a.cfgMu.RLock()
	cfg := a.cfg
	existed := a.configExists
	a.cfgMu.RUnlock()

	return BootstrapData{
		Config:       cfg,
		ConfigExists: existed,
		ConfigPath:   a.store.ConfigPath(),
		Status:       a.sup.Status(),
		Logs:         a.sup.Logs(),
	}
}

// GetStatus returns the current supervisor snapshot.
func (a *App) GetStatus() supervisor.Status {
	return a.sup.Status()
}

// SaveConfig validates and persists configuration to disk.
func (a *App) SaveConfig(cfg config.Config) (config.Config, error) {
	if err := cfg.ValidateForSave(); err != nil {
		return cfg, err
	}
	if err := a.store.Save(cfg); err != nil {
		return cfg, err
	}
	a.cfgMu.Lock()
	a.cfg = cfg
	a.configExists = true
	a.cfgMu.Unlock()
	return cfg, nil
}

// ResetAdvancedConfig restores advanced fields to defaults while preserving the user's SOCKS5 IP & port.
func (a *App) ResetAdvancedConfig() (config.Config, error) {
	a.cfgMu.RLock()
	cur := a.cfg
	a.cfgMu.RUnlock()

	reset := config.Default()
	reset.SocksIP = cur.SocksIP
	reset.SocksPort = cur.SocksPort
	return a.SaveConfig(reset)
}

// ProbeSocks tests TCP reachability of the configured local SOCKS5 proxy.
func (a *App) ProbeSocks(ip string, port int) error {
	return config.ProbeSocks(ip, port, 1500*time.Millisecond)
}

// StartProxy saves cfg and launches hotspot-cli.exe.
func (a *App) StartProxy(cfg config.Config) error {
	if err := cfg.ValidateForStart(); err != nil {
		return err
	}
	saved, err := a.SaveConfig(cfg)
	if err != nil {
		return err
	}
	return a.sup.Start(saved)
}

// StopProxy gracefully stops hotspot-cli.exe and restores direct hotspot traffic.
func (a *App) StopProxy() error {
	return a.sup.Stop()
}

// RestartProxy saves cfg and gracefully restarts hotspot-cli.exe.
func (a *App) RestartProxy(cfg config.Config) error {
	if err := cfg.ValidateForStart(); err != nil {
		return err
	}
	saved, err := a.SaveConfig(cfg)
	if err != nil {
		return err
	}
	return a.sup.Restart(saved)
}

// ClearLogs clears buffered log entries in memory.
func (a *App) ClearLogs() {
	a.sup.ClearLogs()
}

// ClearFakeIPCache removes the persisted Fake-IP cache file when the proxy is stopped.
func (a *App) ClearFakeIPCache() error {
	st := a.sup.Status()
	if st.State == supervisor.StateRunning || st.State == supervisor.StateStarting || st.State == supervisor.StateStopping {
		return fmt.Errorf("请先停止代理后再清空 Fake-IP 缓存")
	}
	return a.store.ClearFakeIPCache()
}

func (a *App) handleStatusUpdate(st supervisor.Status) {
	a.tray.Update(st)
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "proxy:status", st)
	}
}

func (a *App) handleLogEntry(entry parser.LogEntry) {
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "proxy:log", entry)
	}
}

func (a *App) emitNotice(n UINotice) {
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "ui:notice", n)
	}
}
