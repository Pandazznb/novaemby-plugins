package main

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"
)

const (
	cmliussssAliFallbackIP   = "163.181.214.156"
	cmliussssNormalDialLimit = 1500 * time.Millisecond
)

var cmliussssAliHosts = map[string]struct{}{
	"m.douban.cmliussss.com":     {},
	"movie.douban.cmliussss.com": {},
}

type dialContextFunc func(context.Context, string, string) (net.Conn, error)

// cmliussssFallbackDialer only adjusts the dialed IP for CMLiussss' Aliyun CDN
// hosts. The HTTP request URL and TLS ServerName remain unchanged.
type cmliussssFallbackDialer struct {
	dial          dialContextFunc
	normalTimeout time.Duration
	fallbackIP    net.IP
	targetHosts   map[string]struct{}
}

func newCmliussssFallbackDialer(base dialContextFunc) *cmliussssFallbackDialer {
	if base == nil {
		dialer := &net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}
		base = dialer.DialContext
	}
	return &cmliussssFallbackDialer{
		dial:          base,
		normalTimeout: cmliussssNormalDialLimit,
		fallbackIP:    net.ParseIP(cmliussssAliFallbackIP),
		targetHosts:   cmliussssAliHosts,
	}
}

func (d *cmliussssFallbackDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return d.dial(ctx, network, address)
	}
	normalizedHost := normalizeDialHost(host)
	if !d.shouldHandle(network, host, normalizedHost) {
		return d.dial(ctx, network, address)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	normalCtx := ctx
	cancel := func() {}
	if d.normalTimeout > 0 {
		normalCtx, cancel = context.WithTimeout(ctx, d.normalTimeout)
	}
	conn, normalErr := d.dial(normalCtx, network, address)
	cancel()
	if normalErr == nil {
		return conn, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	fallbackConn, fallbackErr := d.dialFallback(ctx, network, port)
	if fallbackErr == nil {
		return fallbackConn, nil
	}
	return nil, fmt.Errorf("CMLiussss 正常节点连接失败: %v；固定节点连接失败: %w", normalErr, fallbackErr)
}

func (d *cmliussssFallbackDialer) shouldHandle(network, rawHost, normalizedHost string) bool {
	if network != "tcp" && network != "tcp4" {
		return false
	}
	if net.ParseIP(rawHost) != nil {
		return false
	}
	_, ok := d.targetHosts[normalizedHost]
	return ok
}

func (d *cmliussssFallbackDialer) dialFallback(ctx context.Context, network, port string) (net.Conn, error) {
	if d.fallbackIP == nil {
		return nil, fmt.Errorf("CMLiussss 固定节点地址无效")
	}
	return d.dial(ctx, network, net.JoinHostPort(d.fallbackIP.String(), port))
}

func normalizeDialHost(host string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
}
