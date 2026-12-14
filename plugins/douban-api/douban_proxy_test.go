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
		providerDirect,
		providerCmliussssTencent,
		providerCorsZwei,
	}
	if fmt.Sprint(plan) != fmt.Sprint(want) {
		t.Fatalf("plan = %v, want %v", plan, want)
	}
	plan = state.plan(settings{
		doubanProxyMode:   providerAuto,
		doubanCustomProxy: "https://proxy.example/?url=",
	}, time.Now())
	if plan[0] != providerCustom {
		t.Fatalf("custom provider should be tried first, got %v", plan)
	}
}

func TestDetectionPlanIgnoresNegativeCacheAndIncludesCustom(t *testing.T) {
	state := &doubanProxyState{}
	state.recordFailure(providerCmliussssAli, "HTTP 429")
	cfg := settings{
		doubanProxyMode:   providerAuto,
		doubanCustomProxy: "https://proxy.example/fetch?url=",
	}
	plan := state.detectionPlan(cfg)
	if len(plan) != 5 || plan[0] != providerCustom || plan[1] != providerCmliussssAli {
		t.Fatalf("detection plan = %v", plan)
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

func TestHealthyProviderBeforeProviderWithFailures(t *testing.T) {
	state := &doubanProxyState{}
	now := time.Now()
	state.recordSuccess(providerCmliussssTencent, 80*time.Millisecond)
	state.recordFailure(providerCmliussssTencent, "HTTP 429")
	state.recordSuccess(providerDirect, 200*time.Millisecond)
	plan := state.plan(settings{doubanProxyMode: providerAuto}, now)
	if plan[0] != providerDirect || len(plan) != 3 {
		t.Fatalf("healthy provider should be tried and bad provider skipped: %v", plan)
	}
	plan = state.plan(settings{doubanProxyMode: providerAuto}, now.Add(providerNegativeCacheTime+time.Second))
	if len(plan) != 4 {
		t.Fatalf("negative cached provider should restore after 90 seconds: %v", plan)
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
	var primaryCalls atomic.Int64
	var fallbackCalls atomic.Int64
	app := newTestApplication(t, "https://m.douban.com")
	app.settings = settings{
		upstreamBase: "https://m.douban.com", doubanProxyMode: providerAuto,
		doubanCustomProxy: "https://proxy.test/proxy/{url}",
		requestTimeout:    time.Second,
	}
	app.upstream.providers.recordSuccess(providerDirect, 10*time.Millisecond)
	app.client = &http.Client{Transport: &providerTestTransport{
		primaryCalls: &primaryCalls, fallbackCalls: &fallbackCalls,
	}}
	result, err := app.upstream.fetch(context.Background(), "https://m.douban.com/rexxar/api/v2/movie/1", "application/json")
	if err != nil || string(result.body) != `{"ok":true}` {
		t.Fatalf("result = %q err = %v", result.body, err)
	}
	if primaryCalls.Load() != 2 || fallbackCalls.Load() != 1 {
		t.Fatalf("provider wrapper did not isolate the fallback: primary=%d fallback=%d", primaryCalls.Load(), fallbackCalls.Load())
	}
}

type providerTestTransport struct {
	primaryCalls  *atomic.Int64
	fallbackCalls *atomic.Int64
}

func (t *providerTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	status := http.StatusForbidden
	body := "forbidden"
	if req.URL.Hostname() == "proxy.test" {
		t.fallbackCalls.Add(1)
		status = http.StatusOK
		body = `{"ok":true}`
	} else {
		t.primaryCalls.Add(1)
	}
	return &http.Response{
		StatusCode: status,
		Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}, nil
}

func TestFetchSwitchesProviderAfterInvalidJSON(t *testing.T) {
	var primaryCalls atomic.Int64
	var fallbackCalls atomic.Int64
	app := newTestApplication(t, "https://m.douban.com")
	app.settings = settings{
		upstreamBase: "https://m.douban.com", doubanProxyMode: providerAuto,
		doubanCustomProxy: "https://proxy.test/proxy/{url}",
		requestTimeout:    time.Second,
	}
	app.upstream.providers.recordFailure(providerCmliussssAli, "test skip")
	app.upstream.providers.recordSuccess(providerCustom, 20*time.Millisecond)
	app.upstream.providers.recordSuccess(providerDirect, 10*time.Millisecond)
	app.client = &http.Client{Transport: &invalidJSONTransport{
		primaryCalls: &primaryCalls, fallbackCalls: &fallbackCalls,
	}}
	result, err := app.upstream.fetch(context.Background(), "https://m.douban.com/rexxar/api/v2/movie/1", "application/json")
	if err != nil || string(result.body) != `{"ok":true}` {
		t.Fatalf("result = %q err = %v", result.body, err)
	}
	if primaryCalls.Load() != 1 || fallbackCalls.Load() != 1 {
		t.Fatalf("calls primary=%d fallback=%d", primaryCalls.Load(), fallbackCalls.Load())
	}
}

type invalidJSONTransport struct {
	primaryCalls  *atomic.Int64
	fallbackCalls *atomic.Int64
}

func (t *invalidJSONTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	status := http.StatusOK
	body := "<html>invalid</html>"
	if req.URL.Hostname() == "proxy.test" {
		t.fallbackCalls.Add(1)
		body = `{"ok":true}`
	} else {
		t.primaryCalls.Add(1)
	}
	return &http.Response{
		StatusCode: status,
		Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}, nil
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
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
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
	app.settings.doubanProxyMode = providerDirect
	app.state.block("测试冷却", time.Minute)
	resp := app.handleProxyTest(&sdk.Request{Context: context.Background()})
	if resp.Status != http.StatusOK || !strings.Contains(string(resp.Body), `"ok":true`) {
		t.Fatalf("proxy test response = %d %s", resp.Status, resp.Body)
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
	app.settings.requestTimeout = 40 * time.Millisecond
	var directPath string
	var directHeaders http.Header
	app.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Hostname() == "m.douban.cmliussss.com" {
			<-req.Context().Done()
			return nil, req.Context().Err()
		}
		directPath = req.URL.Path
		directHeaders = req.Header.Clone()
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
		OK       bool                    `json:"ok"`
		Provider doubanProvider          `json:"provider"`
		Attempts []doubanProviderAttempt `json:"attempts"`
	}
	if err := json.Unmarshal(resp.Body, &payload); err != nil {
		t.Fatal(err)
	}
	if !payload.OK || payload.Provider != providerDirect || len(payload.Attempts) != 2 {
		t.Fatalf("payload = %#v", payload)
	}
	if payload.Attempts[0].Provider != providerCmliussssAli || payload.Attempts[0].OK ||
		payload.Attempts[1].Provider != providerDirect || !payload.Attempts[1].OK {
		t.Fatalf("attempts = %#v", payload.Attempts)
	}
	if directPath != "/rexxar/api/v2/subject/recent_hot/movie" {
		t.Fatalf("direct probe path = %q", directPath)
	}
	if directHeaders.Get("Origin") != "https://movie.douban.com" ||
		directHeaders.Get("Accept") != "application/json, text/plain, text/html, */*" {
		t.Fatalf("direct probe headers = %#v", directHeaders)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}
