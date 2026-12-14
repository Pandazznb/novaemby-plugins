package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestDoubanPageShowsScraperAPIInstruction(t *testing.T) {
	for _, want := range []string{
		"设置 → 刮削 → 豆瓣 API 填写地址",
		"复制填写地址",
		"将上面的完整地址填入 Nova 的“设置 → 刮削 → 豆瓣 API”",
		"<th>操作</th>",
		"<th>详情</th>",
		"<th>来源</th>",
		"function sourceLabel(item)",
		"function requestStatus(item)",
		"number(counters.upstreamOk)",
		"number(counters.upstreamNotFound)",
		"id=\"upstreamRequestCount\"",
		"不含管理页轮询",
		"color-scheme: dark",
		"未找到",
		"失败",
		"请求日志",
		"搜索操作、详情或路径",
		"每页 200 条",
		`<option value="50" selected>每页 50 条</option>`,
		"清空日志",
		"/api/douban-api/logs?",
		"logPrev",
		"logNext",
		"function loadLogs(resetOffset = false)",
		`Number($("logLimit").value || 50)`,
	} {
		if !strings.Contains(doubanPage, want) {
			t.Fatalf("doubanPage does not contain %q", want)
		}
	}
	if strings.Contains(doubanPage, "counters.upstreamOK") {
		t.Fatal("doubanPage must read the upstreamOk counter with the exact JSON field name")
	}
	if strings.Contains(doubanPage, "counters.metadataErrors") {
		t.Fatal("doubanPage must not use the legacy mixed metadataErrors counter")
	}
	if strings.Contains(doubanPage, `id="metadataResults"`) {
		t.Fatal("doubanPage must not show the duplicated metadata result summary")
	}
	if strings.Contains(doubanPage, "真实失败") {
		t.Fatal("doubanPage must use the concise failure label")
	}
	if strings.Contains(doubanPage, "接口请求") || strings.Contains(doubanPage, `id="httpRequests"`) {
		t.Fatal("doubanPage must not show cumulative plugin requests including admin polling")
	}
	if strings.Contains(doubanPage, "escapeHTML(item.source") {
		t.Fatal("request log must not render the stored source verbatim")
	}
	if strings.Contains(doubanPage, "最多显示 30 条") {
		t.Fatal("request log must not be limited to 30 entries")
	}
}

func TestManifestVersionMatchesRuntime(t *testing.T) {
	content, err := os.ReadFile("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Version string `json:"version"`
		Config  []struct {
			Key     string `json:"key"`
			Type    string `json:"type"`
			Options []struct {
				Value string `json:"value"`
			} `json:"options"`
		} `json:"config"`
	}
	if err := json.Unmarshal(content, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Version != pluginVersion {
		t.Fatalf("manifest version = %q, runtime version = %q", manifest.Version, pluginVersion)
	}
	var proxyFieldFound bool
	for _, field := range manifest.Config {
		if field.Key == "apiPort" || field.Key == "apiBaseURL" {
			t.Fatalf("legacy config field %q should not be exposed", field.Key)
		}
		if field.Key != "doubanProxyMode" {
			continue
		}
		proxyFieldFound = true
		if field.Type != "select" {
			t.Fatalf("doubanProxyMode type = %q, want select", field.Type)
		}
		values := make(map[string]bool, len(field.Options))
		for _, option := range field.Options {
			values[option.Value] = true
		}
		for _, want := range []string{
			"auto", "direct", "server", "cors-proxy-zwei",
			"cmliussss-cdn-tencent", "cmliussss-cdn-ali", "custom",
		} {
			if !values[want] {
				t.Fatalf("doubanProxyMode is missing option %q", want)
			}
		}
	}
	if !proxyFieldFound {
		t.Fatal("manifest is missing doubanProxyMode")
	}
}
