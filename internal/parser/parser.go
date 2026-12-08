package parser

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const DefaultRingCapacity = 1000

// LogEntry represents one captured line from hotspot-cli.exe.
type LogEntry struct {
	Seq       uint64 `json:"seq"`
	Timestamp string `json:"timestamp"`
	Level     string `json:"level"`  // INFO, WARN, ERROR, DEBUG, STATS
	Source    string `json:"source"` // stdout, stderr, tray
	Message   string `json:"message"`
}

// StatsSnapshot holds parsed live metrics + computed instantaneous throughput.
type StatsSnapshot struct {
	UpdatedAt          string  `json:"updated_at"`
	State              string  `json:"state"`
	Uptime             string  `json:"uptime"`
	HostIP             string  `json:"host_ip"`
	EffectiveUDPMode   string  `json:"effective_udp_mode"`
	UDPFallback        bool    `json:"udp_fallback"`
	FakeIPRestored     int     `json:"fakeip_restored"`
	ActiveTCPConns     int64   `json:"active_tcp_conns"`
	TotalTCPConns      int64   `json:"total_tcp_conns"`
	DomainTCPConns     int64   `json:"domain_tcp_conns"`
	FailedTCPConns     int64   `json:"failed_tcp_conns"`
	ActiveUDPSessions  int64   `json:"active_udp_sessions"`
	TotalUDPSessions   int64   `json:"total_udp_sessions"`
	FailedUDPSessions  int64   `json:"failed_udp_sessions"`
	UDPUplinkPackets   int64   `json:"udp_uplink_packets"`
	UDPDownlinkPackets int64   `json:"udp_downlink_packets"`
	DNSHijacks         int64   `json:"dns_hijacks"`
	FakeIPCount        int     `json:"fakeip_count"`
	UplinkBytes        int64   `json:"uplink_bytes"`
	DownlinkBytes      int64   `json:"downlink_bytes"`
	UplinkText         string  `json:"uplink_text"`
	DownlinkText       string  `json:"downlink_text"`
	UplinkRateBps      float64 `json:"uplink_rate_bps"`
	DownlinkRateBps    float64 `json:"downlink_rate_bps"`
	UplinkRateText     string  `json:"uplink_rate_text"`
	DownlinkRateText   string  `json:"downlink_rate_text"`
	RecvTCPPackets     int64   `json:"recv_tcp_packets"`
	InjectPackets      int64   `json:"inject_packets"`
	InjectErrors       int64   `json:"inject_errors"`
	DroppedQUIC        int64   `json:"dropped_quic"`
	DroppedIPv6        int64   `json:"dropped_ipv6"`
	ChecksumErrors     int64   `json:"checksum_errors"`
	InvalidSegments    int64   `json:"invalid_segments"`
}

// EventKind identifies high-level lifecycle signals detected from CLI output.
type EventKind string

const (
	EventNone           EventKind = ""
	EventEngineStarted  EventKind = "engine_started"
	EventEngineStopped  EventKind = "engine_stopped"
	EventStatsUpdated   EventKind = "stats_updated"
	EventWarning        EventKind = "warning"
	EventFatalError     EventKind = "fatal_error"
)

// ParsedLine summarizes what the parser extracted from a single output line.
type ParsedLine struct {
	Entry          LogEntry
	Kind           EventKind
	WarningMessage string
	ErrorMessage   string
	Stats          *StatsSnapshot
}

var (
	reStatsLine = regexp.MustCompile(
		`^\[(?P<clock>\d{2}:\d{2}:\d{2})\]\[(?P<label>运行统计|最终统计)\]\s+状态=(?P<state>\S+)\s+运行=(?P<uptime>\S+)\s+\|\s+TCP\s+活跃=(?P<tcp_act>\d+)\s+累计=(?P<tcp_tot>\d+)\(域名=(?P<tcp_dom>\d+)\)\s+失败=(?P<tcp_fail>\d+)(?P<udp_part>.*?)\|\s+DNS\s+劫持=(?P<dns>\d+)\(池=(?P<pool>\d+)\)\s+\|\s+上行=(?P<up>[0-9.]+\s+\S+)\s+下行=(?P<down>[0-9.]+\s+\S+)\s+\|\s+收包=(?P<recv>\d+)\s+回注=(?P<inj>\d+)\(错=(?P<inj_err>\d+)\)\s+\|\s+丢弃\s+QUIC=(?P<quic>\d+)\s+IPv6=(?P<ipv6>\d+)\s+\|\s+协议栈\s+csum=(?P<csum>\d+)\s+inv=(?P<inv>\d+)`,
	)
	reUDPSessions = regexp.MustCompile(
		`UDP\s+会话=(\d+)/(\d+)\(失败=(\d+)\)\s+包=(\d+)/(\d+)`,
	)
	reBannerHostIP = regexp.MustCompile(`^\s*宿主机\s*IP\s*:\s*([0-9.]+)`)
)

// StreamParser incrementally parses stdout/stderr lines from hotspot-cli.exe,
// computing real-time throughput and maintaining a bounded ring buffer of logs.
type StreamParser struct {
	mu           sync.Mutex
	ring         []LogEntry
	capacity     int
	nextSeq      uint64
	warnCount    int
	errorCount   int
	stats        StatsSnapshot
	hasPrevBytes bool
	prevSampleAt time.Time
	prevUpBytes  int64
	prevDnBytes  int64
}

// NewStreamParser returns a fresh StreamParser with the given log ring capacity.
func NewStreamParser(capacity int) *StreamParser {
	if capacity <= 0 {
		capacity = DefaultRingCapacity
	}
	return &StreamParser{
		ring:     make([]LogEntry, 0, min(capacity, 256)),
		capacity: capacity,
		stats: StatsSnapshot{
			UplinkText:       "0 B",
			DownlinkText:     "0 B",
			UplinkRateText:   "0 B/s",
			DownlinkRateText: "0 B/s",
		},
	}
}

// ResetMetrics clears per-run counters and throughput history while keeping logs intact.
func (p *StreamParser) ResetMetrics() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stats = StatsSnapshot{
		UplinkText:       "0 B",
		DownlinkText:     "0 B",
		UplinkRateText:   "0 B/s",
		DownlinkRateText: "0 B/s",
	}
	p.hasPrevBytes = false
	p.prevSampleAt = time.Time{}
	p.prevUpBytes = 0
	p.prevDnBytes = 0
}

// ClearLogs empties the stored log ring buffer and warning/error counters.
func (p *StreamParser) ClearLogs() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ring = p.ring[:0]
	p.warnCount = 0
	p.errorCount = 0
}

// Logs returns a copy of all buffered log entries in chronological order.
func (p *StreamParser) Logs() []LogEntry {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]LogEntry, len(p.ring))
	copy(out, p.ring)
	return out
}

// Counts returns total buffered warnings and errors.
func (p *StreamParser) Counts() (warns int, errs int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.warnCount, p.errorCount
}

// Snapshot returns the latest parsed StatsSnapshot.
func (p *StreamParser) Snapshot() StatsSnapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stats
}

// AppendApp appends a tray-app-originated log message (e.g., startup/shutdown notices).
func (p *StreamParser) AppendApp(level, msg string) LogEntry {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.appendLocked(strings.ToUpper(level), "tray", msg, time.Now())
}

// ParseLine parses one line from stdout or stderr at timestamp now.
func (p *StreamParser) ParseLine(source, raw string, now time.Time) ParsedLine {
	line := strings.TrimRight(raw, "\r\n")
	if strings.TrimSpace(line) == "" {
		return ParsedLine{}
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	// 1. stderr errors (e.g. "[错误] 权限不足：...")
	if source == "stderr" {
		errMsg := strings.TrimSpace(strings.TrimPrefix(line, "[错误]"))
		entry := p.appendLocked("ERROR", source, line, now)
		return ParsedLine{
			Entry:        entry,
			Kind:         EventFatalError,
			ErrorMessage: errMsg,
		}
	}

	// 2. Periodic stats line printed by hotspot-cli printStats()
	if m := reStatsLine.FindStringSubmatch(line); m != nil {
		snap := p.applyStatsMatchLocked(m, now)
		entry := p.appendLocked("STATS", source, line, now)
		snapCopy := snap
		return ParsedLine{
			Entry: entry,
			Kind:  EventStatsUpdated,
			Stats: &snapCopy,
		}
	}

	// 3. Banner host IP fallback (before engine started log arrives)
	if bm := reBannerHostIP.FindStringSubmatch(line); bm != nil {
		p.stats.HostIP = bm[1]
	}

	// 4. slog TextHandler lines ("time=... level=INFO msg=...")
	if kv, ok := parseLogfmt(line); ok {
		level := strings.ToUpper(kv["level"])
		if level == "" {
			level = "INFO"
		}
		msg := kv["msg"]
		entry := p.appendLocked(level, source, line, now)
		res := ParsedLine{Entry: entry}

		switch {
		case msg == "透明代理引擎已启动":
			if hostIP := kv["host_ip"]; hostIP != "" {
				p.stats.HostIP = hostIP
			}
			if udpMode := kv["udp_mode"]; udpMode != "" {
				p.stats.EffectiveUDPMode = udpMode
			}
			if restored, err := strconv.Atoi(kv["fakeip_restored"]); err == nil {
				p.stats.FakeIPRestored = restored
			}
			p.stats.State = "running"
			snapCopy := p.stats
			res.Kind = EventEngineStarted
			res.Stats = &snapCopy

		case msg == "透明代理引擎已停止，热点流量已恢复系统直连":
			p.stats.State = "stopped"
			p.stats.UplinkRateBps = 0
			p.stats.DownlinkRateBps = 0
			p.stats.UplinkRateText = "0 B/s"
			p.stats.DownlinkRateText = "0 B/s"
			snapCopy := p.stats
			res.Kind = EventEngineStopped
			res.Stats = &snapCopy

		case level == "WARN":
			if strings.Contains(msg, "回退为 drop-quic") {
				p.stats.UDPFallback = true
				p.stats.EffectiveUDPMode = "drop-quic"
			}
			res.Kind = EventWarning
			res.WarningMessage = formatWarnSummary(msg, kv)

		case level == "ERROR":
			res.Kind = EventFatalError
			res.ErrorMessage = formatWarnSummary(msg, kv)
		}
		return res
	}

	// 5. Any other plain stdout line (banner lines, etc.)
	entry := p.appendLocked("INFO", source, line, now)
	return ParsedLine{Entry: entry}
}

func (p *StreamParser) applyStatsMatchLocked(m []string, now time.Time) StatsSnapshot {
	idx := func(name string) string {
		i := reStatsLine.SubexpIndex(name)
		if i < 0 || i >= len(m) {
			return ""
		}
		return m[i]
	}

	p.stats.UpdatedAt = now.Format("15:04:05")
	p.stats.State = idx("state")
	p.stats.Uptime = idx("uptime")
	p.stats.ActiveTCPConns = parseInt64(idx("tcp_act"))
	p.stats.TotalTCPConns = parseInt64(idx("tcp_tot"))
	p.stats.DomainTCPConns = parseInt64(idx("tcp_dom"))
	p.stats.FailedTCPConns = parseInt64(idx("tcp_fail"))
	p.stats.DNSHijacks = parseInt64(idx("dns"))
	p.stats.FakeIPCount = int(parseInt64(idx("pool")))
	p.stats.RecvTCPPackets = parseInt64(idx("recv"))
	p.stats.InjectPackets = parseInt64(idx("inj"))
	p.stats.InjectErrors = parseInt64(idx("inj_err"))
	p.stats.DroppedQUIC = parseInt64(idx("quic"))
	p.stats.DroppedIPv6 = parseInt64(idx("ipv6"))
	p.stats.ChecksumErrors = parseInt64(idx("csum"))
	p.stats.InvalidSegments = parseInt64(idx("inv"))

	udpPart := idx("udp_part")
	if strings.Contains(udpPart, "UDP=drop-quic") {
		p.stats.UDPFallback = true
		p.stats.EffectiveUDPMode = "drop-quic"
	} else if um := reUDPSessions.FindStringSubmatch(udpPart); um != nil {
		p.stats.EffectiveUDPMode = "socks5"
		p.stats.ActiveUDPSessions = parseInt64(um[1])
		p.stats.TotalUDPSessions = parseInt64(um[2])
		p.stats.FailedUDPSessions = parseInt64(um[3])
		p.stats.UDPUplinkPackets = parseInt64(um[4])
		p.stats.UDPDownlinkPackets = parseInt64(um[5])
	}

	upText := strings.TrimSpace(idx("up"))
	dnText := strings.TrimSpace(idx("down"))
	upBytes := ParseByteSize(upText)
	dnBytes := ParseByteSize(dnText)

	p.stats.UplinkBytes = upBytes
	p.stats.DownlinkBytes = dnBytes
	p.stats.UplinkText = upText
	p.stats.DownlinkText = dnText

	if p.hasPrevBytes {
		dt := now.Sub(p.prevSampleAt).Seconds()
		if dt > 0.05 {
			upDelta := upBytes - p.prevUpBytes
			dnDelta := dnBytes - p.prevDnBytes
			if upDelta < 0 {
				upDelta = 0
			}
			if dnDelta < 0 {
				dnDelta = 0
			}
			p.stats.UplinkRateBps = float64(upDelta) / dt
			p.stats.DownlinkRateBps = float64(dnDelta) / dt
			p.stats.UplinkRateText = FormatRate(p.stats.UplinkRateBps)
			p.stats.DownlinkRateText = FormatRate(p.stats.DownlinkRateBps)
		}
	}
	p.hasPrevBytes = true
	p.prevSampleAt = now
	p.prevUpBytes = upBytes
	p.prevDnBytes = dnBytes

	return p.stats
}

func (p *StreamParser) appendLocked(level, source, msg string, now time.Time) LogEntry {
	p.nextSeq++
	entry := LogEntry{
		Seq:       p.nextSeq,
		Timestamp: now.Format("15:04:05"),
		Level:     level,
		Source:    source,
		Message:   msg,
	}
	if level == "WARN" {
		p.warnCount++
	} else if level == "ERROR" {
		p.errorCount++
	}
	if len(p.ring) >= p.capacity {
		copy(p.ring, p.ring[1:])
		p.ring[len(p.ring)-1] = entry
	} else {
		p.ring = append(p.ring, entry)
	}
	return entry
}

func formatWarnSummary(msg string, kv map[string]string) string {
	switch {
	case strings.Contains(msg, "SOCKS5 代理连通性探测失败"):
		if addr := kv["socks5"]; addr != "" {
			return fmt.Sprintf("SOCKS5 代理 (%s) 暂未连通，请确认代理已启动", addr)
		}
		return "SOCKS5 代理暂未连通，请确认代理已启动"
	case strings.Contains(msg, "回退为 drop-quic"):
		return "UDP 转发探测未通过，本次已锁定回退为 drop-quic（变更代理请重启）"
	default:
		if errStr := kv["err"]; errStr != "" {
			return fmt.Sprintf("%s: %s", msg, errStr)
		}
		return msg
	}
}

// ParseByteSize parses strings produced by hotspot-cli formatBytes ("12 B", "1.25 KiB", "18.40 MiB", "1.02 GiB").
func ParseByteSize(s string) int64 {
	fields := strings.Fields(strings.TrimSpace(s))
	if len(fields) != 2 {
		return 0
	}
	val, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || math.IsNaN(val) || val < 0 {
		return 0
	}
	switch fields[1] {
	case "B":
		return int64(math.Round(val))
	case "KiB", "KB":
		return int64(math.Round(val * 1024))
	case "MiB", "MB":
		return int64(math.Round(val * 1024 * 1024))
	case "GiB", "GB":
		return int64(math.Round(val * 1024 * 1024 * 1024))
	default:
		return 0
	}
}

// FormatRate formats bytes per second into compact human-readable throughput.
func FormatRate(bps float64) string {
	if bps < 0 || math.IsNaN(bps) {
		bps = 0
	}
	const (
		kib = 1024.0
		mib = 1024.0 * kib
		gib = 1024.0 * mib
	)
	switch {
	case bps >= gib:
		return fmt.Sprintf("%.2f GiB/s", bps/gib)
	case bps >= mib:
		return fmt.Sprintf("%.2f MiB/s", bps/mib)
	case bps >= kib:
		return fmt.Sprintf("%.1f KiB/s", bps/kib)
	default:
		return fmt.Sprintf("%.0f B/s", bps)
	}
}

// parseLogfmt parses slog.TextHandler lines like:
// time=2026-12-08T15:00:00+08:00 level=INFO msg="透明代理引擎已启动" host_ip=10.0.0.2
func parseLogfmt(line string) (map[string]string, bool) {
	if !strings.Contains(line, "level=") || !strings.Contains(line, "msg=") {
		return nil, false
	}
	out := make(map[string]string, 8)
	i := 0
	n := len(line)
	for i < n {
		for i < n && line[i] == ' ' {
			i++
		}
		if i >= n {
			break
		}
		keyStart := i
		for i < n && line[i] != '=' && line[i] != ' ' {
			i++
		}
		if i >= n || line[i] != '=' {
			return nil, false
		}
		key := line[keyStart:i]
		i++ // skip '='

		var val string
		if i < n && line[i] == '"' {
			start := i
			i++ // skip opening quote
			escaped := false
			for i < n {
				ch := line[i]
				i++
				if escaped {
					escaped = false
					continue
				}
				if ch == '\\' {
					escaped = true
					continue
				}
				if ch == '"' {
					break
				}
			}
			quoted := line[start:i]
			if unq, err := strconv.Unquote(quoted); err == nil {
				val = unq
			} else {
				val = strings.Trim(quoted, `"`)
			}
		} else {
			valStart := i
			for i < n && line[i] != ' ' {
				i++
			}
			val = line[valStart:i]
		}
		out[key] = val
	}
	if out["level"] == "" || out["msg"] == "" {
		return nil, false
	}
	return out, true
}

func parseInt64(s string) int64 {
	v, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return v
}
