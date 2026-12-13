package main

import (
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Mzxya/novaemby-plugins/sdk"
)

func TestDescribeRequestSearch(t *testing.T) {
	req := &sdk.Request{
		Method: http.MethodGet,
		Path:   "/rexxar/api/v2/search/subjects",
		Route:  "/rexxar/api/v2/search/subjects",
		Query:  url.Values{"q": {"黑岛监狱"}, "type": {"tv"}},
		Header: http.Header{"User-Agent": {"Infuse/8.0"}},
	}
	info := describeRequest(req)
	if info.Action != "搜索豆瓣" {
		t.Fatalf("action = %q", info.Action)
	}
	if !strings.Contains(info.Detail, "黑岛监狱") || !strings.Contains(info.Detail, "剧集") {
		t.Fatalf("detail = %q", info.Detail)
	}
	if !strings.Contains(info.Source, "Nova 刮削") || !strings.Contains(info.Source, "Infuse") {
		t.Fatalf("source = %q", info.Source)
	}
}

func TestDescribeRequestDetail(t *testing.T) {
	req := &sdk.Request{
		Method: http.MethodGet,
		Path:   "/rexxar/api/v2/movie/20438962",
		Route:  "/rexxar/api/v2/movie/{id}",
		Params: map[string]string{"id": "20438962"},
	}
	info := describeRequest(req)
	if info.Action != "获取电影详情" || !strings.Contains(info.Detail, "20438962") {
		t.Fatalf("info = %#v", info)
	}
}

func TestAdminPollingIsCountedButHiddenFromRecent(t *testing.T) {
	state, err := openState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.close()

	state.recordRequest(http.MethodGet, "/api/douban-api/status", http.StatusOK, 0, "", "", requestLog{
		Action: "读取管理页状态",
		Detail: "后台自动刷新",
		Source: "管理页",
	}, shouldShowInRecent(http.MethodGet, "/api/douban-api/status"))
	state.recordRequest(http.MethodGet, "/rexxar/api/v2/search/subjects", http.StatusOK, time.Millisecond, "hit", "", requestLog{
		Action: "搜索豆瓣",
		Detail: "“黑岛监狱”",
		Source: "Nova 刮削",
	}, shouldShowInRecent(http.MethodGet, "/rexxar/api/v2/search/subjects"))

	snapshot := state.snapshot()
	if snapshot.Counters.HTTPRequests != 2 {
		t.Fatalf("httpRequests = %d", snapshot.Counters.HTTPRequests)
	}
	if len(snapshot.RecentRequests) != 1 {
		t.Fatalf("recent requests = %#v", snapshot.RecentRequests)
	}
	if got := snapshot.RecentRequests[0].Action; got != "搜索豆瓣" {
		t.Fatalf("action = %q", got)
	}
}

func TestRecordMetadataOutcome(t *testing.T) {
	state, err := openState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.close()

	state.recordMetadata("电影《大山里的孩子》 (2018)", http.StatusOK, time.Second, "")
	snapshot := state.snapshot()
	if snapshot.Counters.HTTPRequests != 0 {
		t.Fatalf("metadata must not increment httpRequests: %d", snapshot.Counters.HTTPRequests)
	}
	if len(snapshot.RecentRequests) != 1 || snapshot.RecentRequests[0].Action != "元数据补全" {
		t.Fatalf("recent requests = %#v", snapshot.RecentRequests)
	}
}
