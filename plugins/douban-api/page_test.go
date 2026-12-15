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
		"<th>代理节点</th>",
		`td class="provider"`,
		`item.providerName || item.provider || "-"`,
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
		"搜索操作、详情、路径或节点",
		"每页 200 条",
		`<option value="50" selected>每页 50 条</option>`,
		"数据代理测速",
		"检测全部节点",
		`id="proxyTestResults"`,
		`id="proxyTestSummary"`,
		"function renderProviderNodes(proxy)",
		"function renderProxyAttempts(attempts, fastestProvider)",
		"data.attempts",
		"provider-chips",
		"清空日志",
		"/api/douban-api/logs?",
		"logPrev",
		"logNext",
		"function loadLogs(resetOffset = false, queueIfBusy = false)",
		`Number($("logLimit").value || 50)`,
		"let logReloadQueued = false",
		"loadLogs(false, queueLogRefresh)",
		"loadLogs(true, true)",
		"setInterval(load, 5000)",
	} {
		if !strings.Contains(doubanPage, want) {
			t.Fatalf("doubanPage does not contain %q", want)
		}
	}
	if strings.Contains(doubanPage, "if (!logTotal) loadLogs()") {
		t.Fatal("request logs must refresh during status polling")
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
	if strings.Count(doubanPage, `id="clearLogs"`) != 1 {
		t.Fatal("doubanPage must contain exactly one clearLogs control")
	}
}

func TestManifestVersionMatchesRuntime(t *testing.T) {
	content, err := os.ReadFile("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Version       string `json:"version"`
		MemoryLimitMb int    `json:"memoryLimitMb"`
		Config        []struct {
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
	if manifest.MemoryLimitMb != 256 {
		t.Fatalf("manifest memoryLimitMb = %d, want 256", manifest.MemoryLimitMb)
	}
	if pluginMemorySoftLimit >= manifest.MemoryLimitMb<<20 {
		t.Fatalf("plugin memory soft limit = %d, hard limit = %d", pluginMemorySoftLimit, manifest.MemoryLimitMb<<20)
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
		values := make([]string, 0, len(field.Options))
		for _, option := range field.Options {
			values = append(values, option.Value)
		}
		want := "auto,custom,cmliussss-cdn-ali,cmliussss-cdn-tencent," +
			"cors-proxy-zwei,direct,server"
		if got := strings.Join(values, ","); got != want {
			t.Fatalf("doubanProxyMode options = %q, want %q", got, want)
		}
	}
	if !proxyFieldFound {
		t.Fatal("manifest is missing doubanProxyMode")
	}
}
