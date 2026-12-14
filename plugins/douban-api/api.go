package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Mzxya/novaemby-plugins/sdk"
)

const maxImageSize = 20 << 20

func (a *application) routes() map[string]sdk.HandlerFunc {
	return map[string]sdk.HandlerFunc{
		"GET /api/douban-api/health":         a.wrap(a.handleHealth),
		"GET /j/subject_suggest":             a.wrap(a.handleSuggest),
		"GET /rexxar/api/v2/search/subjects": a.wrap(a.handleSearchSubjects),
		"GET /rexxar/api/v2/movie/imdb/{imdbId}": a.wrap(func(r *sdk.Request) *sdk.Response {
			return a.handleIMDb(r, r.Params["imdbId"])
		}),
		"GET /api/v2/movie/imdb/{imdbId}": a.wrap(func(r *sdk.Request) *sdk.Response {
			return a.handleIMDb(r, r.Params["imdbId"])
		}),
		"GET /rexxar/api/v2/movie/{id}": a.wrap(func(r *sdk.Request) *sdk.Response {
			return a.handleDetail(r, r.Params["id"], "movie")
		}),
		"GET /rexxar/api/v2/tv/{id}": a.wrap(func(r *sdk.Request) *sdk.Response {
			return a.handleDetail(r, r.Params["id"], "tv")
		}),
		"GET /api/v2/movie/{id}": a.wrap(func(r *sdk.Request) *sdk.Response {
			return a.handleDetail(r, r.Params["id"], "movie")
		}),
		"GET /api/v2/tv/{id}": a.wrap(func(r *sdk.Request) *sdk.Response {
			return a.handleDetail(r, r.Params["id"], "tv")
		}),
		"GET /subject/{id}": a.wrap(a.handleSubject),
		"GET /rexxar/api/v2/subject_collection/{name}/items": a.wrap(func(r *sdk.Request) *sdk.Response {
			return a.handleCollection(r, r.Params["name"])
		}),
		"GET /subject_collection/{name}/items": a.wrap(func(r *sdk.Request) *sdk.Response {
			return a.handleCollection(r, r.Params["name"])
		}),
		"GET /image-proxy":                 a.wrap(a.handleImageProxy),
		"GET /api/douban-api/page":         a.wrap(a.handlePage),
		"GET /api/douban-api/status":       a.wrap(a.handleStatus),
		"GET /api/douban-api/proxy/test":   a.wrap(a.handleProxyTest),
		"GET /api/douban-api/logs":         a.wrap(a.handleLogs),
		"POST /api/douban-api/logs/clear":  a.wrap(a.handleClearLogs),
		"POST /api/douban-api/unban":       a.wrap(a.handleUnban),
		"POST /api/douban-api/cache/clear": a.wrap(a.handleClearCache),
	}
}

func (a *application) handleHealth(_ *sdk.Request) *sdk.Response {
	_, _, cache, state, _ := a.runtime()
	snapshot := state.snapshot()
	blockedUntil := any(nil)
	blockReason := ""
	if snapshot.BlockedUntil > time.Now().UnixMilli() {
		blockedUntil = time.UnixMilli(snapshot.BlockedUntil).UTC().Format(time.RFC3339)
		blockReason = snapshot.BlockReason
	}
	return sdk.JSON(http.StatusOK, map[string]any{
		"ok":           true,
		"cacheEntries": cache.size(),
		"blockedUntil": blockedUntil,
		"blockReason":  blockReason,
	})
}

func (a *application) handleSuggest(r *sdk.Request) *sdk.Response {
	result, err := a.getSearch(r.Context, r.Query)
	if err != nil {
		return responseForError(err)
	}
	payload, err := parseJSONBody([]byte(result.entry.Body))
	if err != nil {
		return responseForError(err)
	}
	resp := sdk.JSON(http.StatusOK, toSuggestArray(payload))
	resp.Header.Set("Cache-Control", "public, max-age=3600")
	resp.Header.Set("X-Douban-Cache", result.state)
	return resp
}

func (a *application) handleSearchSubjects(r *sdk.Request) *sdk.Response {
	result, err := a.getSearch(r.Context, r.Query)
	if err != nil {
		return responseForError(err)
	}
	resp := sdk.Bytes(http.StatusOK, "application/json; charset=utf-8", []byte(result.entry.Body))
	resp.Header.Set("Cache-Control", "public, max-age=3600")
	resp.Header.Set("X-Douban-Cache", result.state)
	return resp
}

func (a *application) handleDetail(r *sdk.Request, id, kind string) *sdk.Response {
	result, err := a.getDetail(r.Context, id, kind)
	if err != nil {
		return responseForError(err)
	}
	return cachedJSONResponse(result)
}

func (a *application) handleIMDb(r *sdk.Request, imdbID string) *sdk.Response {
	result, err := a.getIMDbDetail(r.Context, imdbID)
	if err != nil {
		return responseForError(err)
	}
	return cachedJSONResponse(result)
}

func (a *application) handleSubject(r *sdk.Request) *sdk.Response {
	id := r.Params["id"]
	result, err := a.getDetail(r.Context, id, "")
	if err != nil {
		return responseForError(err)
	}
	payload, err := parseJSONBody([]byte(result.entry.Body))
	if err != nil {
		return responseForError(err)
	}
	obj, ok := payload.(map[string]any)
	if !ok {
		return responseForError(fmt.Errorf("豆瓣详情接口返回格式异常"))
	}
	body := renderDetailHTML(obj, id)
	resp := sdk.Bytes(http.StatusOK, "text/html; charset=utf-8", []byte(body))
	resp.Header.Set("Cache-Control", "public, max-age=3600")
	resp.Header.Set("X-Douban-Cache", result.state)
	return resp
}

func (a *application) handleCollection(r *sdk.Request, name string) *sdk.Response {
	result, err := a.getCollection(r.Context, name, r.Query)
	if err != nil {
		return responseForError(err)
	}
	contentType := result.entry.ContentType
	if contentType == "" {
		contentType = "application/json; charset=utf-8"
	}
	resp := sdk.Bytes(http.StatusOK, contentType, []byte(result.entry.Body))
	resp.Header.Set("Cache-Control", "public, max-age=1800")
	resp.Header.Set("X-Douban-Cache", result.state)
	return resp
}

func (a *application) handleImageProxy(r *sdk.Request) *sdk.Response {
	target := strings.TrimSpace(r.Query.Get("url"))
	if target == "" {
		return responseForError(newHTTPError(http.StatusBadRequest, "缺少 url 参数"))
	}
	if !isAllowedImageURL(target) {
		return responseForError(newHTTPError(http.StatusBadRequest, "只允许代理豆瓣图片域名"))
	}
	cfg, client, _, _, _ := a.runtime()
	ctx, cancel := context.WithTimeout(r.Context, cfg.requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return responseForError(newHTTPError(http.StatusBadRequest, "图片地址无效"))
	}
	req.Header.Set("Accept", "image/avif,image/webp,image/apng,image/*,*/*;q=0.8")
	req.Header.Set("Referer", "https://m.douban.com/")
	req.Header.Set("User-Agent", "api-client/1 com.douban.frodo/7.22.0")

	imageClient := *client
	imageClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		if !isAllowedImageURL(req.URL.String()) {
			return errors.New("redirected to a non-Douban host")
		}
		return nil
	}
	resp, err := imageClient.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return responseForError(newHTTPError(http.StatusGatewayTimeout, "图片请求超时"))
		}
		return responseForError(newHTTPError(http.StatusBadGateway, "获取图片失败"))
	}
	defer resp.Body.Close()
	if resp.Request != nil && resp.Request.URL != nil && !isAllowedImageURL(resp.Request.URL.String()) {
		return responseForError(newHTTPError(http.StatusBadGateway, "图片跳转到了非豆瓣域名"))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return responseForError(newHTTPError(http.StatusBadGateway, fmt.Sprintf("图片上游返回 HTTP %d", resp.StatusCode)))
	}
	contentType := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(strings.ToLower(contentType), "image/") {
		return responseForError(newHTTPError(http.StatusBadGateway, "上游返回的内容不是图片"))
	}
	if resp.ContentLength > maxImageSize {
		return responseForError(newHTTPError(http.StatusBadGateway, "图片超过 20MB"))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxImageSize+1))
	if err != nil {
		return responseForError(newHTTPError(http.StatusBadGateway, "读取图片失败"))
	}
	if len(body) > maxImageSize {
		return responseForError(newHTTPError(http.StatusBadGateway, "图片超过 20MB"))
	}
	out := sdk.Bytes(http.StatusOK, contentType, body)
	out.Header.Set("Cache-Control", "public, max-age=86400")
	return out
}

func (a *application) handleStatus(_ *sdk.Request) *sdk.Response {
	cfg, _, cache, state, _ := a.runtime()
	snapshot := state.snapshot()
	logTotal, logCapacity, logWarnings := 0, recentRequestLimit, uint64(0)
	if state.requestLog != nil {
		logTotal, logCapacity, logWarnings = state.requestLog.status()
	}
	apiPort, apiListening, apiListenError := a.apiState()
	if apiPort == 0 {
		apiPort = cfg.apiPort
	}
	now := time.Now()
	active := snapshot.BlockedUntil > now.UnixMilli()
	cooldown := map[string]any{
		"active":           active,
		"reason":           "",
		"blockCount":       snapshot.BlockCount,
		"blockedUntil":     nil,
		"remainingSeconds": 0,
	}
	if active {
		until := time.UnixMilli(snapshot.BlockedUntil)
		cooldown["reason"] = snapshot.BlockReason
		cooldown["blockedUntil"] = until.UTC().Format(time.RFC3339)
		cooldown["remainingSeconds"] = max(0, int(time.Until(until).Seconds()))
	}
	return sdk.JSON(http.StatusOK, map[string]any{
		"ok":                 true,
		"pluginVersion":      pluginVersion,
		"upstreamBase":       cfg.upstreamBase,
		"apiBaseURL":         cfg.apiBaseURL,
		"apiPort":            apiPort,
		"apiListening":       apiListening,
		"apiListenError":     apiListenError,
		"defaultAPIPort":     defaultAPIPort,
		"metadataEnabled":    cfg.metadataEnabled,
		"useNovaProxy":       cfg.useNovaProxy,
		"doubanProxyMode":    string(cfg.doubanProxyMode),
		"doubanProxy":        a.proxySnapshot(cfg),
		"cooldown":           cooldown,
		"cacheEntries":       cache.size(),
		"counters":           snapshot.Counters,
		"recentRequests":     state.recentRequests(recentRequestLimit),
		"requestLogTotal":    logTotal,
		"requestLogCapacity": logCapacity,
		"requestLogWarnings": logWarnings,
	})
}

func (a *application) proxySnapshot(cfg settings) map[string]any {
	_, _, _, _, upstream := a.runtime()
	if upstream == nil {
		return (&doubanProxyState{}).snapshot(cfg)
	}
	return upstream.providers.snapshot(cfg)
}

func (a *application) handleProxyTest(r *sdk.Request) *sdk.Response {
	cfg, _, _, state, upstream := a.runtime()
	if upstream == nil {
		return responseForError(newHTTPError(http.StatusServiceUnavailable, "豆瓣数据代理尚未初始化"))
	}
	if cfg.doubanProxyMode == "" {
		cfg.doubanProxyMode = providerAuto
	}
	doubanSource := isDoubanSource(cfg.upstreamBase)
	if cfg.doubanProxyMode == providerAuto && !doubanSource {
		cfg.doubanProxyMode = providerDirect
	}
	target, err := buildDoubanProbeURL(cfg.upstreamBase)
	if err != nil {
		return responseForError(err)
	}
	ctx := context.Background()
	if r != nil && r.Context != nil {
		ctx = r.Context
	}
	attemptCfg := cfg
	attemptCfg.requestTimeout = min(cfg.requestTimeout, proxyProbeTimeout)
	providers := []doubanProvider{providerDirect}
	if upstream.providers != nil {
		if doubanSource {
			providers = upstream.providers.detectionPlan(cfg)
		} else if cfg.doubanProxyMode != providerAuto && cfg.doubanProxyMode != providerDirect {
			// 非豆瓣源站不会经过豆瓣 CDN 主机改写，只检测当前显式选择的代理。
			providers = []doubanProvider{cfg.doubanProxyMode}
		}
	}
	attempts := make([]doubanProviderAttempt, len(providers))
	var wg sync.WaitGroup
	for i, provider := range providers {
		wg.Add(1)
		go func(index int, provider doubanProvider) {
			defer wg.Done()
			attempt := doubanProviderAttempt{
				Provider: provider, ProviderName: providerLabel(provider),
			}
			proxyTarget, err := resolveDoubanProviderURL(target, provider, attemptCfg.doubanCustomProxy)
			if err != nil {
				attempt.Reason = err.Error()
				attempts[index] = attempt
				return
			}
			started := time.Now()
			state.addCounter(func(s *counters) { s.UpstreamRequests++ })
			_, _, err = upstream.fetchOnce(ctx, attemptCfg, proxyTarget, "application/json, text/plain, text/html, */*", true)
			duration := time.Since(started)
			attempt.OK = err == nil
			attempt.DurationMs = duration.Milliseconds()
			if err != nil {
				state.addCounter(func(s *counters) { s.UpstreamFailed++ })
				upstream.recordProviderFailure(provider, providerFailureReason(err))
				attempt.Reason = providerFailureReason(err)
				var he *httpError
				if errors.As(err, &he) {
					attempt.Status = he.status
				}
				attempts[index] = attempt
				return
			}
			state.addCounter(func(s *counters) { s.UpstreamOK++ })
			upstream.recordProviderSuccess(provider, duration)
			attempt.Status = http.StatusOK
			attempts[index] = attempt
		}(i, provider)
	}
	wg.Wait()

	fastestIndex := -1
	successCount := 0
	rateLimited := false
	for i, attempt := range attempts {
		if attempt.Status == http.StatusTooManyRequests {
			rateLimited = true
		}
		if !attempt.OK {
			continue
		}
		successCount++
		if fastestIndex < 0 || attempt.DurationMs < attempts[fastestIndex].DurationMs {
			fastestIndex = i
		}
	}
	if fastestIndex >= 0 {
		fastest := attempts[fastestIndex]
		return sdk.JSON(http.StatusOK, map[string]any{
			"ok":           true,
			"provider":     string(fastest.Provider),
			"providerName": fastest.ProviderName,
			"durationMs":   fastest.DurationMs,
			"attempts":     attempts,
			"successCount": successCount,
			"failureCount": len(attempts) - successCount,
		})
	}
	responseStatus := http.StatusBadGateway
	if rateLimited {
		responseStatus = http.StatusTooManyRequests
	}
	return sdk.JSON(responseStatus, map[string]any{
		"ok":           false,
		"error":        "所有候选豆瓣数据代理节点均不可用",
		"attempts":     attempts,
		"successCount": 0,
		"failureCount": len(attempts),
	})
}

func (a *application) handleLogs(r *sdk.Request) *sdk.Response {
	_, _, _, state, _ := a.runtime()
	offset, err := strconv.Atoi(firstNonEmpty(r.Query.Get("offset"), "0"))
	if err != nil {
		return responseForError(newHTTPError(http.StatusBadRequest, "offset 必须是整数"))
	}
	limit, err := strconv.Atoi(firstNonEmpty(r.Query.Get("limit"), strconv.Itoa(defaultLogPageSize)))
	if err != nil {
		return responseForError(newHTTPError(http.StatusBadRequest, "limit 必须是整数"))
	}
	filter, err := normalizeRequestLogFilter(requestLogFilter{
		Query:  r.Query.Get("q"),
		Source: r.Query.Get("source"),
		Status: r.Query.Get("status"),
		Offset: offset,
		Limit:  limit,
	})
	if err != nil {
		return responseForError(err)
	}
	page, err := state.queryRequests(filter)
	if err != nil {
		return responseForError(err)
	}
	page.WriteFailed = state.requestLogError()
	return sdk.JSON(http.StatusOK, page)
}

func (a *application) handleClearLogs(_ *sdk.Request) *sdk.Response {
	_, _, _, state, _ := a.runtime()
	if err := state.clearRequests(); err != nil {
		return responseForError(err)
	}
	return sdk.JSON(http.StatusOK, map[string]any{"ok": true, "message": "请求日志已清空"})
}

func (a *application) handleUnban(_ *sdk.Request) *sdk.Response {
	_, _, _, state, _ := a.runtime()
	state.unblock()
	return sdk.JSON(http.StatusOK, map[string]any{"ok": true, "message": "豆瓣上游冷却已解除"})
}

func (a *application) handleClearCache(_ *sdk.Request) *sdk.Response {
	_, _, cache, _, _ := a.runtime()
	if err := cache.clear(); err != nil {
		return responseForError(err)
	}
	return sdk.JSON(http.StatusOK, map[string]any{"ok": true, "message": "缓存已清空"})
}

func cachedJSONResponse(result cacheResult) *sdk.Response {
	resp := sdk.Bytes(http.StatusOK, "application/json; charset=utf-8", []byte(result.entry.Body))
	resp.Header.Set("X-Douban-Cache", result.state)
	return resp
}

func responseForError(err error) *sdk.Response {
	var he *httpError
	if errors.As(err, &he) {
		resp := sdk.JSON(he.status, jsonError(he.status, he.message))
		if he.retryAfter > 0 {
			resp.Header.Set("Retry-After", strconv.Itoa(max(1, int(he.retryAfter.Seconds()))))
		}
		return resp
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return sdk.JSON(http.StatusGatewayTimeout, jsonError(http.StatusGatewayTimeout, "请求超时"))
	}
	if errors.Is(err, context.Canceled) {
		return sdk.JSON(http.StatusRequestTimeout, jsonError(http.StatusRequestTimeout, "请求已取消"))
	}
	return sdk.JSON(http.StatusInternalServerError, jsonError(http.StatusInternalServerError, "插件内部错误"))
}

func isAllowedImageURL(value string) bool {
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return allowedDomain(host, "douban.com") || allowedDomain(host, "doubanio.com")
}

func allowedDomain(host, root string) bool {
	return host == root || strings.HasSuffix(host, "."+root)
}

func decodeJSONMap(body []byte) (map[string]any, error) {
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return out, nil
}
