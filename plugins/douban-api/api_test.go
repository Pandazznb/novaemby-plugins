package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"path/filepath"
	"testing"

	"github.com/Mzxya/novaemby-plugins/sdk"
)

func TestStatusOnlyReturnsRecentSummaryAndLogStats(t *testing.T) {
	dir := t.TempDir()
	state, err := openStateWithLogs(filepath.Join(dir, "state.json"), filepath.Join(dir, "request-logs.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.close()
	cache, err := openCache(filepath.Join(dir, "cache.json"))
	if err != nil {
		t.Fatal(err)
	}
	for index := 0; index < recentRequestLimit+15; index++ {
		state.recordRequest("GET", "/test", 200, 0, "", "", requestLog{Action: "测试", Source: "Nova 刮削"}, true)
	}
	app := &application{settings: settings{apiPort: defaultAPIPort}, state: state, cache: cache}
	resp := app.handleStatus(&sdk.Request{})
	var payload struct {
		RecentRequests     []recentRequest `json:"recentRequests"`
		RequestLogTotal    int             `json:"requestLogTotal"`
		RequestLogCapacity int             `json:"requestLogCapacity"`
	}
	if err := json.Unmarshal(resp.Body, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.RecentRequests) != recentRequestLimit ||
		payload.RequestLogTotal != recentRequestLimit+15 ||
		payload.RequestLogCapacity != requestLogCapacity {
		t.Fatalf("status payload = %#v", payload)
	}
}

func TestLogsAPIValidatesAndPaginates(t *testing.T) {
	dir := t.TempDir()
	state, err := openStateWithLogs(filepath.Join(dir, "state.json"), filepath.Join(dir, "request-logs.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.close()
	for index := 0; index < 3; index++ {
		state.recordRequest("GET", "/test", 200+index, 0, "", "", requestLog{
			Action: "搜索豆瓣", Detail: "测试", Source: "Nova 刮削",
		}, true)
	}
	app := &application{state: state}
	resp := app.handleLogs(&sdk.Request{Query: url.Values{"limit": {"2"}, "offset": {"1"}}})
	if resp.Status != 200 {
		t.Fatalf("logs status = %d, body = %s", resp.Status, resp.Body)
	}
	var page requestLogPage
	if err := json.Unmarshal(resp.Body, &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 3 || len(page.Items) != 2 || page.Items[0].Status != 201 {
		t.Fatalf("page = %#v", page)
	}
	resp = app.handleLogs(&sdk.Request{Query: url.Values{"limit": {"999"}}})
	if resp.Status != 400 {
		t.Fatalf("invalid limit status = %d", resp.Status)
	}
}

func TestLogsAPIDefaultsToFiftyItems(t *testing.T) {
	dir := t.TempDir()
	state, err := openStateWithLogs(filepath.Join(dir, "state.json"), filepath.Join(dir, "request-logs.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.close()
	for index := 0; index < defaultLogPageSize+5; index++ {
		state.recordRequest("GET", "/test", http.StatusOK, 0, "", "", requestLog{Action: "测试"}, true)
	}
	app := &application{state: state}
	resp := app.handleLogs(&sdk.Request{})
	if resp.Status != http.StatusOK {
		t.Fatalf("logs status = %d, body = %s", resp.Status, resp.Body)
	}
	var page requestLogPage
	if err := json.Unmarshal(resp.Body, &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != defaultLogPageSize+5 || page.Limit != defaultLogPageSize || len(page.Items) != defaultLogPageSize {
		t.Fatalf("default page = %#v", page)
	}
}

func TestClearLogs(t *testing.T) {
	dir := t.TempDir()
	state, err := openStateWithLogs(filepath.Join(dir, "state.json"), filepath.Join(dir, "request-logs.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.close()
	state.recordRequest("GET", "/test", 200, 0, "", "", requestLog{Action: "测试"}, true)
	app := &application{state: state}
	if resp := app.handleClearLogs(&sdk.Request{}); resp.Status != 200 {
		t.Fatalf("clear status = %d", resp.Status)
	}
	page, err := state.queryRequests(requestLogFilter{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 0 || len(state.snapshot().RecentRequests) != 0 {
		t.Fatalf("logs remain after clear: %#v", page)
	}
}
