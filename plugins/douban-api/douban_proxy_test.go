package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mzxya/novaemby-plugins/sdk"
)

func TestDefaultAutoProviderOrder(t *testing.T) {
	state := &doubanProxyState{}
	plan := state.plan(settings{doubanProxyMode: providerAuto}, time.Now())
	want := []doubanProvider{
		providerCmliussssAli,
		providerCmliussssTencent,
		providerCorsZwei,
		providerDirect,
	}
	if fmt.Sprint(plan) != fmt.Sprint(want) {
		t.Fatalf("plan = %v, want %v", plan, want)
	}
	plan = state.plan(settings{
		doubanProxyMode:   providerAuto,
		doubanCustomProxy: "https://proxy.example/?url=",
	}, time.Now())
	wantWithCustom := []doubanProvider{
		providerCustom,
		providerCmliussssAli,
		providerCmliussssTencent,
		providerCorsZwei,
		providerDirect,
	}
	if fmt.Sprint(plan) != fmt.Sprint(wantWithCustom) {
		t.Fatalf("plan with custom = %v, want %v", plan, wantWithCustom)
	}
}

func TestDetectionPlanIgnoresNegativeCacheAndIncludesCustom(t *testing.T) {
	state := &doubanProxyState{}
	state.recordFailure(providerCmliussssAli, "HTTP 429")
	plan := state.detectionPlan(settings{doubanProxyMode: providerAuto})
	want := []doubanProvider{
		providerCmliussssAli,
		providerCmliussssTencent,
		providerCorsZwei,
		providerDirect,
	}
	if fmt.Sprint(plan) != fmt.Sprint(want) {
		t.Fatalf("detection plan = %v, want %v", plan, want)
	}
	cfg := settings{
		doubanProxyMode:   providerDirect,
		doubanCustomProxy: "https://proxy.example/fetch?url=",
	}
	plan = state.detectionPlan(cfg)
	want = append([]doubanProvider{providerCustom}, want...)
	if fmt.Sprint(plan) != fmt.Sprint(want) {
		t.Fatalf("detection plan with custom = %v, want %v", plan, want)
	}
}

func TestResolveProviderURL(t *testing.T) {
	target := "https://m.douban.com/rexxar/api/v2/movie/1?q=%E6%B5%8B%E8%AF%95"
	ali, err := resolveDoubanProviderURL(target, providerCmliussssAli, "")
	if err != nil || !strings.Contains(ali, "m.douban.cmliussss.com") ||
		strings.Contains(ali, "m.douban.com.cmliussss.com") {
		t.Fatalf("ali URL = %q, err = %v", ali, err)
	}
	tencent, err := resolveDoubanProviderURL(target, providerCmliussssTencent, "")
	if err != nil || !strings.Contains(tencent, "m.douban.cmliussss.net") {
		t.Fatalf("tencent URL = %q, err = %v", tencent, err)
	}
	movie, err := resolveDoubanProviderURL("https://movie.douban.com/subject/1", providerCmliussssAli, "")
	if err != nil || !strings.Contains(movie, "movie.douban.cmliussss.com") {
		t.Fatalf("movie URL = %q, err = %v", movie, err)
	}
	unchanged, err := resolveDoubanProviderURL("https://img3.doubanio.com/a.jpg", providerCmliussssAli, "")
	if err != nil || unchanged != "https://img3.doubanio.com/a.jpg" {
		t.Fatalf("image URL = %q, err = %v", unchanged, err)
	}
	custom, err := resolveDoubanProviderURL(target, providerCustom, "https://proxy.example/?url={url}&safe=1")
	if err != nil || custom != "https://proxy.example/?url="+url.QueryEscape(target)+"&safe=1" {
		t.Fatalf("custom URL = %q, err = %v", custom, err)
	}
	prefixed, err := resolveDoubanProviderURL(target, providerCustom, "https://proxy.example/fetch?url=")
	if err != nil || prefixed != "https://proxy.example/fetch?url="+url.QueryEscape(target) {
		t.Fatalf("prefixed URL = %q, err = %v", prefixed, err)
	}
	zwei, err := resolveDoubanProviderURL(target, providerCorsZwei, "")
	if err != nil || zwei != "https://ciao-cors.is-an.org/"+url.QueryEscape(target) {
		t.Fatalf("zwei URL = %q, err = %v", zwei, err)
	}
}

func TestProviderPlanSkipsNegativeCache(t *testing.T) {
	state := &doubanProxyState{}
	now := time.Now()
	state.recordFailure(providerCmliussssTencent, "HTTP 429")
	plan := state.plan(settings{doubanProxyMode: providerAuto}, now)
	want := []doubanProvider{providerCmliussssAli, providerCorsZwei, providerDirect}
	if fmt.Sprint(plan) != fmt.Sprint(want) {
		t.Fatalf("plan should skip bad provider: %v, want %v", plan, want)
	}
	plan = state.plan(settings{doubanProxyMode: providerAuto}, now.Add(providerNegativeCacheTime+time.Second))
	want = []doubanProvider{
		providerCmliussssAli,
		providerCmliussssTencent,
		providerCorsZwei,
		providerDirect,
	}
	if fmt.Sprint(plan) != fmt.Sprint(want) {
		t.Fatalf("negative cached provider should restore after 90 seconds: %v", plan)
	}
}

func TestProviderPlanOrdersByRecentLatency(t *testing.T) {
	state := &doubanProxyState{}
	now := time.Now()
	// 腾讯云明显更快，阿里云更慢；直连虽最快但必须固定兜底在队尾。
	state.recordSuccess(providerCmliussssTencent, 600*time.Millisecond)
	state.recordSuccess(providerCmliussssAli, 1800*time.Millisecond)
	state.recordSuccess(providerDirect, 50*time.Millisecond)
	plan := state.plan(settings{doubanProxyMode: providerAuto}, now)
	want := []doubanProvider{
		providerCmliussssTencent,
		providerCmliussssAli,
		providerCorsZwei,
		providerDirect,
	}
	if fmt.Sprint(plan) != fmt.Sprint(want) {
		t.Fatalf("plan should order fast proxy first and keep direct last: %v, want %v", plan, want)
	}
}

func TestProviderPlanKeepsCustomHeadAndDirectTail(t *testing.T) {
	state := &doubanProxyState{}
	now := time.Now()
	state.recordSuccess(providerCmliussssTencent, 300*time.Millisecond)
	state.recordSuccess(providerCmliussssAli, 900*time.Millisecond)
	state.recordSuccess(providerDirect, 20*time.Millisecond)
	cfg := settings{
		doubanProxyMode:   providerAuto,
		doubanCustomProxy: "https://proxy.example/?url=",
	}
	plan := state.plan(cfg, now)
	want := []doubanProvider{
		providerCustom,
		providerCmliussssTencent,
		providerCmliussssAli,
		providerCorsZwei,
		providerDirect,
	}
	if fmt.Sprint(plan) != fmt.Sprint(want) {
		t.Fatalf("custom must stay first, direct last, proxies by latency: %v, want %v", plan, want)
	}
}

func TestProviderPlanIgnoresStaleLatency(t *testing.T) {
	state := &doubanProxyState{}
	now := time.Now()
	// 模拟很久以前的成功样本：应视为没有数据，不参与排序。
	state.mu.Lock()
	state.stats = map[doubanProvider]*doubanProviderStats{
		providerCmliussssTencent: {
			lastSuccess: now.Add(-time.Hour),
			duration:    time.Millisecond,
		},
	}
	state.mu.Unlock()
	plan := state.plan(settings{doubanProxyMode: providerAuto}, now)
	want := []doubanProvider{
		providerCmliussssAli,
		providerCmliussssTencent,
		providerCorsZwei,
		providerDirect,
	}
	if fmt.Sprint(plan) != fmt.Sprint(want) {
		t.Fatalf("stale latency should not reorder providers: %v, want %v", plan, want)
	}
}

func TestFetchDoesNotSwitchProviderAfterNotFound(t *testing.T) {
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		http.NotFound(w, nil)
	}))
	defer server.Close()
	app := newTestApplication(t, server.URL)
	app.client = server.Client()
	_, err := app.upstream.fetch(context.Background(), server.URL+"/rexxar/api/v2/movie/404", "application/json")
	if !isUpstreamNotFound(err) || calls.Load() != 1 {
		t.Fatalf("err = %v calls = %d", err, calls.Load())
	}
}

func TestFetchFallsThroughToFallbackProvider(t *testing.T) {
	app := newTestApplication(t, "https://m.douban.com")
	app.settings = settings{
		upstreamBase: "https://m.douban.com", doubanProxyMode: providerAuto,
		doubanCustomProxy: "https://proxy.test/proxy/{url}",
		requestTimeout:    time.Second,
	}
	var hosts []string
	app.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		hosts = append(hosts, req.URL.Hostname())
		status := http.StatusForbidden
		body := "forbidden"
		if req.URL.Hostname() == "m.douban.com" {
			status = http.StatusOK
			body = `{"ok":true}`
		}
		return &http.Response{
			StatusCode: status,
			Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    req,
		}, nil
	})}
	result, err := app.upstream.fetch(context.Background(), "https://m.douban.com/rexxar/api/v2/movie/1", "application/json")
	if err != nil || string(result.body) != `{"ok":true}` {
		t.Fatalf("result = %q err = %v", result.body, err)
	}
	wantHosts := []string{
		"proxy.test",
		"m.douban.cmliussss.com",
		"m.douban.cmliussss.net",
		"ciao-cors.is-an.org",
		"m.douban.com",
	}
	if fmt.Sprint(hosts) != fmt.Sprint(wantHosts) {
		t.Fatalf("provider order = %v, want %v", hosts, wantHosts)
	}
}

func TestFetchQuickFailsStuckCDNAndFallsThrough(t *testing.T) {
	old := providerFallbackTimeout
	providerFallbackTimeout = 200 * time.Millisecond
	defer func() { providerFallbackTimeout = old }()

	app := newTestApplication(t, "https://m.douban.com")
	app.settings = settings{
		upstreamBase: "https://m.douban.com", doubanProxyMode: providerAuto,
		requestTimeout: 5 * time.Second,
	}
	app.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		// 让两个 CMLiussss CDN 节点卡住直到上下文快速失败超时，其余节点立即成功。
		if strings.Contains(req.URL.Hostname(), ".cmliussss.") {
			<-req.Context().Done()
			return nil, req.Context().Err()
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
			Request:    req,
		}, nil
	})}
	started := time.Now()
	result, err := app.upstream.fetch(context.Background(), "https://m.douban.com/rexxar/api/v2/movie/1", "application/json")
	elapsed := time.Since(started)
	if err != nil || string(result.body) != `{"ok":true}` {
		t.Fatalf("result = %q err = %v", result.body, err)
	}
	// 两个 CDN 各卡 200ms 即快速失败，总耗时远小于全局 5s 超时。
	if elapsed > 2*time.Second {
		t.Fatalf("quick fail took too long: %v", elapsed)
	}
}

func TestFetchSwitchesProviderAfterInvalidJSON(t *testing.T) {
	app := newTestApplication(t, "https://m.douban.com")
	app.settings = settings{
		upstreamBase: "https://m.douban.com", doubanProxyMode: providerAuto,
		doubanCustomProxy: "https://proxy.test/proxy/{url}",
		requestTimeout:    time.Second,
	}
	var hosts []string
	app.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		hosts = append(hosts, req.URL.Hostname())
		body := `{broken`
		if req.URL.Hostname() != "proxy.test" {
			body = `{"ok":true}`
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    req,
		}, nil
	})}
	result, err := app.upstream.fetch(context.Background(), "https://m.douban.com/rexxar/api/v2/movie/1", "application/json")
	if err != nil || string(result.body) != `{"ok":true}` {
		t.Fatalf("result = %q err = %v", result.body, err)
	}
	wantHosts := []string{"proxy.test", "m.douban.cmliussss.com"}
	if fmt.Sprint(hosts) != fmt.Sprint(wantHosts) {
		t.Fatalf("provider order = %v, want %v", hosts, wantHosts)
	}
}

func TestAllProvidersForbiddenStartsCooldown(t *testing.T) {
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		http.Error(w, "forbidden", http.StatusForbidden)
	}))
	defer server.Close()
	app := newTestApplication(t, server.URL)
	app.client = server.Client()
	app.settings.doubanProxyMode = providerDirect
	_, err := app.upstream.fetch(context.Background(), server.URL+"/rexxar/api/v2/movie/1", "application/json")
	if err == nil || calls.Load() != 2 {
		t.Fatalf("err = %v calls = %d", err, calls.Load())
	}
	if until, _, _ := app.state.cooldown(); until.IsZero() {
		t.Fatal("all providers forbidden should start global cooldown")
	}
}

func TestProxyTestAPIUsesProviderAndIsAdminOnly(t *testing.T) {
	var probeCalls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		probeCalls.Add(1)
		if req.URL.Path != "/rexxar/api/v2/subject/recent_hot/movie" {
			t.Errorf("probe path = %q", req.URL.Path)
		}
		if req.URL.Query().Get("category") != "热门" || req.URL.Query().Get("type") != "全部" {
			t.Errorf("probe query = %q", req.URL.RawQuery)
		}
		if req.Header.Get("Origin") != "https://movie.douban.com" ||
			req.Header.Get("Referer") != "https://movie.douban.com/" ||
			!strings.Contains(req.Header.Get("User-Agent"), "Chrome/121") {
			t.Errorf("probe headers = %#v", req.Header)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"subjects":[]}`))
	}))
	defer server.Close()
	app := newTestApplication(t, server.URL)
	app.client = server.Client()
	app.state.block("测试冷却", time.Minute)
	resp := app.handleProxyTest(&sdk.Request{Context: context.Background()})
	if resp.Status != http.StatusOK || !strings.Contains(string(resp.Body), `"ok":true`) {
		t.Fatalf("proxy test response = %d %s", resp.Status, resp.Body)
	}
	if probeCalls.Load() != 1 {
		t.Fatalf("non-douban upstream probe calls = %d, want 1", probeCalls.Load())
	}

	dir := t.TempDir()
	state, err := openState(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.close()
	cache, err := openCache(filepath.Join(dir, "cache.json"))
	if err != nil {
		t.Fatal(err)
	}
	publicApp := &application{settings: settings{apiPort: defaultAPIPort}, state: state, cache: cache}
	handler := publicApp.publicHandler()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/douban-api/proxy/test", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("public proxy test status = %d", recorder.Code)
	}
}

func TestProxyTestContinuesAfterProviderTimeout(t *testing.T) {
	app := newTestApplication(t, "https://m.douban.com")
	app.settings.requestTimeout = 120 * time.Millisecond
	var directPath string
	var directHeaders http.Header
	app.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Hostname() == "m.douban.cmliussss.com" {
			<-req.Context().Done()
			return nil, req.Context().Err()
		}
		switch req.URL.Hostname() {
		case "m.douban.cmliussss.net":
			time.Sleep(60 * time.Millisecond)
		case "m.douban.com":
			time.Sleep(30 * time.Millisecond)
			directPath = req.URL.Path
			directHeaders = req.Header.Clone()
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"items":[]}`)),
			Request:    req,
		}, nil
	})}

	resp := app.handleProxyTest(&sdk.Request{Context: context.Background()})
	if resp.Status != http.StatusOK {
		t.Fatalf("proxy test response = %d %s", resp.Status, resp.Body)
	}
	var payload struct {
		OK           bool                    `json:"ok"`
		Provider     doubanProvider          `json:"provider"`
		Attempts     []doubanProviderAttempt `json:"attempts"`
		SuccessCount int                     `json:"successCount"`
		FailureCount int                     `json:"failureCount"`
	}
	if err := json.Unmarshal(resp.Body, &payload); err != nil {
		t.Fatal(err)
	}
	if !payload.OK || payload.SuccessCount != 3 || payload.FailureCount != 1 || len(payload.Attempts) != 4 {
		t.Fatalf("payload = %#v", payload)
	}
	wantOrder := []doubanProvider{
		providerCmliussssAli,
		providerCmliussssTencent,
		providerCorsZwei,
		providerDirect,
	}
	for index, want := range wantOrder {
		if payload.Attempts[index].Provider != want {
			t.Fatalf("attempts[%d] = %v, want %v", index, payload.Attempts[index], want)
		}
	}
	if payload.Attempts[0].OK || payload.Attempts[0].Status != http.StatusGatewayTimeout ||
		!strings.Contains(payload.Attempts[0].Reason, "超时") {
		t.Fatalf("attempts = %#v", payload.Attempts)
	}
	for _, attempt := range payload.Attempts[1:] {
		if !attempt.OK || attempt.Status != http.StatusOK {
			t.Fatalf("successful attempt = %#v", attempt)
		}
	}
	fastestProvider := doubanProvider("")
	var fastestDuration int64
	for _, attempt := range payload.Attempts {
		if !attempt.OK {
			continue
		}
		if fastestProvider == "" || attempt.DurationMs < fastestDuration {
			fastestProvider = attempt.Provider
			fastestDuration = attempt.DurationMs
		}
	}
	if payload.Provider != fastestProvider || payload.Provider == providerCmliussssTencent {
		t.Fatalf("provider = %q, want fastest successful node %q, not first success", payload.Provider, fastestProvider)
	}
	if directPath != "/rexxar/api/v2/subject/recent_hot/movie" {
		t.Fatalf("direct probe path = %q", directPath)
	}
	if directHeaders.Get("Origin") != "https://movie.douban.com" ||
		directHeaders.Get("Accept") != "application/json, text/plain, text/html, */*" {
		t.Fatalf("direct probe headers = %#v", directHeaders)
	}
}

func TestProxyTestReturnsAllAttemptsWhenAllFail(t *testing.T) {
	app := newTestApplication(t, "https://m.douban.com")
	app.settings.doubanCustomProxy = "https://proxy.test/fetch?url="
	app.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		status := http.StatusForbidden
		if req.URL.Hostname() == "m.douban.cmliussss.com" {
			status = http.StatusTooManyRequests
		}
		return &http.Response{
			StatusCode: status,
			Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader("blocked")),
			Request:    req,
		}, nil
	})}

	resp := app.handleProxyTest(&sdk.Request{Context: context.Background()})
	if resp.Status != http.StatusTooManyRequests {
		t.Fatalf("proxy test response = %d %s", resp.Status, resp.Body)
	}
	var payload struct {
		OK           bool                    `json:"ok"`
		Attempts     []doubanProviderAttempt `json:"attempts"`
		SuccessCount int                     `json:"successCount"`
		FailureCount int                     `json:"failureCount"`
	}
	if err := json.Unmarshal(resp.Body, &payload); err != nil {
		t.Fatal(err)
	}
	wantOrder := []doubanProvider{
		providerCustom,
		providerCmliussssAli,
		providerCmliussssTencent,
		providerCorsZwei,
		providerDirect,
	}
	if payload.OK || payload.SuccessCount != 0 || payload.FailureCount != len(wantOrder) ||
		len(payload.Attempts) != len(wantOrder) {
		t.Fatalf("payload = %#v", payload)
	}
	for index, want := range wantOrder {
		attempt := payload.Attempts[index]
		if attempt.Provider != want || attempt.OK || attempt.Reason == "" {
			t.Fatalf("attempts[%d] = %#v, want provider %v", index, attempt, want)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}
