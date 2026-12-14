package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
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
	app *application

	requestMu sync.Mutex
	lastStart time.Time

	inflightMu sync.Mutex
	inflight   map[string]*inflightCall
}

func (c *upstreamClient) fetch(ctx context.Context, target, accept string) (fetchResult, error) {
	cfg, _, _, state, _ := c.app.runtime()
	if until, reason, _ := state.cooldown(); !until.IsZero() {
		return fetchResult{}, &httpError{
			status:     http.StatusServiceUnavailable,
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

	for attempt := 0; attempt < 2; attempt++ {
		state.addCounter(func(s *counters) { s.UpstreamRequests++ })
		result, retry, err := c.fetchOnce(ctx, cfg, target, accept)
		if err == nil {
			state.addCounter(func(s *counters) { s.UpstreamOK++ })
			return result
		}
		if isUpstreamNotFound(err) {
			state.addCounter(func(s *counters) { s.UpstreamNotFound++ })
		} else {
			state.addCounter(func(s *counters) { s.UpstreamFailed++ })
		}
		if retry && attempt == 0 {
			timer := time.NewTimer(2 * time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()
				return fetchResult{err: contextError(ctx)}
			case <-timer.C:
				continue
			}
		}
		if retry {
			reason := fmt.Sprintf("连续 HTTP 403：%s", target)
			c.app.stateBlock(reason, forbiddenCooldown)
			return fetchResult{err: &httpError{
				status:     http.StatusServiceUnavailable,
				message:    "豆瓣上游连续拒绝请求",
				retryAfter: forbiddenCooldown,
			}}
		}
		return fetchResult{err: err}
	}
	return fetchResult{err: newHTTPError(http.StatusBadGateway, "豆瓣上游请求失败")}
}

func isUpstreamNotFound(err error) bool {
	var he *httpError
	return errors.As(err, &he) && he.status == http.StatusNotFound
}

func (c *upstreamClient) fetchOnce(ctx context.Context, cfg settings, target, accept string) (fetchResult, bool, error) {
	reqCtx, cancel := context.WithTimeout(ctx, cfg.requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, target, nil)
	if err != nil {
		return fetchResult{}, false, newHTTPError(http.StatusBadGateway, "豆瓣上游地址无效")
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	req.Header.Set("Referer", "https://m.douban.com/")
	req.Header.Set("User-Agent", "api-client/1 com.douban.frodo/7.22.0")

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
		reason := fmt.Sprintf("验证页 HTTP %d", resp.StatusCode)
		c.app.stateBlock(reason, verifyCooldown)
		return fetchResult{}, false, &httpError{
			status:     http.StatusServiceUnavailable,
			message:    "豆瓣上游要求验证",
			retryAfter: verifyCooldown,
		}
	}
	if resp.StatusCode == http.StatusForbidden {
		return fetchResult{}, true, newHTTPError(http.StatusForbidden, "豆瓣返回 HTTP 403")
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		c.app.stateBlock("HTTP 429 限流", rateLimitCooldown)
		return fetchResult{}, false, &httpError{
			status:     http.StatusServiceUnavailable,
			message:    "豆瓣上游触发限流",
			retryAfter: rateLimitCooldown,
		}
	}
	if resp.StatusCode == http.StatusNotFound {
		return fetchResult{}, false, newHTTPError(http.StatusNotFound, "豆瓣条目不存在")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fetchResult{}, false, newHTTPError(http.StatusBadGateway, fmt.Sprintf("豆瓣上游返回 HTTP %d", resp.StatusCode))
	}
	return fetchResult{
		body:        body,
		contentType: resp.Header.Get("Content-Type"),
		finalURL:    finalURL,
	}, false, nil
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
