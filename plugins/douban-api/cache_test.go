package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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
	if err := app.cache.flush(); err != nil {
		t.Fatal(err)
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
	if err := app.cache.flush(); err != nil {
		t.Fatal(err)
	}
}

func TestCacheRoundTripUsesStreamingFileFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	cache, err := openCache(path)
	if err != nil {
		t.Fatal(err)
	}
	entry := cacheEntry{
		Body:        `{"title":"测试"}`,
		ContentType: "application/json",
		SubjectType: "movie",
	}
	if err := cache.set("detail", entry, time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := cache.flush(); err != nil {
		t.Fatal(err)
	}

	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(body) || !strings.Contains(string(body), `"version":2`) ||
		!strings.Contains(string(body), `"bodyGzip"`) ||
		strings.Contains(string(body), `"body":`) {
		t.Fatalf("unexpected cache file: %s", body)
	}

	reopened, err := openCache(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := reopened.get("detail")
	if !ok || got.Body != entry.Body || got.ContentType != entry.ContentType ||
		got.SubjectType != entry.SubjectType {
		t.Fatalf("cache entry = %#v, found = %v", got, ok)
	}
}

func TestCacheStreamingFileFormatEscapesValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	cache, err := openCache(path)
	if err != nil {
		t.Fatal(err)
	}
	key := "detail:\"quoted\"\n"
	entry := cacheEntry{
		Body:        `{"title":"测试 \"引号\"","text":"line1\nline2"}`,
		ContentType: `application/json; profile="a"`,
		SubjectType: "tv",
	}
	if err := cache.set(key, entry, time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := cache.set("empty", cacheEntry{}, time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := cache.flush(); err != nil {
		t.Fatal(err)
	}

	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(body) {
		t.Fatalf("cache file is not valid JSON: %s", body)
	}

	reopened, err := openCache(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := reopened.get(key)
	if !ok || got.Body != entry.Body || got.ContentType != entry.ContentType ||
		got.SubjectType != entry.SubjectType {
		t.Fatalf("cache entry = %#v, found = %v", got, ok)
	}
	if _, ok := reopened.get("empty"); !ok {
		t.Fatal("empty cache entry was not restored")
	}
}

func TestCacheMigratesLegacyBodies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	legacy := `{
		"version": 1,
		"entries": {
			"detail": {
				"createdAt": 1,
				"expiresAt": 9999999999999,
				"staleUntil": 9999999999999,
				"body": "{\"title\":\"旧缓存\"}",
				"contentType": "application/json",
				"subjectType": "movie"
			}
		}
	}`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	cache, err := openCache(path)
	if err != nil {
		t.Fatal(err)
	}
	entry, ok := cache.get("detail")
	if !ok || entry.Body != `{"title":"旧缓存"}` || entry.SubjectType != "movie" {
		t.Fatalf("migrated cache entry = %#v, found = %v", entry, ok)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"version":2`) ||
		!strings.Contains(string(body), `"bodyGzip"`) ||
		strings.Contains(string(body), `"body":`) {
		t.Fatalf("legacy cache was not migrated: %s", body)
	}
}

func TestCacheRejectsCorruptCompressedBody(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	body := `{
		"version": 2,
		"entries": {
			"broken": {
				"expiresAt": 9999999999999,
				"staleUntil": 9999999999999,
				"bodyGzip": "bm90LWd6aXA="
			}
		}
	}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cache, err := openCache(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cache.get("broken"); ok {
		t.Fatal("corrupt compressed body should not be returned")
	}
}

func TestCacheCoalescesWritesUntilFlush(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	cache, err := openCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.flush()
	for _, key := range []string{"one", "two", "three"} {
		if err := cache.set(key, cacheEntry{Body: key}, time.Hour); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(20 * time.Millisecond)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cache should not be written synchronously, stat error = %v", err)
	}
	if err := cache.flush(); err != nil {
		t.Fatal(err)
	}
	if cache.dirty || cache.timer != nil {
		t.Fatal("cache should be clean after flush")
	}
	if cache.size() != 3 {
		t.Fatalf("cache size = %d, want 3", cache.size())
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestCacheDelaysWritesUntilIdle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	cache, err := openCache(path)
	if err != nil {
		t.Fatal(err)
	}
	cache.idleDelay = 150 * time.Millisecond
	defer cache.flush()
	for _, key := range []string{"one", "two", "three"} {
		if err := cache.set(key, cacheEntry{Body: key}, time.Hour); err != nil {
			t.Fatal(err)
		}
		time.Sleep(60 * time.Millisecond)
	}
	time.Sleep(75 * time.Millisecond)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cache wrote before idle delay elapsed, stat error = %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("cache did not write after idle delay: %v", err)
	}
}

func TestOpenCacheRemovesStaleTempFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	body, err := json.Marshal(cacheFile{
		Version: 1,
		Entries: map[string]cacheEntry{
			"live": {Body: "ok", StaleUntil: time.Now().Add(time.Hour).UnixMilli()},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
	tempPath := filepath.Join(dir, ".cache.json.123.tmp")
	if err := os.WriteFile(tempPath, []byte("partial"), 0o644); err != nil {
		t.Fatal(err)
	}
	cache, err := openCache(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cache.get("live"); !ok {
		t.Fatal("live cache entry was not loaded")
	}
	if _, err := os.Stat(tempPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale temp file was not removed: %v", err)
	}
}

func TestCacheClearPersistsImmediately(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	cache, err := openCache(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := cache.set("entry", cacheEntry{Body: "body"}, time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := cache.flush(); err != nil {
		t.Fatal(err)
	}
	if err := cache.clear(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openCache(path)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.size() != 0 {
		t.Fatalf("cache size after clear = %d, want 0", reopened.size())
	}
}

func TestCacheClearOverridesPendingDirtyWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	cache, err := openCache(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := cache.set("pending", cacheEntry{Body: "body"}, time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := cache.clear(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openCache(path)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.size() != 0 {
		t.Fatalf("cache size after clear = %d, want 0", reopened.size())
	}
	time.Sleep(1100 * time.Millisecond)
	reopened, err = openCache(path)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.size() != 0 {
		t.Fatalf("cache size after delayed timer = %d, want 0", reopened.size())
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
