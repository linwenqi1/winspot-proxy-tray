package parser

import (
	"testing"
	"time"
)

func TestParseEngineLifecycleAndWarnings(t *testing.T) {
	p := NewStreamParser(100)
	t0 := time.Date(2026, 12, 8, 15, 0, 0, 0, time.Local)

	// SOCKS5 unreachable warning
	warnRes := p.ParseLine("stdout", `time=2026-12-08T15:00:00.100+08:00 level=WARN msg="SOCKS5 代理连通性探测失败（程序仍将启动，请尽快确认本地代理已监听）" socks5=127.0.0.1:7897 err="dial tcp 127.0.0.1:7897: connectex"`, t0)
	if warnRes.Kind != EventWarning {
		t.Fatalf("expected EventWarning, got %q", warnRes.Kind)
	}
	if warnRes.WarningMessage == "" {
		t.Fatalf("expected non-empty warning summary")
	}

	// Engine started
	startRes := p.ParseLine("stdout", `time=2026-12-08T15:00:01.000+08:00 level=INFO msg=透明代理引擎已启动 host_ip=10.25.182.18 hotspot_cidr=192.168.137.0/24 socks5=127.0.0.1:7897 dns_mode=fakeip fakeip_restored=38 udp_mode=socks5`, t0.Add(time.Second))
	if startRes.Kind != EventEngineStarted || startRes.Stats == nil {
		t.Fatalf("expected EventEngineStarted, got %+v", startRes)
	}
	if startRes.Stats.HostIP != "10.25.182.18" || startRes.Stats.FakeIPRestored != 38 || startRes.Stats.EffectiveUDPMode != "socks5" {
		t.Fatalf("unexpected start stats: %+v", startRes.Stats)
	}

	// Engine stopped
	stopRes := p.ParseLine("stdout", `time=2026-12-08T15:00:10.000+08:00 level=INFO msg=透明代理引擎已停止，热点流量已恢复系统直连`, t0.Add(10*time.Second))
	if stopRes.Kind != EventEngineStopped {
		t.Fatalf("expected EventEngineStopped, got %q", stopRes.Kind)
	}
}

func TestParseStatsAndThroughputRate(t *testing.T) {
	p := NewStreamParser(100)
	t1 := time.Date(2026, 12, 8, 15, 4, 5, 0, time.Local)
	t2 := t1.Add(2 * time.Second)

	line1 := `[15:04:05][运行统计] 状态=running 运行=1m10s | TCP 活跃=12 累计=340(域名=280) 失败=1 | UDP 会话=2/15(失败=0) 包=120/118 | DNS 劫持=89(池=42) | 上行=1.00 MiB 下行=10.00 MiB | 收包=12000 回注=11980(错=0) | 丢弃 QUIC=35 IPv6=12 | 协议栈 csum=0 inv=0 retx=2 to=0 rst=5 q=0`
	res1 := p.ParseLine("stdout", line1, t1)
	if res1.Kind != EventStatsUpdated || res1.Stats == nil {
		t.Fatalf("expected EventStatsUpdated, got %+v", res1)
	}
	if res1.Stats.ActiveTCPConns != 12 || res1.Stats.DNSHijacks != 89 || res1.Stats.FakeIPCount != 42 || res1.Stats.ActiveUDPSessions != 2 {
		t.Fatalf("unexpected parsed fields: %+v", res1.Stats)
	}

	line2 := `[15:04:07][运行统计] 状态=running 运行=1m12s | TCP 活跃=14 累计=350(域名=290) 失败=1 | UDP 会话=3/16(失败=0) 包=130/128 | DNS 劫持=95(池=45) | 上行=1.50 MiB 下行=12.00 MiB | 收包=13000 回注=12980(错=1) | 丢弃 QUIC=38 IPv6=12 | 协议栈 csum=0 inv=0 retx=2 to=0 rst=5 q=0`
	res2 := p.ParseLine("stdout", line2, t2)
	if res2.Kind != EventStatsUpdated || res2.Stats == nil {
		t.Fatalf("expected EventStatsUpdated on second sample")
	}
	if res2.Stats.DownlinkRateText != "1.00 MiB/s" {
		t.Fatalf("expected DownlinkRateText 1.00 MiB/s, got %q (bps=%f)", res2.Stats.DownlinkRateText, res2.Stats.DownlinkRateBps)
	}
	if res2.Stats.UplinkRateText != "256.0 KiB/s" {
		t.Fatalf("expected UplinkRateText 256.0 KiB/s, got %q (bps=%f)", res2.Stats.UplinkRateText, res2.Stats.UplinkRateBps)
	}
	if res2.Stats.InjectErrors != 1 {
		t.Fatalf("expected InjectErrors=1, got %d", res2.Stats.InjectErrors)
	}
}

func TestParseStatsWithoutUDPAndWithFallback(t *testing.T) {
	p := NewStreamParser(50)
	now := time.Now()

	noUDP := `[15:04:05][运行统计] 状态=running 运行=5s | TCP 活跃=1 累计=3(域名=2) 失败=0 | DNS 劫持=5(池=5) | 上行=512 B 下行=2.00 KiB | 收包=10 回注=10(错=0) | 丢弃 QUIC=0 IPv6=0 | 协议栈 csum=0 inv=0 retx=0 to=0 rst=0 q=0`
	r1 := p.ParseLine("stdout", noUDP, now)
	if r1.Kind != EventStatsUpdated || r1.Stats.TotalTCPConns != 3 || r1.Stats.DownlinkBytes != 2048 {
		t.Fatalf("failed parsing drop-quic stats: %+v", r1)
	}

	fallback := `[15:04:06][运行统计] 状态=running 运行=6s | TCP 活跃=1 累计=3(域名=2) 失败=0 | UDP=drop-quic(启动已回退直连) | DNS 劫持=5(池=5) | 上行=512 B 下行=2.00 KiB | 收包=10 回注=10(错=0) | 丢弃 QUIC=0 IPv6=0 | 协议栈 csum=0 inv=0 retx=0 to=0 rst=0 q=0`
	r2 := p.ParseLine("stdout", fallback, now.Add(time.Second))
	if r2.Kind != EventStatsUpdated || !r2.Stats.UDPFallback {
		t.Fatalf("expected UDPFallback=true, got %+v", r2.Stats)
	}
}

func TestRingBufferCapacityAndStderr(t *testing.T) {
	p := NewStreamParser(3)
	now := time.Now()

	p.ParseLine("stdout", "line 1", now)
	p.ParseLine("stdout", "line 2", now)
	p.ParseLine("stdout", "line 3", now)
	res := p.ParseLine("stderr", "[错误] 权限不足：请以管理员身份运行", now)

	if res.Kind != EventFatalError || res.ErrorMessage != "权限不足：请以管理员身份运行" {
		t.Fatalf("unexpected stderr parse result: %+v", res)
	}
	logs := p.Logs()
	if len(logs) != 3 {
		t.Fatalf("expected ring capped at 3, got %d", len(logs))
	}
	if logs[0].Message != "line 2" || logs[2].Level != "ERROR" {
		t.Fatalf("unexpected ring contents: %+v", logs)
	}
}
