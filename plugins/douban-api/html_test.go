package main

import (
	"strings"
	"testing"
)

func TestRenderDetailHTMLContainsNovaFields(t *testing.T) {
	html := renderDetailHTML(map[string]any{
		"title":     "肖申克的救赎",
		"year":      "1994",
		"type":      "movie",
		"cover_url": "https://img3.doubanio.com/a.jpg",
		"rating": map[string]any{
			"value": 9.7,
			"count": 3373061,
		},
		"intro":     "剧情简介",
		"directors": []any{map[string]any{"name": "弗兰克·德拉邦特"}},
		"actors":    []any{map[string]any{"name": "蒂姆·罗宾斯"}},
		"genres":    []any{"剧情", "犯罪"},
		"countries": []any{"美国"},
		"pubdate":   []any{"1994-09-10"},
		"durations": []any{"142分钟"},
	}, "1292052")

	for _, expected := range []string{
		`property="v:image"`,
		`property="v:average">9.7</strong>`,
		`property="v:votes">3373061</span>`,
		`property="v:summary">剧情简介</span>`,
		`rel="v:directedBy"`,
		`rel="v:actor"`,
		`property="v:genre">剧情</span>`,
		`data-id="1292052"`,
	} {
		if !strings.Contains(html, expected) {
			t.Errorf("HTML missing %q", expected)
		}
	}
	if strings.Contains(html, "%!s") || strings.Contains(html, "%!d") {
		t.Fatalf("HTML has an unresolved format verb: %s", html)
	}
}
