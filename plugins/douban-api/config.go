package main

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Mzxya/novaemby-plugins/sdk"
)

const (
	defaultAPIPort = 0

	searchTTL     = 7 * 24 * time.Hour
	detailTTL     = 30 * 24 * time.Hour
	collectionTTL = 12 * time.Hour
	staleTTL      = 180 * 24 * time.Hour

	forbiddenCooldown = 10 * time.Minute
	rateLimitCooldown = 30 * time.Minute
	verifyCooldown    = 6 * time.Hour
)

type settings struct {
	upstreamBase       string
	doubanProxyMode    doubanProvider
	doubanCustomProxy  string
	apiBaseURL         string
	apiPort            int
	requestTimeout     time.Duration
	minRequestInterval time.Duration
	metadataEnabled    bool
	useNovaProxy       bool
}

func settingsFromConfig(c sdk.Config) (settings, error) {
	base := strings.TrimSpace(c.String("upstreamBase"))
	if base == "" {
		base = "https://m.douban.com"
	}
	base = strings.TrimRight(base, "/")
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return settings{}, fmt.Errorf("豆瓣上游地址必须是有效的 http 或 https 地址")
	}
	proxyMode, err := parseDoubanProxyMode(c.String("doubanProxyMode"))
	if err != nil {
		return settings{}, err
	}
	customProxy, err := validateDoubanCustomProxy(c.String("doubanCustomProxy"))
	if err != nil {
		return settings{}, err
	}
	if proxyMode == providerCustom && customProxy == "" {
		return settings{}, fmt.Errorf("选择自定义豆瓣数据代理时必须填写代理地址")
	}

	timeout := cfgInt(c, "requestTimeoutSec", 15)
	if timeout < 3 || timeout > 60 {
		return settings{}, fmt.Errorf("requestTimeoutSec 必须在 3–60 之间")
	}
	interval := cfgInt(c, "minRequestIntervalMs", 300)
	if interval < 0 || interval > 5000 {
		return settings{}, fmt.Errorf("minRequestIntervalMs 必须在 0–5000 之间")
	}
	enabled := true
	if _, ok := c["metadataEnabled"]; ok {
		enabled = c.Bool("metadataEnabled")
	}
	useNovaProxy := false
	if _, ok := c["useNovaProxy"]; ok {
		useNovaProxy = c.Bool("useNovaProxy")
	}
	return settings{
		upstreamBase:       base,
		doubanProxyMode:    proxyMode,
		doubanCustomProxy:  customProxy,
		apiBaseURL:         "",
		apiPort:            defaultAPIPort,
		requestTimeout:     time.Duration(timeout) * time.Second,
		minRequestInterval: time.Duration(interval) * time.Millisecond,
		metadataEnabled:    enabled,
		useNovaProxy:       useNovaProxy,
	}, nil
}

func cfgInt(c sdk.Config, key string, fallback int) int {
	if _, ok := c[key]; !ok {
		return fallback
	}
	return int(c.Int(key))
}
