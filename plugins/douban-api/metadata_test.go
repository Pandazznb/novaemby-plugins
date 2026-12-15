package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Mzxya/novaemby-plugins/sdk"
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

func TestMetadataClassifiesOutcomes(t *testing.T) {
	tests := []struct {
		name string
		req  *sdk.MetadataRequest
		path string
		code int
		body string
		want metadataOutcome
	}{
		{
			name: "found",
			req: &sdk.MetadataRequest{
				Type:        "Movie",
				ProviderIDs: map[string]string{"Douban": "123"},
			},
			path: "/rexxar/api/v2/movie/123",
			code: http.StatusOK,
			body: `{"id":"123","title":"测试电影"}`,
			want: metadataFound,
		},
		{
			name: "unmatched search",
			req: &sdk.MetadataRequest{
				Type: "Movie",
				Name: "不存在的电影",
			},
			path: "/rexxar/api/v2/search",
			code: http.StatusOK,
			body: `{"subjects":{"items":[]}}`,
			want: metadataUnmatched,
		},
		{
			name: "unmatched explicit id",
			req: &sdk.MetadataRequest{
				Type:        "Movie",
				ProviderIDs: map[string]string{"Douban": "404"},
			},
			path: "/rexxar/api/v2/movie/404",
			code: http.StatusNotFound,
			body: `{"error":"not found"}`,
			want: metadataUnmatched,
		},
		{
			name: "unrecognized",
			req: &sdk.MetadataRequest{
				Type: "Movie",
			},
			want: metadataUnrecognized,
		},
		{
			name: "failed",
			req: &sdk.MetadataRequest{
				Type:        "Movie",
				ProviderIDs: map[string]string{"Douban": "500"},
			},
			path: "/rexxar/api/v2/movie/500",
			code: http.StatusInternalServerError,
			body: `{"error":"upstream failed"}`,
			want: metadataFailed,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if test.path == "" {
					t.Fatalf("unexpected upstream request: %s", r.URL.String())
				}
				if r.URL.Path != test.path {
					t.Fatalf("request path = %q, want %q", r.URL.Path, test.path)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(test.code)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()

			app := newTestApplication(t, server.URL)
			defer app.state.close()
			app.client = server.Client()
			test.req.Context = context.Background()

			meta, err := app.metadata(nil, test.req)
			if test.want == metadataFound {
				if err != nil || meta == nil || meta.Name != "测试电影" {
					t.Fatalf("metadata = %#v, err = %v", meta, err)
				}
			} else if test.want == metadataFailed {
				if err == nil || meta != nil {
					t.Fatalf("metadata = %#v, err = %v", meta, err)
				}
			} else if err != nil || meta != nil {
				t.Fatalf("metadata = %#v, err = %v", meta, err)
			}

			snapshot := app.state.snapshot()
			counters := snapshot.Counters
			if counters.MetadataCalls != 1 {
				t.Fatalf("metadataCalls = %d", counters.MetadataCalls)
			}
			switch test.want {
			case metadataFound:
				if counters.MetadataFound != 1 {
					t.Fatalf("counters = %#v", counters)
				}
			case metadataUnmatched:
				if counters.MetadataUnmatched != 1 || counters.MetadataErrors != 0 {
					t.Fatalf("counters = %#v", counters)
				}
			case metadataUnrecognized:
				if counters.MetadataUnrecognized != 1 || counters.MetadataErrors != 0 {
					t.Fatalf("counters = %#v", counters)
				}
			case metadataFailed:
				if counters.MetadataFailed != 1 || counters.MetadataErrors != 1 {
					t.Fatalf("counters = %#v", counters)
				}
			}
			if len(snapshot.RecentRequests) != 1 || snapshot.RecentRequests[0].Outcome != string(test.want) {
				t.Fatalf("recent requests = %#v", snapshot.RecentRequests)
			}
			entry := snapshot.RecentRequests[0]
			wantProvider := string(providerDirect)
			wantProviderName := providerLabel(providerDirect)
			if test.want == metadataUnrecognized {
				wantProvider = ""
				wantProviderName = ""
			}
			if entry.Provider != wantProvider || entry.ProviderName != wantProviderName {
				t.Fatalf("provider = %q (%q), want %q (%q)",
					entry.Provider, entry.ProviderName, wantProvider, wantProviderName)
			}
		})
	}
}
