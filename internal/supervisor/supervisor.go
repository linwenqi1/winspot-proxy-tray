//go:build windows

package supervisor

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"winspot-proxy-tray/internal/config"
	"winspot-proxy-tray/internal/parser"
)

// State represents the supervised proxy lifecycle state.
type State string

const (
	StateStopped  State = "stopped"
	StateStarting State = "starting"
	StateRunning  State = "running"
	StateStopping State = "stopping"
	StateError    State = "error"
)

const (
	defaultGracefulStopTimeout = 3500 * time.Millisecond
	defaultStatsInterval       = time.Second
)

var requiredCoreFiles = []string{
	"hotspot-cli.exe",
	"WinDivert.dll",
	"WinDivert64.sys",
}

// Status is the complete immutable snapshot pushed to the frontend and system tray.
type Status struct {
	State        State                `json:"state"`
	Warning      string               `json:"warning"`
	LastError    string               `json:"last_error"`
	ActiveConfig *config.Config       `json:"active_config,omitempty"`
	Stats        parser.StatsSnapshot `json:"stats"`
	CoreReady    bool                 `json:"core_ready"`
	CoreMissing  []string             `json:"core_missing"`
	CoreDir      string               `json:"core_dir"`
	IsAdmin      bool                 `json:"is_admin"`
	WarnCount    int                  `json:"warn_count"`
	ErrorCount   int                  `json:"error_count"`
}

// Options configures Supervisor behavior and allows dependency injection in tests.
type Options struct {
	CoreDir             string
	FakeIPCachePath     string
	StatsInterval       time.Duration
	GracefulStopTimeout time.Duration
	OnStatus            func(Status)
	OnLog               func(parser.LogEntry)

	// Optional test hooks.
	checkAdmin      func() (bool, error)
	checkCLIRunning func() bool
	buildCommand    func(cfg config.Config, coreDir, cachePath string, statsInterval time.Duration) (*exec.Cmd, error)
}

// Supervisor manages the lifecycle of the sidecar hotspot-cli.exe process.
type Supervisor struct {
	opts   Options
	parser *parser.StreamParser

	mu           sync.Mutex
	state        State
	warning      string
	lastError    string
	activeConfig *config.Config
	cmd          *exec.Cmd
	job          *jobGuard
	ownConsole   bool
	stopping     bool
	doneCh       chan struct{}
}

// New creates a Supervisor ready to manage hotspot-cli.exe.
func New(opts Options) *Supervisor {
	if strings.TrimSpace(opts.CoreDir) == "" {
		opts.CoreDir = ResolveCoreDir()
	}
	if opts.StatsInterval <= 0 {
		opts.StatsInterval = defaultStatsInterval
	}
	if opts.GracefulStopTimeout <= 0 {
		opts.GracefulStopTimeout = defaultGracefulStopTimeout
	}
	if opts.checkAdmin == nil {
		opts.checkAdmin = IsAdmin
	}
	if opts.checkCLIRunning == nil {
		opts.checkCLIRunning = IsCLIRunning
	}
	if opts.buildCommand == nil {
		opts.buildCommand = defaultBuildCommand
	}
	return &Supervisor{
		opts:   opts,
		parser: parser.NewStreamParser(parser.DefaultRingCapacity),
		state:  StateStopped,
	}
}

// ResolveCoreDir locates the core/ folder containing hotspot-cli.exe and WinDivert files.
func ResolveCoreDir() string {
	candidates := make([]string, 0, 4)
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates, filepath.Join(exeDir, "core"), exeDir)
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, "core"))
	}
	for _, dir := range candidates {
		if ready, _ := CheckCoreFiles(dir); ready {
			return dir
		}
	}
	if len(candidates) > 0 {
		return candidates[0]
	}
	return filepath.Join(".", "core")
}

// CheckCoreFiles verifies hotspot-cli.exe, WinDivert.dll, and WinDivert64.sys exist in coreDir.
func CheckCoreFiles(coreDir string) (bool, []string) {
	missing := make([]string, 0, len(requiredCoreFiles))
	for _, name := range requiredCoreFiles {
		info, err := os.Stat(filepath.Join(coreDir, name))
		if err != nil || info.IsDir() {
			missing = append(missing, name)
		}
	}
	return len(missing) == 0, missing
}

func defaultBuildCommand(cfg config.Config, coreDir, cachePath string, statsInterval time.Duration) (*exec.Cmd, error) {
	if ready, missing := CheckCoreFiles(coreDir); !ready {
		return nil, fmt.Errorf("内核文件缺失 (%s)，请先运行 scripts/sync-core.ps1 同步内核", strings.Join(missing, ", "))
	}
	args, err := cfg.BuildCLIArgs(cachePath, statsInterval)
	if err != nil {
		return nil, err
	}
	exePath := filepath.Join(coreDir, "hotspot-cli.exe")
	cmd := exec.Command(exePath, args...)
	cmd.Dir = coreDir
	return cmd, nil
}

// Start validates cfg, runs pre-flight checks, and launches hotspot-cli.exe.
func (s *Supervisor) Start(cfg config.Config) error {
	if err := cfg.ValidateForStart(); err != nil {
		return err
	}

	isAdmin, err := s.opts.checkAdmin()
	if err != nil {
		return fmt.Errorf("检查管理员权限失败: %w", err)
	}
	if !isAdmin {
		return errors.New("权限不足：请以管理员身份运行本程序（WinDivert 驱动需要管理员权限）")
	}

	if s.opts.checkCLIRunning() {
		return errors.New("检测到已有 hotspot-cli 实例正在运行，请先关闭命令行窗口后再启动")
	}

	cmd, err := s.opts.buildCommand(cfg, s.opts.CoreDir, s.opts.FakeIPCachePath, s.opts.StatsInterval)
	if err != nil {
		return err
	}

	s.mu.Lock()
	if s.state == StateStarting || s.state == StateRunning || s.state == StateStopping {
		cur := s.state
		s.mu.Unlock()
		return fmt.Errorf("代理当前处于 %s 状态，无法重复启动", cur)
	}
	s.state = StateStarting
	s.warning = ""
	s.lastError = ""
	cfgCopy := cfg
	s.activeConfig = &cfgCopy
	s.stopping = false
	s.parser.ResetMetrics()
	s.mu.Unlock()

	s.emitAppLog("INFO", fmt.Sprintf("正在启动代理内核 (SOCKS5=%s, DNS=%s, UDP=%s)...", cfg.SocksAddr(), cfg.DNSMode, cfg.UDPMode))
	s.emitStatus()

	ownConsole := configureHiddenProcess(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		s.failStart(fmt.Sprintf("创建标准输出管道失败: %v", err))
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		s.failStart(fmt.Sprintf("创建错误输出管道失败: %v", err))
		return err
	}

	job, jobErr := newKillOnCloseJob()
	if jobErr != nil {
		s.emitAppLog("WARN", fmt.Sprintf("创建 Windows Job Object 失败（将继续启动）: %v", jobErr))
	}

	if err := cmd.Start(); err != nil {
		if job != nil {
			job.Close()
		}
		s.failStart(fmt.Sprintf("启动 hotspot-cli.exe 失败: %v", err))
		return err
	}

	if job != nil {
		if assignErr := job.AssignPID(cmd.Process.Pid); assignErr != nil {
			s.emitAppLog("WARN", fmt.Sprintf("绑定进程至 Job Object 失败: %v", assignErr))
			job.Close()
			job = nil
		}
	}

	doneCh := make(chan struct{})
	s.mu.Lock()
	s.cmd = cmd
	s.job = job
	s.ownConsole = ownConsole
	s.doneCh = doneCh
	s.mu.Unlock()

	var ioWG sync.WaitGroup
	ioWG.Add(2)
	go func() {
		defer ioWG.Done()
		s.readStream("stdout", stdout)
	}()
	go func() {
		defer ioWG.Done()
		s.readStream("stderr", stderr)
	}()

	go s.waitProcess(cmd, &ioWG, doneCh)
	return nil
}

// Stop gracefully stops the running hotspot-cli.exe via CTRL_BREAK_EVENT and waits for exit.
// Safe to call repeatedly or when already stopped.
func (s *Supervisor) Stop() error {
	s.mu.Lock()
	cmd := s.cmd
	doneCh := s.doneCh
	ownConsole := s.ownConsole
	if cmd == nil || cmd.Process == nil {
		if s.state != StateStopped {
			s.state = StateStopped
			s.activeConfig = nil
			s.warning = ""
		}
		s.mu.Unlock()
		s.emitStatus()
		return nil
	}
	if !s.stopping {
		s.stopping = true
		s.state = StateStopping
	}
	pid := uint32(cmd.Process.Pid)
	s.mu.Unlock()

	s.emitAppLog("INFO", "正在优雅停止代理并恢复热点直连...")
	s.emitStatus()

	if err := sendGracefulStop(pid, ownConsole); err != nil {
		s.emitAppLog("WARN", fmt.Sprintf("发送优雅退出信号失败，将直接终止内核进程: %v", err))
		_ = cmd.Process.Kill()
	}

	timer := time.NewTimer(s.opts.GracefulStopTimeout)
	defer timer.Stop()

	select {
	case <-doneCh:
		return nil
	case <-timer.C:
		s.emitAppLog("WARN", "内核优雅退出超时，执行强制终止")
		_ = cmd.Process.Kill()
		<-doneCh
		return nil
	}
}

// Restart stops any running instance and starts a fresh one with cfg.
func (s *Supervisor) Restart(cfg config.Config) error {
	if err := cfg.ValidateForStart(); err != nil {
		return err
	}
	if err := s.Stop(); err != nil {
		return err
	}
	return s.Start(cfg)
}

// Status returns a full snapshot of the supervisor state and live metrics.
func (s *Supervisor) Status() Status {
	ready, missing := CheckCoreFiles(s.opts.CoreDir)
	isAdmin, _ := s.opts.checkAdmin()
	warns, errs := s.parser.Counts()
	stats := s.parser.Snapshot()

	s.mu.Lock()
	var activeCopy *config.Config
	if s.activeConfig != nil {
		c := *s.activeConfig
		activeCopy = &c
	}
	st := Status{
		State:        s.state,
		Warning:      s.warning,
		LastError:    s.lastError,
		ActiveConfig: activeCopy,
		Stats:        stats,
		CoreReady:    ready,
		CoreMissing:  missing,
		CoreDir:      s.opts.CoreDir,
		IsAdmin:      isAdmin,
		WarnCount:    warns,
		ErrorCount:   errs,
	}
	s.mu.Unlock()
	return st
}

// Logs returns buffered log entries.
func (s *Supervisor) Logs() []parser.LogEntry {
	return s.parser.Logs()
}

// ClearLogs clears buffered log lines and warning/error badges.
func (s *Supervisor) ClearLogs() {
	s.parser.ClearLogs()
	s.emitStatus()
}

// ClearError clears an error state back to stopped when no process is running.
func (s *Supervisor) ClearError() {
	s.mu.Lock()
	if s.state == StateError && s.cmd == nil {
		s.state = StateStopped
		s.lastError = ""
		s.warning = ""
	}
	s.mu.Unlock()
	s.emitStatus()
}

func (s *Supervisor) failStart(msg string) {
	s.mu.Lock()
	s.state = StateError
	s.lastError = msg
	s.activeConfig = nil
	s.mu.Unlock()
	s.emitAppLog("ERROR", msg)
	s.emitStatus()
}

func (s *Supervisor) readStream(source string, r io.Reader) {
	scanner := bufio.NewScanner(r)
	// Allow generous line lengths for verbose debug or filter lines.
	scanner.Buffer(make([]byte, 0, 16*1024), 256*1024)
	for scanner.Scan() {
		res := s.parser.ParseLine(source, scanner.Text(), time.Now())
		if res.Entry.Seq == 0 {
			continue
		}
		if s.opts.OnLog != nil {
			s.opts.OnLog(res.Entry)
		}

		statusChanged := false
		s.mu.Lock()
		switch res.Kind {
		case parser.EventEngineStarted:
			if !s.stopping {
				s.state = StateRunning
				statusChanged = true
			}
		case parser.EventStatsUpdated:
			if s.state == StateStarting && !s.stopping {
				s.state = StateRunning
			}
			statusChanged = true
		case parser.EventWarning:
			if res.WarningMessage != "" {
				s.warning = res.WarningMessage
			}
			statusChanged = true
		case parser.EventFatalError:
			if res.ErrorMessage != "" {
				s.lastError = res.ErrorMessage
			}
			statusChanged = true
		case parser.EventEngineStopped:
			statusChanged = true
		}
		s.mu.Unlock()

		if statusChanged {
			s.emitStatus()
		}
	}
}

func (s *Supervisor) waitProcess(cmd *exec.Cmd, ioWG *sync.WaitGroup, doneCh chan struct{}) {
	waitErr := cmd.Wait()
	ioWG.Wait()

	s.mu.Lock()
	wasStopping := s.stopping
	job := s.job
	s.cmd = nil
	s.job = nil
	s.doneCh = nil
	s.stopping = false
	s.ownConsole = false

	if wasStopping {
		s.state = StateStopped
		s.warning = ""
		s.lastError = ""
		s.activeConfig = nil
	} else {
		if waitErr != nil {
			if s.lastError == "" {
				s.lastError = fmt.Sprintf("代理内核异常退出: %v", waitErr)
			}
			s.state = StateError
		} else if s.lastError != "" {
			s.state = StateError
		} else {
			s.state = StateStopped
		}
		s.activeConfig = nil
	}
	finalState := s.state
	finalErr := s.lastError
	s.mu.Unlock()

	if job != nil {
		job.Close()
	}

	if finalState == StateStopped {
		s.emitAppLog("INFO", "代理已停止，热点已恢复直连")
	} else if finalState == StateError {
		s.emitAppLog("ERROR", finalErr)
	}

	close(doneCh)
	s.emitStatus()
}

func (s *Supervisor) emitAppLog(level, msg string) {
	entry := s.parser.AppendApp(level, msg)
	if s.opts.OnLog != nil {
		s.opts.OnLog(entry)
	}
}

func (s *Supervisor) emitStatus() {
	if s.opts.OnStatus != nil {
		s.opts.OnStatus(s.Status())
	}
}
