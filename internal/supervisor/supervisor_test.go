//go:build windows

package supervisor

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"

	"winspot-proxy-tray/internal/config"
)

// TestHelperChildProcess acts as a fake hotspot-cli.exe subprocess during tests.
// It emits the exact slog startup message and waits for os.Interrupt / SIGTERM
// to verify CTRL_BREAK_EVENT triggers graceful shutdown instead of hard kill.
func TestHelperChildProcess(t *testing.T) {
	if os.Getenv("WINSPOT_TEST_HELPER") != "1" {
		return
	}
	mode := os.Getenv("WINSPOT_TEST_MODE")
	if mode == "fail-start" {
		fmt.Fprintln(os.Stderr, "[错误] 模拟启动参数错误")
		os.Exit(1)
	}
	if mode == "detached-parent" {
		// Runs without any console (DETACHED_PROCESS), mirroring -H=windowsgui production exe.
		outFile := os.Getenv("WINSPOT_TEST_OUTFILE")
		if hasAttachedConsole() {
			_ = os.WriteFile(outFile, []byte("ERROR: parent unexpectedly has console"), 0o600)
			os.Exit(2)
		}
		sup := New(Options{
			CoreDir:             os.TempDir(),
			GracefulStopTimeout: 3 * time.Second,
			checkAdmin:          func() (bool, error) { return true, nil },
			checkCLIRunning:     func() bool { return false },
			buildCommand:        makeHelperCmdBuilder("normal"),
		})
		cfg := config.Default()
		cfg.SocksPort = 7897
		if err := sup.Start(cfg); err != nil {
			_ = os.WriteFile(outFile, []byte("START_ERR: "+err.Error()), 0o600)
			os.Exit(3)
		}
		deadline := time.Now().Add(4 * time.Second)
		for time.Now().Before(deadline) {
			if sup.Status().State == StateRunning {
				break
			}
			time.Sleep(30 * time.Millisecond)
		}
		if sup.Status().State != StateRunning {
			_ = os.WriteFile(outFile, []byte("NOT_RUNNING: "+string(sup.Status().State)), 0o600)
			os.Exit(4)
		}
		if err := sup.Stop(); err != nil {
			_ = os.WriteFile(outFile, []byte("STOP_ERR: "+err.Error()), 0o600)
			os.Exit(5)
		}
		graceful := false
		for _, entry := range sup.Logs() {
			if strings.Contains(entry.Message, "GRACEFUL_SHUTDOWN_VERIFIED") {
				graceful = true
				break
			}
		}
		if !graceful {
			_ = os.WriteFile(outFile, []byte("NO_GRACEFUL_MARKER"), 0o600)
			os.Exit(6)
		}
		_ = os.WriteFile(outFile, []byte("DETACHED_TRAY_GRACEFUL_OK"), 0o600)
		os.Exit(0)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	fmt.Println(`time=2026-12-08T15:00:00+08:00 level=INFO msg=透明代理引擎已启动 host_ip=10.25.182.18 hotspot_cidr=192.168.137.0/24 socks5=127.0.0.1:7897 dns_mode=fakeip fakeip_restored=12 udp_mode=drop-quic`)
	fmt.Println(`[15:00:01][运行统计] 状态=running 运行=1s | TCP 活跃=2 累计=5(域名=4) 失败=0 | DNS 劫持=7(池=12) | 上行=1.00 KiB 下行=4.00 KiB | 收包=10 回注=10(错=0) | 丢弃 QUIC=1 IPv6=0 | 协议栈 csum=0 inv=0 retx=0 to=0 rst=0 q=0`)

	<-ctx.Done()
	fmt.Println(`time=2026-12-08T15:00:02+08:00 level=INFO msg=透明代理引擎已停止，热点流量已恢复系统直连`)
	fmt.Println("GRACEFUL_SHUTDOWN_VERIFIED")
	os.Exit(0)
}

func makeHelperCmdBuilder(mode string) func(config.Config, string, string, time.Duration) (*exec.Cmd, error) {
	return func(_ config.Config, _, _ string, _ time.Duration) (*exec.Cmd, error) {
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		cmd := exec.Command(exe, "-test.run=^TestHelperChildProcess$")
		cmd.Env = append(os.Environ(),
			"WINSPOT_TEST_HELPER=1",
			"WINSPOT_TEST_MODE="+mode,
		)
		return cmd, nil
	}
}

func TestSupervisorGracefulStartAndStop(t *testing.T) {
	sup := New(Options{
		CoreDir:             t.TempDir(),
		GracefulStopTimeout: 3 * time.Second,
		checkAdmin:          func() (bool, error) { return true, nil },
		checkCLIRunning:     func() bool { return false },
		buildCommand:        makeHelperCmdBuilder("normal"),
	})

	cfg := config.Default()
	cfg.SocksPort = 7897

	if err := sup.Start(cfg); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if sup.Status().State == StateRunning {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	st := sup.Status()
	if st.State != StateRunning {
		t.Fatalf("expected StateRunning, got %s (lastErr=%q)", st.State, st.LastError)
	}
	if st.Stats.HostIP != "10.25.182.18" || st.Stats.FakeIPRestored != 12 {
		t.Fatalf("unexpected stats after start: %+v", st.Stats)
	}

	if err := sup.Stop(); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}
	if sup.Status().State != StateStopped {
		t.Fatalf("expected StateStopped after Stop, got %s", sup.Status().State)
	}

	// Verify the child actually received CTRL_BREAK_EVENT and ran its graceful shutdown path.
	gracefulSeen := false
	for _, entry := range sup.Logs() {
		if strings.Contains(entry.Message, "GRACEFUL_SHUTDOWN_VERIFIED") {
			gracefulSeen = true
			break
		}
	}
	if !gracefulSeen {
		t.Fatalf("child did not complete graceful shutdown; logs=%+v", sup.Logs())
	}
}

func TestSupervisorCapturesStartupError(t *testing.T) {
	sup := New(Options{
		CoreDir:         t.TempDir(),
		checkAdmin:      func() (bool, error) { return true, nil },
		checkCLIRunning: func() bool { return false },
		buildCommand:    makeHelperCmdBuilder("fail-start"),
	})

	cfg := config.Default()
	cfg.SocksPort = 7897

	if err := sup.Start(cfg); err != nil {
		t.Fatalf("Start returned synchronous error unexpectedly: %v", err)
	}

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if sup.Status().State == StateError {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	st := sup.Status()
	if st.State != StateError {
		t.Fatalf("expected StateError, got %s", st.State)
	}
	if !strings.Contains(st.LastError, "模拟启动参数错误") {
		t.Fatalf("expected stderr error captured, got %q", st.LastError)
	}
}

func TestSupervisorPreflightGuards(t *testing.T) {
	cfg := config.Default()
	cfg.SocksPort = 7897

	t.Run("rejects non-admin", func(t *testing.T) {
		sup := New(Options{
			CoreDir:         t.TempDir(),
			checkAdmin:      func() (bool, error) { return false, nil },
			checkCLIRunning: func() bool { return false },
		})
		if err := sup.Start(cfg); err == nil || !strings.Contains(err.Error(), "管理员") {
			t.Fatalf("expected admin error, got %v", err)
		}
	})

	t.Run("rejects cli singleton conflict", func(t *testing.T) {
		sup := New(Options{
			CoreDir:         t.TempDir(),
			checkAdmin:      func() (bool, error) { return true, nil },
			checkCLIRunning: func() bool { return true },
		})
		if err := sup.Start(cfg); err == nil || !strings.Contains(err.Error(), "hotspot-cli") {
			t.Fatalf("expected singleton conflict error, got %v", err)
		}
	})
}

func TestSupervisorGracefulStopFromNoConsoleParent(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable failed: %v", err)
	}
	outFile := t.TempDir() + `\result.txt`
	cmd := exec.Command(exe, "-test.run=^TestHelperChildProcess$")
	cmd.Env = append(os.Environ(),
		"WINSPOT_TEST_HELPER=1",
		"WINSPOT_TEST_MODE=detached-parent",
		"WINSPOT_TEST_OUTFILE="+outFile,
	)
	const detachedProcess = 0x00000008
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: detachedProcess,
	}

	if err := cmd.Run(); err != nil {
		raw, _ := os.ReadFile(outFile)
		t.Fatalf("detached parent failed: %v (detail=%q)", err, string(raw))
	}
	raw, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("read detached result failed: %v", err)
	}
	if string(raw) != "DETACHED_TRAY_GRACEFUL_OK" {
		t.Fatalf("unexpected detached result: %q", string(raw))
	}
}
