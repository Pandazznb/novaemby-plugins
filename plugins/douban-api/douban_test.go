package main

import (
	"net/url"
	"testing"
)

func TestBuildSearchURLClampsParameters(t *testing.T) {
	target, err := buildSearchURL("https://m.douban.com", url.Values{
		"q":     {"肖申克"},
		"count": {"999"},
		"start": {"-1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	if got := parsed.Path; got != "/rexxar/api/v2/search" {
		t.Fatalf("path = %q", got)
	}
	query := parsed.Query()
	if query.Get("q") != "肖申克" || query.Get("count") != "50" || query.Get("start") != "0" || query.Get("type") != "movie,tv" {
		t.Fatalf("unexpected query: %s", parsed.RawQuery)
	}
}

func TestBuildSearchURLRequiresQuery(t *testing.T) {
	if _, err := buildSearchURL("https://m.douban.com", url.Values{}); err == nil {
		t.Fatal("expected an error")
	}
}

func TestBuildCollectionURLRejectsTraversal(t *testing.T) {
	if _, err := buildCollectionURL("https://m.douban.com", "../bad", url.Values{}); err == nil {
		t.Fatal("expected an error")
	}
	target, err := buildCollectionURL("https://m.douban.com", "tv_domestic", url.Values{"count": {"10"}})
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(target)
	if parsed.Path != "/rexxar/api/v2/subject_collection/tv_domestic/items" {
		t.Fatalf("path = %q", parsed.Path)
	}
}

func TestNormalizeSearchPayload(t *testing.T) {
	payload, err := normalizeSearchPayload(map[string]any{
		"subjects": map[string]any{
			"target_name": "电影",
			"items":       []any{map[string]any{"target_id": "2"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	subjects := asObject(payload["subjects"])
	if subjects["target_name"] != "电影" {
		t.Fatalf("target_name = %#v", subjects["target_name"])
	}
	items, _ := subjects["items"].([]any)
	rootItems, _ := payload["items"].([]any)
	if len(items) != 1 || len(rootItems) != 1 {
		t.Fatalf("items=%d rootItems=%d", len(items), len(rootItems))
	}
}

func TestToSuggestArrayFiltersAndDeduplicates(t *testing.T) {
	items := toSuggestArray(map[string]any{
		"subjects": map[string]any{
			"items": []any{
				map[string]any{"target_id": "1", "target_type": "movie", "target": map[string]any{"id": "1", "title": "电影"}},
				map[string]any{"target_id": "2", "target_type": "topic", "target": map[string]any{"id": "2", "title": "讨论"}},
				map[string]any{"target_id": "1", "target_type": "movie", "target": map[string]any{"id": "1", "title": "电影"}},
				map[string]any{"target_id": "3", "target_type": "tv", "target": map[string]any{"id": "3", "title": "剧集"}},
			},
		},
	})
	if len(items) != 2 {
		t.Fatalf("len(items) = %d", len(items))
	}
	if stringValue(asObject(items[0])["target_id"]) != "1" || stringValue(asObject(items[1])["target_id"]) != "3" {
		t.Fatalf("unexpected items: %#v", items)
	}
}

func TestSelectIMDbCandidate(t *testing.T) {
	selected := selectImdbCandidate([]any{
		map[string]any{"target_id": "111", "target_type": "movie", "target": map[string]any{"title": "The Shawshank Redemption", "year": "1980"}},
		map[string]any{"target_id": "222", "target_type": "movie", "target": map[string]any{"title": "The Shawshank Redemption", "year": "1994"}},
		map[string]any{"target_id": "333", "target_type": "tv", "target": map[string]any{"title": "The Shawshank Redemption", "year": "1994"}},
	}, imdbMeta{
		Type:        "movie",
		Name:        "The Shawshank Redemption",
		ReleaseInfo: "1994",
	})
	if got := candidateDoubanID(selected); got != "222" {
		t.Fatalf("selected ID = %q", got)
	}
}

func TestImageURLWhitelist(t *testing.T) {
	cases := map[string]bool{
		"https://img3.doubanio.com/a.jpg":       true,
		"https://movie.douban.com/a.jpg":        true,
		"https://douban.com.evil.example/a.jpg": false,
		"file:///etc/passwd":                    false,
		"http://127.0.0.1/image.jpg":            false,
	}
	for target, expected := range cases {
		if got := isAllowedImageURL(target); got != expected {
			t.Errorf("isAllowedImageURL(%q) = %v, want %v", target, got, expected)
		}
	}
}
