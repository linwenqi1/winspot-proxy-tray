package config

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	AppName = "winspot-proxy-tray"

	DNSModeFakeIP   = "fakeip"
	DNSModeUpstream = "upstream"
	DNSModeOff      = "off"

	UDPModeDropQUIC = "drop-quic"
	UDPModeSOCKS5   = "socks5"
)

// Config holds persisted user settings for winspot-proxy-tray.
// Field defaults mirror hotspot-proxy/internal/config, except SocksPort starts at 0
// so first-time users explicitly enter their local SOCKS5 port.
type Config struct {
	SocksIP     string `json:"socks_ip"`
	SocksPort   int    `json:"socks_port"`
	DNSMode     string `json:"dns_mode"`
	UDPMode     string `json:"udp_mode"`
	HotspotCIDR string `json:"hotspot_cidr"`
	HotspotGW   string `json:"hotspot_gw"`
	HostIP      string `json:"host_ip"`
	FakeIPCIDR  string `json:"fakeip_cidr"`
	FallbackDNS string `json:"fallback_dns"`
	DNSIP       string `json:"dns_ip"`
	DNSPort     int    `json:"dns_port"`
	Debug       bool   `json:"debug"`
}

// Default returns the initial configuration used before a user saves config.json.
func Default() Config {
	return Config{
		SocksIP:     "127.0.0.1",
		SocksPort:   0,
		DNSMode:     DNSModeFakeIP,
		UDPMode:     UDPModeDropQUIC,
		HotspotCIDR: "192.168.137.0/24",
		HotspotGW:   "192.168.137.1",
		HostIP:      "",
		FakeIPCIDR:  "198.19.0.0/16",
		FallbackDNS: "1.1.1.1:53",
		DNSIP:       "127.0.0.1",
		DNSPort:     1053,
		Debug:       false,
	}
}

// Normalize trims whitespace and backfills blank defaults for optional advanced fields.
func (c *Config) Normalize() {
	def := Default()
	c.SocksIP = strings.TrimSpace(c.SocksIP)
	if c.SocksIP == "" {
		c.SocksIP = def.SocksIP
	}
	c.DNSMode = strings.ToLower(strings.TrimSpace(c.DNSMode))
	if c.DNSMode == "" {
		c.DNSMode = def.DNSMode
	}
	c.UDPMode = strings.ToLower(strings.TrimSpace(c.UDPMode))
	if c.UDPMode == "" {
		c.UDPMode = def.UDPMode
	}
	c.HotspotCIDR = strings.TrimSpace(c.HotspotCIDR)
	if c.HotspotCIDR == "" {
		c.HotspotCIDR = def.HotspotCIDR
	}
	c.HotspotGW = strings.TrimSpace(c.HotspotGW)
	if c.HotspotGW == "" {
		c.HotspotGW = def.HotspotGW
	}
	c.HostIP = strings.TrimSpace(c.HostIP)
	c.FakeIPCIDR = strings.TrimSpace(c.FakeIPCIDR)
	if c.FakeIPCIDR == "" {
		c.FakeIPCIDR = def.FakeIPCIDR
	}
	c.FallbackDNS = strings.TrimSpace(c.FallbackDNS)
	if c.FallbackDNS == "" {
		c.FallbackDNS = def.FallbackDNS
	}
	c.DNSIP = strings.TrimSpace(c.DNSIP)
	if c.DNSIP == "" {
		c.DNSIP = def.DNSIP
	}
	if c.DNSPort == 0 {
		c.DNSPort = def.DNSPort
	}
}

// ValidateForSave validates configuration fields while allowing SocksPort == 0
// so users can save settings before filling in their proxy port.
func (c *Config) ValidateForSave() error {
	return c.validate(false)
}

// ValidateForStart enforces all constraints required before launching hotspot-cli.exe.
func (c *Config) ValidateForStart() error {
	return c.validate(true)
}

func (c *Config) validate(requirePort bool) error {
	c.Normalize()

	if _, err := parseIPv4(c.SocksIP); err != nil {
		return fmt.Errorf("无效的 SOCKS5 代理 IP (%q): %w", c.SocksIP, err)
	}
	if requirePort {
		if c.SocksPort < 1 || c.SocksPort > 65535 {
			return fmt.Errorf("请先填写有效的 SOCKS5 端口 (1-65535)")
		}
	} else if c.SocksPort < 0 || c.SocksPort > 65535 {
		return fmt.Errorf("无效的 SOCKS5 端口 %d (有效范围 1-65535)", c.SocksPort)
	}

	prefix, err := netip.ParsePrefix(c.HotspotCIDR)
	if err != nil || !prefix.Addr().Is4() {
		return fmt.Errorf("无效的热点网段 %q（示例: 192.168.137.0/24）", c.HotspotCIDR)
	}
	if prefix.Bits() < 8 || prefix.Bits() > 30 {
		return fmt.Errorf("热点网段 %q 掩码长度必须在 /8 到 /30 之间", c.HotspotCIDR)
	}
	masked := prefix.Masked()
	netStart, netEnd := ipv4PrefixBounds(masked)

	gw, err := parseIPv4(c.HotspotGW)
	if err != nil {
		return fmt.Errorf("无效的热点网关 %q: %w", c.HotspotGW, err)
	}
	if !masked.Contains(gw) {
		return fmt.Errorf("热点网关 (%s) 不在热点网段 %s 内", gw, masked)
	}
	if gw == netStart || gw == netEnd {
		return fmt.Errorf("热点网关 (%s) 不能是网络地址或广播地址", gw)
	}

	switch c.DNSMode {
	case DNSModeFakeIP, DNSModeUpstream, DNSModeOff:
	default:
		return fmt.Errorf("不支持的 DNS 模式 %q", c.DNSMode)
	}

	switch c.UDPMode {
	case UDPModeDropQUIC, UDPModeSOCKS5:
	default:
		return fmt.Errorf("不支持的 UDP 模式 %q", c.UDPMode)
	}

	fakePrefix, err := netip.ParsePrefix(c.FakeIPCIDR)
	if err != nil || !fakePrefix.Addr().Is4() {
		return fmt.Errorf("无效的 Fake-IP 网段 %q（示例: 198.19.0.0/16）", c.FakeIPCIDR)
	}
	if fakePrefix.Bits() < 16 || fakePrefix.Bits() > 24 {
		return fmt.Errorf("Fake-IP 网段 %q 掩码长度必须在 /16 到 /24 之间", c.FakeIPCIDR)
	}
	fakeMasked := fakePrefix.Masked()
	if fakeMasked.Overlaps(masked) {
		return fmt.Errorf("Fake-IP 网段 %s 不能与热点网段 %s 重叠", fakeMasked, masked)
	}
	fakeStart, fakeEnd := ipv4PrefixBounds(fakeMasked)
	if fakeEnd.As4()[0] >= 224 || fakeStart.IsLoopback() || fakeStart.IsUnspecified() {
		return fmt.Errorf("Fake-IP 网段 %s 必须位于常规单播 IPv4 地址段内（推荐 198.19.0.0/16）", fakeMasked)
	}

	fbHost, fbPortStr, err := net.SplitHostPort(c.FallbackDNS)
	if err != nil {
		return fmt.Errorf("无效的备用 DNS 地址 %q（应为 ip:port）", c.FallbackDNS)
	}
	if _, err := parseIPv4(fbHost); err != nil {
		return fmt.Errorf("无效的备用 DNS IP %q: %w", fbHost, err)
	}
	fbPort, err := strconv.Atoi(fbPortStr)
	if err != nil || fbPort < 1 || fbPort > 65535 {
		return fmt.Errorf("无效的备用 DNS 端口 %q (有效范围 1-65535)", fbPortStr)
	}

	if _, err := parseIPv4(c.DNSIP); err != nil {
		return fmt.Errorf("无效的上游 DNS IP %q: %w", c.DNSIP, err)
	}
	if c.DNSPort < 1 || c.DNSPort > 65535 {
		return fmt.Errorf("无效的上游 DNS 端口 %d (有效范围 1-65535)", c.DNSPort)
	}

	if c.HostIP != "" {
		hostIP, err := parseIPv4(c.HostIP)
		if err != nil {
			return fmt.Errorf("无效的宿主机出网 IP %q: %w", c.HostIP, err)
		}
		if hostIP.IsLoopback() || hostIP.IsUnspecified() {
			return fmt.Errorf("宿主机出网 IP (%s) 不能为回环地址或全零地址", hostIP)
		}
		c.HostIP = hostIP.String()
	}

	c.HotspotCIDR = masked.String()
	c.HotspotGW = gw.String()
	c.FakeIPCIDR = fakeMasked.String()
	c.FallbackDNS = net.JoinHostPort(fbHost, strconv.Itoa(fbPort))
	return nil
}

// SocksAddr returns "ip:port" when port is set, otherwise an empty string.
func (c Config) SocksAddr() string {
	if c.SocksPort < 1 || c.SocksPort > 65535 {
		return ""
	}
	return net.JoinHostPort(strings.TrimSpace(c.SocksIP), strconv.Itoa(c.SocksPort))
}

// BuildCLIArgs builds the command-line flags passed to hotspot-cli.exe.
func (c Config) BuildCLIArgs(fakeIPCachePath string, statsInterval time.Duration) ([]string, error) {
	cfg := c
	if err := cfg.ValidateForStart(); err != nil {
		return nil, err
	}
	if statsInterval <= 0 {
		statsInterval = time.Second
	}

	args := []string{
		"--hotspot-cidr", cfg.HotspotCIDR,
		"--hotspot-gw", cfg.HotspotGW,
		"--socks-ip", cfg.SocksIP,
		"--socks-port", strconv.Itoa(cfg.SocksPort),
		"--dns-mode", cfg.DNSMode,
		"--fakeip-cidr", cfg.FakeIPCIDR,
		"--fakeip-cache", fakeIPCachePath,
		"--fallback-dns", cfg.FallbackDNS,
		"--dns-ip", cfg.DNSIP,
		"--dns-port", strconv.Itoa(cfg.DNSPort),
		"--udp-mode", cfg.UDPMode,
		"--stats-interval", statsInterval.String(),
	}
	if cfg.HostIP != "" {
		args = append(args, "--host-ip", cfg.HostIP)
	}
	if cfg.Debug {
		args = append(args, "--debug")
	}
	return args, nil
}

// ProbeSocks checks whether a local SOCKS5 proxy accepts TCP connections.
func ProbeSocks(ip string, port int, timeout time.Duration) error {
	ip = strings.TrimSpace(ip)
	if _, err := parseIPv4(ip); err != nil {
		return fmt.Errorf("无效的 SOCKS5 IP (%q): %w", ip, err)
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("请先填写有效的 SOCKS5 端口 (1-65535)")
	}
	if timeout <= 0 {
		timeout = time.Second
	}
	addr := net.JoinHostPort(ip, strconv.Itoa(port))
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return fmt.Errorf("无法连接 %s（请确认 SOCKS5 代理已启动且端口一致）: %w", addr, err)
	}
	_ = conn.Close()
	return nil
}

// Store persists tray app configuration and runtime files under a dedicated data directory.
type Store struct {
	dataDir string
}

// NewStore creates a Store backed by dataDir. If empty, ResolveDataDir() is used.
func NewStore(dataDir string) *Store {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = ResolveDataDir()
	}
	return &Store{dataDir: dataDir}
}

// ResolveDataDir returns <exeDir>/data when a sibling "portable" file exists;
// otherwise %APPDATA%/winspot-proxy-tray (falling back to os.UserConfigDir or cwd).
func ResolveDataDir() string {
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		if _, statErr := os.Stat(filepath.Join(exeDir, "portable")); statErr == nil {
			return filepath.Join(exeDir, "data")
		}
	}
	if appData := strings.TrimSpace(os.Getenv("APPDATA")); appData != "" {
		return filepath.Join(appData, AppName)
	}
	if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
		return filepath.Join(cfgDir, AppName)
	}
	return filepath.Join(".", "data")
}

// ResolveWebView2DataDir returns a per-user writable folder for Edge WebView2 user data.
func ResolveWebView2DataDir() string {
	if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
		return filepath.Join(localAppData, AppName, "WebView2")
	}
	return filepath.Join(ResolveDataDir(), "WebView2")
}

func (s *Store) DataDir() string         { return s.dataDir }
func (s *Store) ConfigPath() string      { return filepath.Join(s.dataDir, "config.json") }
func (s *Store) FakeIPCachePath() string { return filepath.Join(s.dataDir, "fakeip-cache.json") }

// Load reads config.json if present; returns (Default(), false, nil) when missing.
func (s *Store) Load() (Config, bool, error) {
	cfg := Default()
	raw, err := os.ReadFile(s.ConfigPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, false, nil
		}
		return cfg, false, fmt.Errorf("读取配置文件失败: %w", err)
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return Default(), true, fmt.Errorf("解析配置文件失败: %w", err)
	}
	cfg.Normalize()
	return cfg, true, nil
}

// Save validates and atomically writes config.json.
func (s *Store) Save(cfg Config) error {
	if err := cfg.ValidateForSave(); err != nil {
		return err
	}
	if err := os.MkdirAll(s.dataDir, 0o755); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}
	payload, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化配置失败: %w", err)
	}
	payload = append(payload, '\n')

	target := s.ConfigPath()
	tmp := fmt.Sprintf("%s.tmp.%d", target, time.Now().UnixNano())
	if err := os.WriteFile(tmp, payload, 0o600); err != nil {
		return fmt.Errorf("写入临时配置失败: %w", err)
	}
	if err := os.Rename(tmp, target); err != nil {
		// On Windows, os.Rename may fail if target exists on some filesystems; replace safely.
		_ = os.Remove(target)
		if retryErr := os.Rename(tmp, target); retryErr != nil {
			_ = os.Remove(tmp)
			return fmt.Errorf("保存配置文件失败: %w", retryErr)
		}
	}
	return nil
}

// ClearFakeIPCache deletes the persisted Fake-IP cache file if present.
func (s *Store) ClearFakeIPCache() error {
	err := os.Remove(s.FakeIPCachePath())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("清空 Fake-IP 缓存失败: %w", err)
	}
	return nil
}

func parseIPv4(raw string) (netip.Addr, error) {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return netip.Addr{}, err
	}
	if !addr.Is4() {
		return netip.Addr{}, fmt.Errorf("仅支持 IPv4 地址")
	}
	return addr, nil
}

func ipv4PrefixBounds(p netip.Prefix) (netip.Addr, netip.Addr) {
	masked := p.Masked()
	startBytes := masked.Addr().As4()
	startU32 := binary.BigEndian.Uint32(startBytes[:])
	hostMask := uint32(0xffffffff) >> uint(masked.Bits())
	endU32 := startU32 | hostMask

	var endBytes [4]byte
	binary.BigEndian.PutUint32(endBytes[:], endU32)
	return netip.AddrFrom4(startBytes), netip.AddrFrom4(endBytes)
}
