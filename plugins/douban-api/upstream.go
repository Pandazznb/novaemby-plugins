package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const maxUpstreamBody = 12 << 20

var verificationPattern = regexp.MustCompile(`检测到有异常请求|请输入验证码|访问豆瓣的请求存在异常`)

type httpError struct {
	status     int
	message    string
	retryAfter time.Duration
}

func (e *httpError) Error() string { return e.message }

func newHTTPError(status int, message string) *httpError {
	return &httpError{status: status, message: message}
}

type fetchResult struct {
	body        []byte
	contentType string
	finalURL    string
	err         error
}

type inflightCall struct {
	done   chan struct{}
	result fetchResult
}

type upstreamClient struct {
	app       *application
	providers *doubanProxyState

	requestMu sync.Mutex
	lastStart time.Time

	inflightMu sync.Mutex
	inflight   map[string]*inflightCall
}

func (c *upstreamClient) fetch(ctx context.Context, target, accept string) (fetchResult, error) {
	cfg, _, _, state, _ := c.app.runtime()
	// 自定义上游通常已是兼容反代，不应再改写它的主机名。
	if cfg.doubanProxyMode == providerAuto && !isDoubanSource(cfg.upstreamBase) {
		cfg.doubanProxyMode = providerDirect
	}
	if until, reason, _ := state.cooldown(); !until.IsZero() {
		return fetchResult{}, &httpError{
			status:     http.StatusTooManyRequests,
			message:    "豆瓣上游正在冷却：" + reason,
			retryAfter: time.Until(until),
		}
	}

	key := sha256.Sum256([]byte(target + "|" + accept))
	keyText := hex.EncodeToString(key[:])
	c.inflightMu.Lock()
	if c.inflight == nil {
		c.inflight = map[string]*inflightCall{}
	}
	if existing := c.inflight[keyText]; existing != nil {
		c.inflightMu.Unlock()
		select {
		case <-ctx.Done():
			return fetchResult{}, ctx.Err()
		case <-existing.done:
			return existing.result, existing.result.err
		}
	}
	call := &inflightCall{done: make(chan struct{})}
	c.inflight[keyText] = call
	c.inflightMu.Unlock()

	call.result = c.fetchOwner(ctx, cfg, state, target, accept)
	c.inflightMu.Lock()
	delete(c.inflight, keyText)
	close(call.done)
	c.inflightMu.Unlock()
	return call.result, call.result.err
}

func (c *upstreamClient) fetchOwner(ctx context.Context, cfg settings, state *stateStore, target, accept string) fetchResult {
	c.requestMu.Lock()
	defer c.requestMu.Unlock()

	if wait := time.Until(c.lastStart.Add(cfg.minRequestInterval)); wait > 0 {
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return fetchResult{err: contextError(ctx)}
		case <-timer.C:
		}
	}
	c.lastStart = time.Now()

	providers := c.providerPlan(cfg)
	if strings.EqualFold(accept, "text/html") {
		providers = []doubanProvider{providerDirect}
	}
	needsJSON := strings.Contains(strings.ToLower(accept), "application/json")
	var lastErr error
	for index, provider := range providers {
		hasFallback := index < len(providers)-1
		providerCtx, cancel := c.providerContext(ctx, cfg, provider, hasFallback)
		result, err := c.fetchProvider(providerCtx, cfg, state, provider, target, accept, needsJSON)
		cancel()
		if err == nil {
			c.recordProviderSuccess(provider, result.duration)
			return result.fetchResult
		}
		lastErr = err
		if isUpstreamNotFound(err) {
			return fetchResult{err: err}
		}
		c.recordProviderFailure(provider, providerFailureReason(err))
		if !shouldSwitchProvider(err) {
			return fetchResult{err: err}
		}
	}
	if lastErr == nil {
		lastErr = newHTTPError(http.StatusBadGateway, "豆瓣上游请求失败")
	}
	if isProviderVerificationError(lastErr) {
		c.app.stateBlock("所有数据代理节点均返回验证页", verifyCooldown)
	} else if isProviderRateLimitError(lastErr) {
		c.app.stateBlock("所有数据代理节点均触发 HTTP 429", rateLimitCooldown)
	} else if isProviderForbiddenError(lastErr) {
		c.app.stateBlock("所有数据代理节点均返回 HTTP 403", forbiddenCooldown)
	}
	return fetchResult{err: lastErr}
}

type providerFetchResult struct {
	fetchResult
	duration time.Duration
}

func (c *upstreamClient) fetchProvider(
	ctx context.Context,
	cfg settings,
	state *stateStore,
	provider doubanProvider,
	target string,
	accept string,
	needsJSON bool,
) (providerFetchResult, error) {
	proxyTarget, err := resolveDoubanProviderURL(target, provider, cfg.doubanCustomProxy)
	if err != nil {
		return providerFetchResult{}, newHTTPError(http.StatusBadGateway, err.Error())
	}
	result, retry, err := c.fetchOnceProvider(ctx, cfg, state, provider, proxyTarget, accept, needsJSON)
	if provider != providerDirect || err == nil || !retry {
		return result, err
	}

	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return providerFetchResult{duration: result.duration}, contextError(ctx)
	case <-timer.C:
	}
	timer.Stop()
	retryResult, _, retryErr := c.fetchOnceProvider(ctx, cfg, state, provider, proxyTarget, accept, needsJSON)
	retryResult.duration += result.duration
	if retryErr != nil && isProviderForbiddenError(retryErr) {
		c.app.stateBlock("连续 HTTP 403", forbiddenCooldown)
		return retryResult, &httpError{
			status:     http.StatusTooManyRequests,
			message:    "豆瓣上游连续拒绝请求",
			retryAfter: forbiddenCooldown,
		}
	}
	return retryResult, retryErr
}

func (c *upstreamClient) fetchOnceProvider(
	ctx context.Context,
	cfg settings,
	state *stateStore,
	provider doubanProvider,
	target string,
	accept string,
	needsJSON bool,
) (providerFetchResult, bool, error) {
	state.addCounter(func(s *counters) { s.UpstreamRequests++ })
	started := time.Now()
	result, retry, err := c.fetchOnce(ctx, cfg, target, accept, needsJSON)
	duration := time.Since(started)
	if err == nil {
		state.addCounter(func(s *counters) { s.UpstreamOK++ })
	} else if isUpstreamNotFound(err) {
		state.addCounter(func(s *counters) { s.UpstreamNotFound++ })
	} else {
		state.addCounter(func(s *counters) { s.UpstreamFailed++ })
	}
	if provider == providerDirect && isProviderRateLimitError(err) {
		c.app.stateBlock("HTTP 429 限流", rateLimitCooldown)
	}
	return providerFetchResult{fetchResult: result, duration: duration}, retry, err
}

func (c *upstreamClient) providerPlan(cfg settings) []doubanProvider {
	if cfg.doubanProxyMode == "" {
		cfg.doubanProxyMode = providerAuto
	}
	if c.providers == nil {
		return []doubanProvider{providerDirect}
	}
	return c.providers.plan(cfg, time.Now())
}

// providerContext 给“后面还有后备节点”的 CDN 节点加一个较短的快速失败上限：
// 某个 CDN 卡住时不再干等到全局请求超时，而是切到下一个节点。最后一个节点
// （或用户显式单选、没有后备时）仍使用完整的请求超时，避免误杀本来能成功的慢请求。
func (c *upstreamClient) providerContext(ctx context.Context, cfg settings, provider doubanProvider, hasFallback bool) (context.Context, context.CancelFunc) {
	if !hasFallback || !isCDNProvider(provider) {
		return context.WithCancel(ctx)
	}
	limit := cfg.requestTimeout
	if limit > providerFallbackTimeout {
		limit = providerFallbackTimeout
	}
	return context.WithTimeout(ctx, limit)
}

func isCDNProvider(provider doubanProvider) bool {
	return provider == providerCmliussssAli || provider == providerCmliussssTencent
}

func (c *upstreamClient) recordProviderSuccess(provider doubanProvider, duration time.Duration) {
	if c.providers != nil {
		c.providers.recordSuccess(provider, duration)
	}
}

func (c *upstreamClient) recordProviderFailure(provider doubanProvider, reason string) {
	if c.providers != nil {
		c.providers.recordFailure(provider, reason)
	}
}

func providerFailureReason(err error) string {
	var he *httpError
	if errors.As(err, &he) {
		return he.message
	}
	if err == nil {
		return "未知错误"
	}
	return err.Error()
}

func shouldSwitchProvider(err error) bool {
	if err == nil || isUpstreamNotFound(err) || errors.Is(err, context.Canceled) {
		return false
	}
	var he *httpError
	if errors.As(err, &he) {
		return he.status == http.StatusForbidden ||
			he.status == http.StatusTooManyRequests ||
			he.status == http.StatusBadGateway ||
			he.status == http.StatusGatewayTimeout
	}
	return true
}

func isProviderForbiddenError(err error) bool {
	var he *httpError
	return errors.As(err, &he) && he.status == http.StatusForbidden
}

func isProviderRateLimitError(err error) bool {
	var he *httpError
	return errors.As(err, &he) && strings.Contains(he.message, "429")
}

func isProviderVerificationError(err error) bool {
	var he *httpError
	return errors.As(err, &he) && strings.Contains(he.message, "验证")
}

func isDoubanSource(base string) bool {
	u, err := url.Parse(base)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "douban.com" || strings.HasSuffix(host, ".douban.com")
}

func isUpstreamNotFound(err error) bool {
	var he *httpError
	return errors.As(err, &he) && he.status == http.StatusNotFound
}

func (c *upstreamClient) fetchOnce(ctx context.Context, cfg settings, target, accept string, needsJSON bool) (fetchResult, bool, error) {
	reqCtx, cancel := context.WithTimeout(ctx, cfg.requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, target, nil)
	if err != nil {
		return fetchResult{}, false, newHTTPError(http.StatusBadGateway, "豆瓣上游地址无效")
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	req.Header.Set("Referer", "https://movie.douban.com/")
	req.Header.Set("Origin", "https://movie.douban.com")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/121.0.0.0 Safari/537.36")

	_, client, _, _, _ := c.app.runtime()
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(reqCtx.Err(), context.DeadlineExceeded) {
			return fetchResult{}, false, newHTTPError(http.StatusGatewayTimeout, "豆瓣上游请求超时")
		}
		return fetchResult{}, false, newHTTPError(http.StatusBadGateway, "连接豆瓣上游失败")
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxUpstreamBody+1))
	if err != nil {
		return fetchResult{}, false, newHTTPError(http.StatusBadGateway, "读取豆瓣上游响应失败")
	}
	if len(body) > maxUpstreamBody {
		return fetchResult{}, false, newHTTPError(http.StatusBadGateway, "豆瓣上游响应过大")
	}
	finalURL := target
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	text := string(body)
	verification := strings.Contains(finalURL, "sec.douban.com") ||
		strings.Contains(finalURL, "accounts.douban.com/passport/login") ||
		verificationPattern.MatchString(text)
	if verification {
		return fetchResult{}, false, &httpError{
			status:     http.StatusTooManyRequests,
			message:    fmt.Sprintf("豆瓣上游要求验证（HTTP %d）", resp.StatusCode),
			retryAfter: verifyCooldown,
		}
	}
	if resp.StatusCode == http.StatusForbidden {
		return fetchResult{}, true, newHTTPError(http.StatusForbidden, "豆瓣返回 HTTP 403")
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return fetchResult{}, false, &httpError{
			status:     http.StatusTooManyRequests,
			message:    "豆瓣上游触发 HTTP 429 限流",
			retryAfter: rateLimitCooldown,
		}
	}
	if resp.StatusCode == http.StatusNotFound {
		return fetchResult{}, false, newHTTPError(http.StatusNotFound, "豆瓣条目不存在")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fetchResult{}, false, newHTTPError(http.StatusBadGateway, fmt.Sprintf("豆瓣上游返回 HTTP %d", resp.StatusCode))
	}
	if needsJSON {
		contentType := strings.ToLower(resp.Header.Get("Content-Type"))
		if strings.Contains(contentType, "text/html") || looksLikeHTML(body) {
			return fetchResult{}, false, newHTTPError(http.StatusBadGateway, "豆瓣代理节点返回了非 JSON 页面")
		}
		if _, err := parseJSONBody(body); err != nil {
			return fetchResult{}, false, newHTTPError(http.StatusBadGateway, "豆瓣代理节点返回了无效 JSON")
		}
	}
	return fetchResult{
		body:        body,
		contentType: resp.Header.Get("Content-Type"),
		finalURL:    finalURL,
	}, false, nil
}

func looksLikeHTML(body []byte) bool {
	sample := strings.ToLower(string(body))
	if len(sample) > 512 {
		sample = sample[:512]
	}
	sample = strings.TrimSpace(sample)
	return strings.HasPrefix(sample, "<!doctype") ||
		strings.HasPrefix(sample, "<html") ||
		strings.Contains(sample, "<title>")
}

func (a *application) stateBlock(reason string, duration time.Duration) {
	_, _, _, state, _ := a.runtime()
	if state == nil {
		return
	}
	if strings.Contains(reason, "403") {
		duration = forbiddenCooldown
	}
	state.block(reason, duration)
}

func contextError(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return newHTTPError(http.StatusGatewayTimeout, "请求超时")
	}
	return ctx.Err()
}
