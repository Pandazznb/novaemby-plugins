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
		Header: http.Header{
			"User-Agent": {"Infuse/8.0"},
			"Referer":    {"https://example.com/library"},
		},
		RemoteAddr: "203.0.113.10:54321",
	}
	info := describeRequest(req)
	if info.Action != "搜索豆瓣" {
		t.Fatalf("action = %q", info.Action)
	}
	if !strings.Contains(info.Detail, "黑岛监狱") || !strings.Contains(info.Detail, "剧集") {
		t.Fatalf("detail = %q", info.Detail)
	}
	if info.Source != "Nova 刮削" {
		t.Fatalf("source = %q", info.Source)
	}
}

func TestDescribeSourceOnlyUsesBusinessCategory(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{path: "/api/douban-api/status", want: "管理页"},
		{path: "/rexxar/api/v2/movie/20438962", want: "Nova 刮削"},
		{path: "/subject/20438962", want: "Nova 刮削"},
		{path: "/image-proxy", want: "Nova 刮削"},
		{path: "/custom/endpoint", want: "插件调用"},
	}
	for _, test := range tests {
		req := &sdk.Request{
			Path:       test.path,
			Header:     http.Header{"User-Agent": {"VidHub/1.0"}},
			RemoteAddr: "198.51.100.20:4321",
		}
		if got := describeSource(req); got != test.want {
			t.Fatalf("describeSource(%q) = %q, want %q", test.path, got, test.want)
		}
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

	state.recordMetadata("电影《大山里的孩子》 (2018)", metadataFound, http.StatusOK, time.Second, "")
	state.recordMetadata("电影《不存在》 (2020)", metadataUnmatched, http.StatusNotFound, time.Second, "未匹配：未找到可信豆瓣条目")
	state.recordMetadata("电影《无标题》", metadataUnrecognized, http.StatusUnprocessableEntity, time.Second, "未识别：缺少可用标题或有效 ID")
	state.recordMetadata("电影《请求失败》", metadataFailed, http.StatusBadGateway, time.Second, "豆瓣上游请求失败")
	snapshot := state.snapshot()
	if snapshot.Counters.HTTPRequests != 0 {
		t.Fatalf("metadata must not increment httpRequests: %d", snapshot.Counters.HTTPRequests)
	}
	if snapshot.Counters.MetadataFound != 1 || snapshot.Counters.MetadataUnmatched != 1 ||
		snapshot.Counters.MetadataUnrecognized != 1 || snapshot.Counters.MetadataFailed != 1 ||
		snapshot.Counters.MetadataErrors != 1 {
		t.Fatalf("metadata counters = %#v", snapshot.Counters)
	}
	if len(snapshot.RecentRequests) != 4 || snapshot.RecentRequests[0].Action != "元数据补全" {
		t.Fatalf("recent requests = %#v", snapshot.RecentRequests)
	}
	if snapshot.RecentRequests[1].Outcome != string(metadataUnmatched) ||
		snapshot.RecentRequests[2].Outcome != string(metadataUnrecognized) ||
		snapshot.RecentRequests[3].Outcome != string(metadataFailed) {
		t.Fatalf("recent metadata outcomes = %#v", snapshot.RecentRequests)
	}
}
