package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mzxya/novaemby-plugins/sdk"
)

func TestFetchTraceRecordsFinalSuccessfulProvider(t *testing.T) {
	app := newTestApplication(t, "https://m.douban.com")
	defer app.state.close()
	app.settings = settings{
		upstreamBase:       "https://m.douban.com",
		doubanProxyMode:    providerAuto,
		doubanCustomProxy:  "https://proxy.test/fetch?url=",
		requestTimeout:     time.Second,
		minRequestInterval: 0,
	}
	app.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		status := http.StatusOK
		body := `{"ok":true}`
		if req.URL.Hostname() == "proxy.test" {
			status = http.StatusForbidden
			body = "forbidden"
		}
		return &http.Response{
			StatusCode: status,
			Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    req,
		}, nil
	})}

	ctx, trace := withRequestTrace(context.Background())
	result, err := app.upstream.fetch(ctx, "https://m.douban.com/rexxar/api/v2/movie/1", "application/json")
	if err != nil || string(result.body) != `{"ok":true}` {
		t.Fatalf("result = %q err = %v", result.body, err)
	}
	provider, providerName := trace.providerInfo()
	if provider != string(providerCmliussssAli) || providerName != providerLabel(providerCmliussssAli) {
		t.Fatalf("trace = %q (%q), want %q", provider, providerName, providerCmliussssAli)
	}
	if result.provider != string(providerCmliussssAli) ||
		result.providerName != providerLabel(providerCmliussssAli) {
		t.Fatalf("result provider = %q (%q)", result.provider, result.providerName)
	}
}

func TestFetchTraceRecordsLastProviderWhenAllFail(t *testing.T) {
	app := newTestApplication(t, "https://m.douban.com")
	defer app.state.close()
	app.settings = settings{
		upstreamBase:       "https://m.douban.com",
		doubanProxyMode:    providerAuto,
		requestTimeout:     time.Second,
		minRequestInterval: 0,
	}
	app.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusInternalServerError,
			Status:     "500 Internal Server Error",
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader("failed")),
			Request:    req,
		}, nil
	})}

	ctx, trace := withRequestTrace(context.Background())
	result, err := app.upstream.fetch(ctx, "https://m.douban.com/rexxar/api/v2/movie/1", "application/json")
	if err == nil {
		t.Fatal("expected all providers to fail")
	}
	provider, providerName := trace.providerInfo()
	if provider != string(providerDirect) || providerName != providerLabel(providerDirect) {
		t.Fatalf("trace = %q (%q), want %q", provider, providerName, providerDirect)
	}
	if result.provider != string(providerDirect) || result.providerName != providerLabel(providerDirect) {
		t.Fatalf("result provider = %q (%q)", result.provider, result.providerName)
	}
}

type traceFetchOutcome struct {
	result fetchResult
	err    error
}

type doneSignalContext struct {
	context.Context
	once    sync.Once
	entered chan struct{}
}

func (c *doneSignalContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.entered) })
	return c.Context.Done()
}

func TestInflightRequestTraceUsesOwnerProvider(t *testing.T) {
	app := newTestApplication(t, "https://m.douban.com")
	defer app.state.close()
	app.settings = settings{
		upstreamBase:       "https://m.douban.com",
		doubanProxyMode:    providerDirect,
		requestTimeout:     time.Second,
		minRequestInterval: 0,
	}
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int64
	app.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		close(started)
		<-release
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
			Request:    req,
		}, nil
	})}

	target := "https://m.douban.com/rexxar/api/v2/movie/1"
	firstDone := make(chan traceFetchOutcome, 1)
	ctx1, trace1 := withRequestTrace(context.Background())
	go func() {
		result, err := app.upstream.fetch(ctx1, target, "application/json")
		firstDone <- traceFetchOutcome{result: result, err: err}
	}()
	<-started

	signaled := &doneSignalContext{
		Context: context.Background(),
		entered: make(chan struct{}),
	}
	ctx2, trace2 := withRequestTrace(signaled)
	secondDone := make(chan traceFetchOutcome, 1)
	go func() {
		result, err := app.upstream.fetch(ctx2, target, "application/json")
		secondDone <- traceFetchOutcome{result: result, err: err}
	}()
	<-signaled.entered
	close(release)

	first := <-firstDone
	second := <-secondDone
	if first.err != nil || second.err != nil {
		t.Fatalf("first err = %v, second err = %v", first.err, second.err)
	}
	if calls.Load() != 1 {
		t.Fatalf("upstream calls = %d, want 1", calls.Load())
	}
	for index, trace := range []*requestTrace{trace1, trace2} {
		provider, providerName := trace.providerInfo()
		if provider != string(providerDirect) || providerName != providerLabel(providerDirect) {
			t.Fatalf("trace[%d] = %q (%q), want %q", index, provider, providerName, providerDirect)
		}
	}
}

func TestFetchTraceStaysEmptyWithoutUpstreamCall(t *testing.T) {
	app := newTestApplication(t, "https://m.douban.com")
	defer app.state.close()
	app.settings = settings{
		upstreamBase:       "https://m.douban.com",
		doubanProxyMode:    providerDirect,
		requestTimeout:     time.Second,
		minRequestInterval: 0,
	}
	target := "https://m.douban.com/rexxar/api/v2/movie/1"

	app.upstream.rememberNegative(target, "application/json", &httpError{
		status:         http.StatusNotFound,
		message:        "豆瓣条目需要权限",
		needPermission: true,
	})
	ctx, negativeTrace := withRequestTrace(context.Background())
	if _, err := app.upstream.fetch(ctx, target, "application/json"); err == nil {
		t.Fatal("expected negative cache error")
	}
	if provider, providerName := negativeTrace.providerInfo(); provider != "" || providerName != "" {
		t.Fatalf("negative cache trace = %q (%q), want empty", provider, providerName)
	}

	app.state.block("测试冷却", time.Minute)
	ctx, cooldownTrace := withRequestTrace(context.Background())
	if _, err := app.upstream.fetch(ctx, target+"?cooldown", "application/json"); err == nil {
		t.Fatal("expected cooldown error")
	}
	if provider, providerName := cooldownTrace.providerInfo(); provider != "" || providerName != "" {
		t.Fatalf("cooldown trace = %q (%q), want empty", provider, providerName)
	}
}

func TestWrapLogsProviderAndClearsItForCacheHit(t *testing.T) {
	dir := t.TempDir()
	state, err := openStateWithLogs(
		filepath.Join(dir, "state.json"),
		filepath.Join(dir, "request-logs.jsonl"),
	)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := openCache(filepath.Join(dir, "cache.json"))
	if err != nil {
		t.Fatal(err)
	}
	app := &application{
		settings: settings{
			upstreamBase:       "https://m.douban.com",
			doubanProxyMode:    providerDirect,
			requestTimeout:     time.Second,
			minRequestInterval: 0,
		},
		client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Status:     "200 OK",
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"subjects":{"items":[]}}`)),
				Request:    req,
			}, nil
		})},
		cache: cache,
		state: state,
	}
	app.upstream = &upstreamClient{app: app, providers: &doubanProxyState{}}
	handler := app.wrap(app.handleSearchSubjects)

	newRequest := func() *sdk.Request {
		return &sdk.Request{
			Context: context.Background(),
			Method:  http.MethodGet,
			Path:    "/rexxar/api/v2/search/subjects",
			Route:   "/rexxar/api/v2/search/subjects",
			Query:   url.Values{"q": {"测试"}, "type": {"movie"}},
			Header:  http.Header{},
		}
	}

	first := handler(nil, newRequest())
	if first.Status != http.StatusOK || first.Header.Get("X-Douban-Cache") != "miss" {
		t.Fatalf("first response = %d cache=%q body=%s", first.Status, first.Header.Get("X-Douban-Cache"), first.Body)
	}
	second := handler(nil, newRequest())
	if second.Status != http.StatusOK || second.Header.Get("X-Douban-Cache") != "hit" {
		t.Fatalf("second response = %d cache=%q body=%s", second.Status, second.Header.Get("X-Douban-Cache"), second.Body)
	}

	page, err := state.queryRequests(requestLogFilter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf("request log page = %#v", page)
	}
	if page.Items[0].Cache != "hit" || page.Items[0].Provider != "" || page.Items[0].ProviderName != "" {
		t.Fatalf("cache hit log = %#v", page.Items[0])
	}
	if page.Items[1].Cache != "miss" ||
		page.Items[1].Provider != string(providerDirect) ||
		page.Items[1].ProviderName != providerLabel(providerDirect) {
		t.Fatalf("upstream log = %#v", page.Items[1])
	}

	if err := state.close(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := openRequestLog(filepath.Join(dir, "request-logs.jsonl"), 10)
	if err != nil {
		t.Fatal(err)
	}
	persisted, err := reloaded.query(requestLogFilter{Query: "直连", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if persisted.Total != 1 ||
		persisted.Items[0].Provider != string(providerDirect) ||
		persisted.Items[0].ProviderName != providerLabel(providerDirect) {
		t.Fatalf("persisted provider log = %#v", persisted)
	}
}
