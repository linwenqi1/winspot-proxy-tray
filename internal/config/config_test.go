package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestDefaultRequiresExplicitPortToStart(t *testing.T) {
	cfg := Default()
	if cfg.SocksIP != "127.0.0.1" {
		t.Fatalf("expected default SocksIP 127.0.0.1, got %q", cfg.SocksIP)
	}
	if cfg.SocksPort != 0 {
		t.Fatalf("expected default SocksPort 0 (blank on first launch), got %d", cfg.SocksPort)
	}
	if err := cfg.ValidateForSave(); err != nil {
		t.Fatalf("ValidateForSave should allow blank port, got %v", err)
	}
	if err := cfg.ValidateForStart(); err == nil {
		t.Fatalf("ValidateForStart should reject SocksPort=0")
	}
}

func TestBuildCLIArgs(t *testing.T) {
	cfg := Default()
	cfg.SocksPort = 7897
	cfg.UDPMode = UDPModeSOCKS5
	cfg.HostIP = "10.25.182.18"
	cfg.Debug = true

	args, err := cfg.BuildCLIArgs(`C:\Data\fakeip-cache.json`, time.Second)
	if err != nil {
		t.Fatalf("BuildCLIArgs failed: %v", err)
	}

	expectedPairs := [][2]string{
		{"--hotspot-cidr", "192.168.137.0/24"},
		{"--hotspot-gw", "192.168.137.1"},
		{"--socks-ip", "127.0.0.1"},
		{"--socks-port", "7897"},
		{"--dns-mode", "fakeip"},
		{"--fakeip-cidr", "198.19.0.0/16"},
		{"--fakeip-cache", `C:\Data\fakeip-cache.json`},
		{"--fallback-dns", "1.1.1.1:53"},
		{"--dns-ip", "127.0.0.1"},
		{"--dns-port", "1053"},
		{"--udp-mode", "socks5"},
		{"--stats-interval", "1s"},
		{"--host-ip", "10.25.182.18"},
	}

	for _, pair := range expectedPairs {
		idx := slices.Index(args, pair[0])
		if idx < 0 || idx+1 >= len(args) || args[idx+1] != pair[1] {
			t.Fatalf("missing expected flag %s %s in %v", pair[0], pair[1], args)
		}
	}
	if !slices.Contains(args, "--debug") {
		t.Fatalf("expected --debug flag in %v", args)
	}
}

func TestStoreSaveLoadAndClearCache(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)

	cfg, existed, err := store.Load()
	if err != nil || existed {
		t.Fatalf("expected missing config on fresh dir, existed=%v err=%v", existed, err)
	}
	if cfg.SocksPort != 0 {
		t.Fatalf("expected port 0, got %d", cfg.SocksPort)
	}

	cfg.SocksPort = 7897
	cfg.DNSMode = DNSModeUpstream
	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	loaded, existed, err := store.Load()
	if err != nil || !existed {
		t.Fatalf("Load failed: existed=%v err=%v", existed, err)
	}
	if loaded.SocksPort != 7897 || loaded.DNSMode != DNSModeUpstream {
		t.Fatalf("loaded mismatch: %+v", loaded)
	}

	// Cache cleanup test
	cachePath := store.FakeIPCachePath()
	if err := os.WriteFile(cachePath, []byte(`{"entries":[]}`), 0o600); err != nil {
		t.Fatalf("write fake cache: %v", err)
	}
	if err := store.ClearFakeIPCache(); err != nil {
		t.Fatalf("ClearFakeIPCache failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "fakeip-cache.json")); !os.IsNotExist(err) {
		t.Fatalf("expected fakeip-cache.json removed, err=%v", err)
	}
}

func TestValidationRejectsBadRanges(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Config)
	}{
		{"bad socks ip", func(c *Config) { c.SocksIP = "not-an-ip"; c.SocksPort = 7897 }},
		{"gw outside cidr", func(c *Config) { c.SocksPort = 7897; c.HotspotGW = "10.0.0.1" }},
		{"fakeip overlap", func(c *Config) { c.SocksPort = 7897; c.FakeIPCIDR = "192.168.137.0/24" }},
		{"bad dns mode", func(c *Config) { c.SocksPort = 7897; c.DNSMode = "invalid" }},
		{"bad udp mode", func(c *Config) { c.SocksPort = 7897; c.UDPMode = "quic" }},
		{"loopback host ip", func(c *Config) { c.SocksPort = 7897; c.HostIP = "127.0.0.1" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Default()
			tc.mutate(&cfg)
			if err := cfg.ValidateForStart(); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
