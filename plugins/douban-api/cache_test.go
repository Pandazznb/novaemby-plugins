package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func newTestApplication(t *testing.T, base string) *application {
	t.Helper()
	dir := t.TempDir()
	cache, err := openCache(filepath.Join(dir, "cache.json"))
	if err != nil {
		t.Fatal(err)
	}
	state, err := openState(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	app := &application{
		settings: settings{
			upstreamBase:       base,
			doubanProxyMode:    providerAuto,
			requestTimeout:     time.Second,
			minRequestInterval: 0,
			metadataEnabled:    true,
		},
		client: &http.Client{Timeout: 2 * time.Second},
		cache:  cache,
		state:  state,
	}
	app.upstream = &upstreamClient{app: app, providers: &doubanProxyState{}}
	return app
}

func TestCachedResourceUsesFreshCache(t *testing.T) {
	app := newTestApplication(t, "http://example.invalid")
	var calls atomic.Int64
	loader := func(context.Context, string) (cacheEntry, error) {
		calls.Add(1)
		return cacheEntry{Body: `{"ok":true}`, ContentType: "application/json"}, nil
	}
	first, err := app.getCachedResource(context.Background(), "test", time.Hour, "application/json", loader)
	if err != nil {
		t.Fatal(err)
	}
	second, err := app.getCachedResource(context.Background(), "test", time.Hour, "application/json", loader)
	if err != nil {
		t.Fatal(err)
	}
	if first.state != "miss" || second.state != "hit" || calls.Load() != 1 {
		t.Fatalf("states=%s/%s calls=%d", first.state, second.state, calls.Load())
	}
}

func TestCachedResourceFallsBackDuringCooldown(t *testing.T) {
	app := newTestApplication(t, "http://example.invalid")
	if err := app.cache.set("old", cacheEntry{Body: `{"cached":true}`}, -time.Hour); err != nil {
		t.Fatal(err)
	}
	app.state.block("test", time.Minute)
	result, err := app.getCachedResource(context.Background(), "old", time.Hour, "application/json",
		func(context.Context, string) (cacheEntry, error) {
			t.Fatal("loader should not be called during cooldown")
			return cacheEntry{}, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	if result.state != "stale" || result.entry.Body != `{"cached":true}` {
		t.Fatalf("unexpected result: %#v", result)
	}
}

func TestCooldownReturnsRetryableStatusWithoutCache(t *testing.T) {
	app := newTestApplication(t, "http://example.invalid")
	app.state.block("HTTP 429 限流", time.Minute)

	_, err := app.getCachedResource(context.Background(), "missing", time.Hour, "application/json",
		func(context.Context, string) (cacheEntry, error) {
			t.Fatal("loader should not be called during cooldown")
			return cacheEntry{}, nil
		})
	var he *httpError
	if !errors.As(err, &he) || he.status != http.StatusTooManyRequests || he.retryAfter <= 0 {
		t.Fatalf("unexpected cooldown error: %#v", err)
	}

	resp := responseForError(err)
	if resp.Status != http.StatusTooManyRequests || resp.Header.Get("Retry-After") == "" {
		t.Fatalf("unexpected HTTP response: status=%d retry-after=%q", resp.Status, resp.Header.Get("Retry-After"))
	}
}

func TestForbiddenResponseStartsCooldown(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "forbidden", http.StatusForbidden)
	}))
	defer server.Close()
	app := newTestApplication(t, server.URL)
	app.client = server.Client()
	app.settings.doubanProxyMode = providerDirect

	_, err := app.upstream.fetch(context.Background(), server.URL+"/rexxar/api/v2/movie/1", "application/json")
	if err == nil {
		t.Fatal("expected an error")
	}
	until, reason, count := app.state.cooldown()
	if until.IsZero() || reason == "" || count != 1 {
		t.Fatalf("cooldown = %v %q %d", until, reason, count)
	}
	var he *httpError
	if !errors.As(err, &he) || he.status != http.StatusTooManyRequests || he.retryAfter <= 0 {
		t.Fatalf("unexpected forbidden response: %#v", err)
	}
	if snapshot := app.state.snapshot(); snapshot.Counters.UpstreamRequests != 2 ||
		snapshot.Counters.UpstreamFailed != 2 || snapshot.Counters.UpstreamOK != 0 ||
		snapshot.Counters.UpstreamNotFound != 0 {
		t.Fatalf("unexpected counters: %#v", snapshot.Counters)
	}
}

func TestRateLimitStartsCooldownImmediately(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "rate limited", http.StatusTooManyRequests)
	}))
	defer server.Close()
	app := newTestApplication(t, server.URL)
	app.client = server.Client()
	app.settings.doubanProxyMode = providerDirect

	_, err := app.upstream.fetch(context.Background(), server.URL+"/rexxar/api/v2/movie/1", "application/json")
	if err == nil {
		t.Fatal("expected an error")
	}
	if until, _, _ := app.state.cooldown(); until.IsZero() {
		t.Fatal("expected cooldown")
	}
	var he *httpError
	if !errors.As(err, &he) || he.status != http.StatusTooManyRequests || he.retryAfter <= 0 {
		t.Fatalf("unexpected rate-limit response: %#v", err)
	}
	if snapshot := app.state.snapshot(); snapshot.Counters.UpstreamRequests != 1 ||
		snapshot.Counters.UpstreamFailed != 1 || snapshot.Counters.UpstreamOK != 0 ||
		snapshot.Counters.UpstreamNotFound != 0 {
		t.Fatalf("unexpected counters: %#v", snapshot.Counters)
	}

	_, err = app.upstream.fetch(context.Background(), server.URL+"/rexxar/api/v2/movie/2", "application/json")
	if !errors.As(err, &he) || he.status != http.StatusTooManyRequests || he.retryAfter <= 0 {
		t.Fatalf("unexpected cooldown response: %#v", err)
	}
	if snapshot := app.state.snapshot(); snapshot.Counters.UpstreamRequests != 1 {
		t.Fatalf("request sent during cooldown: %#v", snapshot.Counters)
	}
}

func TestForbiddenRetryCountsEachAttempt(t *testing.T) {
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()
	app := newTestApplication(t, server.URL)
	app.client = server.Client()
	app.settings.doubanProxyMode = providerDirect

	result, err := app.upstream.fetch(context.Background(), server.URL+"/rexxar/api/v2/movie/1", "application/json")
	if err != nil {
		t.Fatal(err)
	}
	if string(result.body) != `{"ok":true}` {
		t.Fatalf("body = %q", result.body)
	}
	snapshot := app.state.snapshot()
	if snapshot.Counters.UpstreamRequests != 2 || snapshot.Counters.UpstreamOK != 1 ||
		snapshot.Counters.UpstreamFailed != 1 || snapshot.Counters.UpstreamNotFound != 0 {
		t.Fatalf("unexpected counters: %#v", snapshot.Counters)
	}
	if snapshot.Counters.UpstreamOK+snapshot.Counters.UpstreamNotFound+snapshot.Counters.UpstreamFailed != snapshot.Counters.UpstreamRequests {
		t.Fatalf("upstream outcome total does not match requests: %#v", snapshot.Counters)
	}
}

func TestNeedPermissionForbiddenDoesNotCooldownAndCaches(t *testing.T) {
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"request":"GET /v2/movie/37164747","msg":"need_permission","code":1000,"localized_message":""}`))
	}))
	defer server.Close()
	app := newTestApplication(t, server.URL)
	app.client = server.Client()
	app.settings.doubanProxyMode = providerDirect

	target := server.URL + "/rexxar/api/v2/movie/37164747"
	_, err := app.upstream.fetch(context.Background(), target, "application/json")
	if err == nil {
		t.Fatal("expected an error")
	}
	var he *httpError
	if !errors.As(err, &he) || he.status != http.StatusNotFound {
		t.Fatalf("need_permission should map to 404, got %#v", err)
	}
	if until, reason, _ := app.state.cooldown(); !until.IsZero() {
		t.Fatalf("need_permission must not start cooldown, got %q until %v", reason, until)
	}
	if snapshot := app.state.snapshot(); snapshot.Counters.UpstreamNotFound != 1 ||
		snapshot.Counters.UpstreamFailed != 0 {
		t.Fatalf("need_permission should count as not-found: %#v", snapshot.Counters)
	}

	// 第二次同一请求应命中负缓存，不再打到上游。
	_, err = app.upstream.fetch(context.Background(), target, "application/json")
	if !errors.As(err, &he) || he.status != http.StatusNotFound {
		t.Fatalf("cached need_permission should still map to 404, got %#v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("negative cache should prevent a second upstream call, calls = %d", calls.Load())
	}
}

func TestNeedPermissionMapsToMetadataUnmatched(t *testing.T) {
	var he httpError
	he.status = http.StatusNotFound
	he.needPermission = true
	if outcome := metadataOutcomeForError(&he); outcome != metadataUnmatched {
		t.Fatalf("outcome = %q, want %q", outcome, metadataUnmatched)
	}
}

func TestNotFoundIsNotCountedAsRealFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	}))
	defer server.Close()
	app := newTestApplication(t, server.URL)
	app.client = server.Client()

	_, err := app.upstream.fetch(context.Background(), server.URL+"/rexxar/api/v2/movie/404", "application/json")
	if err == nil {
		t.Fatal("expected an error")
	}
	snapshot := app.state.snapshot()
	if snapshot.Counters.UpstreamRequests != 1 || snapshot.Counters.UpstreamNotFound != 1 ||
		snapshot.Counters.UpstreamFailed != 0 || snapshot.Counters.UpstreamOK != 0 {
		t.Fatalf("unexpected counters: %#v", snapshot.Counters)
	}
	if snapshot.Counters.UpstreamOK+snapshot.Counters.UpstreamNotFound+snapshot.Counters.UpstreamFailed != snapshot.Counters.UpstreamRequests {
		t.Fatalf("upstream outcome total does not match requests: %#v", snapshot.Counters)
	}
}
