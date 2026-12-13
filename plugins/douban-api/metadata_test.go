package main

import (
	"testing"
)

func TestMetadataFromDouban(t *testing.T) {
	meta := metadataFromDouban(map[string]any{
		"id":             "1292052",
		"title":          "肖申克的救赎",
		"original_title": "The Shawshank Redemption",
		"year":           "1994",
		"intro":          "剧情简介",
		"rating": map[string]any{
			"value": 9.7,
		},
		"durations": []any{"142分钟"},
		"pubdate":   []any{"1994-09-10"},
		"genres":    []any{"剧情", "犯罪"},
		"countries": []any{"美国"},
		"pic": map[string]any{
			"large": "https://img3.doubanio.com/a.jpg",
		},
	}, "1292052")
	if meta == nil {
		t.Fatal("metadata is nil")
	}
	if meta.Name != "肖申克的救赎" || meta.OriginalTitle != "The Shawshank Redemption" {
		t.Fatalf("unexpected titles: %#v", meta)
	}
	if meta.ProductionYear != 1994 || meta.RuntimeMinutes != 142 {
		t.Fatalf("year=%d runtime=%d", meta.ProductionYear, meta.RuntimeMinutes)
	}
	if meta.CommunityRating == nil || *meta.CommunityRating != 9.7 {
		t.Fatalf("rating = %#v", meta.CommunityRating)
	}
	if meta.ProviderIDs["Douban"] != "1292052" {
		t.Fatalf("provider IDs = %#v", meta.ProviderIDs)
	}
	if len(meta.Images) != 1 || meta.Images[0].Type != "Primary" {
		t.Fatalf("images = %#v", meta.Images)
	}
}

func TestParseRuntimeMinutes(t *testing.T) {
	cases := map[string]int{
		"142分钟":    142,
		"2小时22分钟":  142,
		"2h 22min": 142,
		"":         0,
	}
	for value, expected := range cases {
		if got := parseRuntimeMinutes(value); got != expected {
			t.Errorf("parseRuntimeMinutes(%q) = %d, want %d", value, got, expected)
		}
	}
}
