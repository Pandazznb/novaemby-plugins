package main

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestRequestLogPersistsBeyondRecentWindowAndReloads(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	logPath := filepath.Join(dir, "request-logs.jsonl")
	state, err := openStateWithLogs(path, logPath)
	if err != nil {
		t.Fatal(err)
	}
	for index := 0; index < recentRequestLimit+10; index++ {
		time.Sleep(time.Millisecond)
		state.recordRequest("GET", "/test", 200, time.Duration(index), "", "", requestLog{
			Action: "测试请求", Detail: "记录 " + string(rune('A'+index%26)),
		}, true)
	}
	if err := state.close(); err != nil {
		t.Fatal(err)
	}

	state, err = openStateWithLogs(path, logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer state.close()
	page, err := state.queryRequests(requestLogFilter{Limit: maxLogPageSize})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != recentRequestLimit+10 {
		t.Fatalf("persisted logs = %d, want %d", page.Total, recentRequestLimit+10)
	}
	if len(state.snapshot().RecentRequests) > recentRequestLimit {
		t.Fatalf("recent window must stay bounded: %d", len(state.snapshot().RecentRequests))
	}
}

func TestRequestLogConcurrentAppend(t *testing.T) {
	store, err := openRequestLog(filepath.Join(t.TempDir(), "request-logs.jsonl"), 200)
	if err != nil {
		t.Fatal(err)
	}
	const writers, perWriter = 8, 20
	var wg sync.WaitGroup
	for writer := 0; writer < writers; writer++ {
		wg.Add(1)
		go func(writer int) {
			defer wg.Done()
			for index := 0; index < perWriter; index++ {
				if err := store.append(recentRequest{At: int64(writer*perWriter + index + 1), Status: 200}); err != nil {
					t.Errorf("append: %v", err)
				}
			}
		}(writer)
	}
	wg.Wait()
	if err := store.flush(); err != nil {
		t.Fatal(err)
	}
	page, err := store.query(requestLogFilter{Limit: maxLogPageSize})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != writers*perWriter {
		t.Fatalf("concurrent records = %d, want %d", page.Total, writers*perWriter)
	}
}

func TestRequestLogQueryFiltersAndPagesNewestFirst(t *testing.T) {
	store, err := openRequestLog(filepath.Join(t.TempDir(), "request-logs.jsonl"), 20)
	if err != nil {
		t.Fatal(err)
	}
	entries := []recentRequest{
		{At: 1, Action: "搜索豆瓣", Detail: "“黑岛监狱”", Source: "Nova 刮削", Status: 200, Cache: "hit"},
		{At: 2, Action: "获取电影详情", Detail: "豆瓣 ID 1", Source: "Nova 刮削", Status: 429},
		{At: 3, Action: "读取管理页状态", Detail: "后台刷新", Source: "管理页", Status: 200},
		{At: 4, Action: "搜索豆瓣", Detail: "“不存在”", Source: "Nova 刮削", Status: 404},
	}
	for _, entry := range entries {
		if err := store.append(entry); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.flush(); err != nil {
		t.Fatal(err)
	}
	page, _ := store.query(requestLogFilter{Query: "豆瓣", Source: "Nova 刮削", Limit: 1})
	if page.Total != 3 || len(page.Items) != 1 || page.Items[0].At != 4 {
		t.Fatalf("page = %#v", page)
	}
	page, _ = store.query(requestLogFilter{Query: "豆瓣", Source: "Nova 刮削", Limit: 1, Offset: 1})
	if len(page.Items) != 1 || page.Items[0].At != 2 {
		t.Fatalf("second page = %#v", page)
	}
	page, _ = store.query(requestLogFilter{Status: "error", Limit: 20})
	if page.Total != 2 || page.Items[0].At != 4 || page.Items[1].At != 2 {
		t.Fatalf("error filter = %#v", page)
	}
	page, _ = store.query(requestLogFilter{Status: "hit", Limit: 20})
	if page.Total != 1 || page.Items[0].At != 1 {
		t.Fatalf("cache filter = %#v", page)
	}
}

func TestRequestLogQuerySearchesProviderIDAndName(t *testing.T) {
	store, err := openRequestLog(filepath.Join(t.TempDir(), "request-logs.jsonl"), 20)
	if err != nil {
		t.Fatal(err)
	}
	entries := []recentRequest{
		{
			At: 1, Action: "搜索豆瓣", Source: "Nova 刮削",
			Provider: string(providerCmliussssAli), ProviderName: providerLabel(providerCmliussssAli),
			Status: 200,
		},
		{
			At: 2, Action: "获取电影详情", Source: "Nova 刮削",
			Provider: string(providerDirect), ProviderName: providerLabel(providerDirect),
			Status: 200,
		},
	}
	for _, entry := range entries {
		if err := store.append(entry); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.flush(); err != nil {
		t.Fatal(err)
	}

	for _, query := range []string{string(providerCmliussssAli), "阿里云"} {
		page, err := store.query(requestLogFilter{Query: query, Limit: 20})
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != 1 || page.Items[0].At != 1 ||
			page.Items[0].Provider != string(providerCmliussssAli) {
			t.Fatalf("provider query %q = %#v", query, page)
		}
	}
	page, err := store.query(requestLogFilter{Query: "直连", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || page.Items[0].At != 2 {
		t.Fatalf("provider name query = %#v", page)
	}
}

func TestRequestLogLoadsLegacyEntriesWithoutProvider(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "request-logs.jsonl")
	body := `{"at":1,"action":"旧请求","source":"Nova 刮削","method":"GET","path":"/old","status":200}
{"at":2,"action":"搜索豆瓣","source":"Nova 刮削","provider":"cmliussss-cdn-tencent","providerName":"豆瓣 CDN By CMLiussss（腾讯云）","method":"GET","path":"/new","status":200}
`
	if err := os.WriteFile(logPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := openRequestLog(logPath, 20)
	if err != nil {
		t.Fatal(err)
	}
	page, err := store.query(requestLogFilter{Query: "旧请求", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || page.Items[0].Provider != "" || page.Items[0].ProviderName != "" {
		t.Fatalf("legacy entry = %#v", page)
	}
	page, err = store.query(requestLogFilter{Query: "腾讯云", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || page.Items[0].Provider != string(providerCmliussssTencent) {
		t.Fatalf("new entry = %#v", page)
	}
}

func TestRequestLogCorruptLineAndCapacityTrim(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "request-logs.jsonl")
	body := `not-json
{"at":1,"method":"GET","path":"/one","status":200}
{"at":2,"method":"GET","path":"/two","status":200}
{"at":3,"method":"GET","path":"/three","status":200}
{"at":4,"method":"GET","path":"/four","status":200}
{"at":5,"method":"GET","path":"/five","status":200}
{"at":6,"method":"GET","path":"/six","status":200}
`
	if err := os.WriteFile(logPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := openRequestLog(logPath, 5)
	if err != nil {
		t.Fatal(err)
	}
	page, _ := store.query(requestLogFilter{Limit: 20})
	if page.Total != 2 || page.Items[0].At != 6 || page.Items[1].At != 5 {
		t.Fatalf("trimmed logs = %#v", page)
	}
	reloaded, err := openRequestLog(logPath, 5)
	if err != nil {
		t.Fatal(err)
	}
	page, _ = reloaded.query(requestLogFilter{Limit: 20})
	if page.Total != 2 || page.Items[0].At != 6 || page.Items[1].At != 5 {
		t.Fatalf("compacted log lines = %#v", page)
	}
}

func TestRequestLogCapacityUsesHysteresis(t *testing.T) {
	store, err := openRequestLog(filepath.Join(t.TempDir(), "request-logs.jsonl"), 10)
	if err != nil {
		t.Fatal(err)
	}
	for index := 1; index <= 11; index++ {
		if err := store.append(recentRequest{At: int64(index), Status: 200}); err != nil {
			t.Fatal(err)
		}
	}
	if entries := store.loadedEntries(); entries != 4 {
		t.Fatalf("entries after trim = %d", entries)
	}
	for index := 12; index <= 16; index++ {
		if err := store.append(recentRequest{At: int64(index), Status: 200}); err != nil {
			t.Fatal(err)
		}
	}
	if entries := store.loadedEntries(); entries != 9 {
		t.Fatalf("stores below capacity should not rewrite: %d", entries)
	}
	page, err := store.query(requestLogFilter{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 9 || page.Items[0].At != 16 || page.Items[8].At != 8 {
		t.Fatalf("entries and query after trim = %d, %#v", page.Total, page.Items)
	}
}

func TestRequestLogBatchesUntilFlush(t *testing.T) {
	path := filepath.Join(t.TempDir(), "request-logs.jsonl")
	store, err := openRequestLog(path, 20)
	if err != nil {
		t.Fatal(err)
	}
	for index := 1; index <= 3; index++ {
		if err := store.append(recentRequest{At: int64(index), Status: 200}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("request log should be buffered before flush, stat error = %v", err)
	}
	if err := store.close(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := openRequestLog(path, 20)
	if err != nil {
		t.Fatal(err)
	}
	page, err := reloaded.query(requestLogFilter{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 3 {
		t.Fatalf("flushed log entries = %d, want 3", page.Total)
	}
}

func TestRequestLogRetriesFailedFlush(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "request-logs.jsonl")
	store, err := openRequestLog(path, 20)
	if err != nil {
		t.Fatal(err)
	}
	blocker := filepath.Join(dir, "not-a-directory")
	if err := os.WriteFile(blocker, []byte("blocked"), 0o644); err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(blocker, "request-logs.jsonl")
	store.mu.Lock()
	store.path = path
	store.mu.Unlock()
	store.flushDelay = 20 * time.Millisecond
	if err := store.append(recentRequest{At: 1, Status: 200}); err != nil {
		t.Fatal(err)
	}
	if err := store.flush(); err == nil {
		t.Fatal("flush should fail when the parent path is a regular file")
	}
	store.mu.RLock()
	retryScheduled := store.timer != nil
	store.mu.RUnlock()
	if !retryScheduled {
		t.Fatal("failed flush should schedule a retry")
	}
	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(dir, "request-logs.jsonl")
	store.mu.Lock()
	store.path = path
	store.mu.Unlock()
	deadline := time.Now().Add(time.Second)
	for {
		if _, err := os.Stat(path); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("request log retry did not create the log file")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := store.close(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := openRequestLog(path, 20)
	if err != nil {
		t.Fatal(err)
	}
	page, err := reloaded.query(requestLogFilter{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 {
		t.Fatalf("retried log entries = %d, want 1", page.Total)
	}
}

func TestRecentRequestWindowIsBounded(t *testing.T) {
	state, err := openState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.close()
	for index := 0; index < recentRequestLimit+5; index++ {
		state.recordRequest("GET", "/test", 200, 0, "", "", requestLog{Action: "测试"}, true)
	}
	if got := len(state.recentRequests(500)); got != recentRequestLimit {
		t.Fatalf("recent request count = %d", got)
	}
}
