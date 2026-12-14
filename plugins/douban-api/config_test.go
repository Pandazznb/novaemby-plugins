package main

import (
	"strings"
	"testing"

	"github.com/Mzxya/novaemby-plugins/sdk"
)

func TestSettingsUseDirectConnectionByDefault(t *testing.T) {
	cfg, err := settingsFromConfig(sdk.Config{
		"upstreamBase": "https://m.douban.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.useNovaProxy {
		t.Fatal("useNovaProxy should default to false")
	}
	if cfg.doubanProxyMode != providerAuto {
		t.Fatalf("doubanProxyMode = %q, want auto", cfg.doubanProxyMode)
	}
}

func TestSettingsValidateDoubanDataProxy(t *testing.T) {
	cfg, err := settingsFromConfig(sdk.Config{
		"doubanProxyMode":   "cmliussss-cdn-ali",
		"doubanCustomProxy": "https://proxy.example/?url={url}",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.doubanProxyMode != providerCmliussssAli {
		t.Fatalf("mode = %q", cfg.doubanProxyMode)
	}
	_, err = settingsFromConfig(sdk.Config{"doubanProxyMode": "custom"})
	if err == nil || !strings.Contains(err.Error(), "必须填写") {
		t.Fatalf("custom without URL error = %v", err)
	}
	_, err = settingsFromConfig(sdk.Config{
		"doubanProxyMode":   "custom",
		"doubanCustomProxy": "file:///tmp/proxy",
	})
	if err == nil {
		t.Fatal("non-http custom proxy should fail")
	}
}

func TestSettingsMapServerProxyToAuto(t *testing.T) {
	cfg, err := settingsFromConfig(sdk.Config{
		"upstreamBase":    "https://m.douban.com",
		"doubanProxyMode": "server",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.doubanProxyMode != providerAuto {
		t.Fatalf("doubanProxyMode = %q, want auto", cfg.doubanProxyMode)
	}
}

func TestSettingsCanFollowNovaProxy(t *testing.T) {
	cfg, err := settingsFromConfig(sdk.Config{
		"upstreamBase": "https://m.douban.com",
		"useNovaProxy": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.useNovaProxy {
		t.Fatal("useNovaProxy should be enabled")
	}
}

func TestSettingsIgnoreLegacyAPIBaseURL(t *testing.T) {
	cfg, err := settingsFromConfig(sdk.Config{
		"upstreamBase": "https://m.douban.com",
		"apiBaseURL":   " http://192.168.10.101:18098/ ",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.apiBaseURL != "" {
		t.Fatalf("apiBaseURL = %q", cfg.apiBaseURL)
	}
}

func TestSettingsUseNovaMainEntryByDefault(t *testing.T) {
	cfg, err := settingsFromConfig(sdk.Config{
		"upstreamBase": "https://m.douban.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.apiPort != defaultAPIPort {
		t.Fatalf("apiPort = %d, want %d", cfg.apiPort, defaultAPIPort)
	}
	if cfg.apiPort != 0 {
		t.Fatal("standalone API port should be disabled by default")
	}
}

func TestSettingsIgnoreLegacyStandaloneAPIPort(t *testing.T) {
	cfg, err := settingsFromConfig(sdk.Config{
		"upstreamBase": "https://m.douban.com",
		"apiPort":      18098,
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.apiPort != 0 {
		t.Fatalf("apiPort = %d, want 0", cfg.apiPort)
	}
}
