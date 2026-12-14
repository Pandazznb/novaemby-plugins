package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

var collectionNamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
var doubanIDPattern = regexp.MustCompile(`^\d+$`)
var imdbIDPattern = regexp.MustCompile(`(?i)^tt\d+$`)

func buildSearchURL(base string, query url.Values) (string, error) {
	q := strings.TrimSpace(query.Get("q"))
	if q == "" {
		return "", newHTTPError(400, "缺少 q 参数")
	}
	requested := strings.TrimSpace(query.Get("type"))
	if requested == "" {
		requested = "movie,tv"
	}
	types := make([]string, 0, 2)
	seen := map[string]bool{}
	for _, item := range strings.Split(requested, ",") {
		item = strings.TrimSpace(item)
		if (item == "movie" || item == "tv") && !seen[item] {
			seen[item] = true
			types = append(types, item)
		}
	}
	if len(types) == 0 {
		types = []string{"movie", "tv"}
	}
	count := parseIntClamp(query.Get("count"), 20, 1, 50)
	start := parseIntClamp(query.Get("start"), 0, 0, 1000)
	u, err := url.Parse(strings.TrimRight(base, "/") + "/rexxar/api/v2/search")
	if err != nil {
		return "", newHTTPError(500, "豆瓣上游地址无效")
	}
	params := u.Query()
	params.Set("q", q)
	params.Set("type", strings.Join(types, ","))
	params.Set("count", fmt.Sprint(count))
	params.Set("start", fmt.Sprint(start))
	u.RawQuery = params.Encode()
	return u.String(), nil
}

func buildDoubanProbeURL(base string) (string, error) {
	u, err := url.Parse(strings.TrimRight(base, "/") + "/rexxar/api/v2/subject/recent_hot/movie")
	if err != nil {
		return "", newHTTPError(http.StatusInternalServerError, "豆瓣上游地址无效")
	}
	params := u.Query()
	params.Set("start", "0")
	params.Set("limit", "1")
	params.Set("category", "热门")
	params.Set("type", "全部")
	u.RawQuery = params.Encode()
	return u.String(), nil
}

func buildCollectionURL(base, name string, query url.Values) (string, error) {
	if !collectionNamePattern.MatchString(name) {
		return "", newHTTPError(400, "非法的榜单名称")
	}
	count := parseIntClamp(query.Get("count"), 20, 1, 50)
	start := parseIntClamp(query.Get("start"), 0, 0, 1000)
	u, err := url.Parse(strings.TrimRight(base, "/") + "/rexxar/api/v2/subject_collection/" + url.PathEscape(name) + "/items")
	if err != nil {
		return "", newHTTPError(500, "豆瓣上游地址无效")
	}
	params := u.Query()
	params.Set("start", fmt.Sprint(start))
	params.Set("count", fmt.Sprint(count))
	u.RawQuery = params.Encode()
	return u.String(), nil
}

func normalizeSearchPayload(payload any) (map[string]any, error) {
	root, ok := payload.(map[string]any)
	if !ok || root == nil {
		return nil, fmt.Errorf("搜索接口返回格式异常")
	}
	subjectFields := map[string]any{}
	var items []any
	switch subjects := root["subjects"].(type) {
	case []any:
		items = subjects
	case map[string]any:
		for key, value := range subjects {
			subjectFields[key] = value
		}
		if list, ok := subjects["items"].([]any); ok {
			items = list
		}
	}
	if items == nil {
		if list, ok := root["items"].([]any); ok {
			items = list
		}
	}
	if items == nil {
		items = []any{}
	}
	out := make(map[string]any, len(root)+1)
	for key, value := range root {
		out[key] = value
	}
	subjectFields["items"] = items
	out["subjects"] = subjectFields
	out["items"] = items
	return out, nil
}

func toSuggestArray(payload any) []any {
	normalized, err := normalizeSearchPayload(payload)
	if err != nil {
		return []any{}
	}
	items, _ := firstNested(normalized, "subjects", "items").([]any)
	out := make([]any, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		obj, ok := item.(map[string]any)
		if !ok {
			continue
		}
		kind := stringValue(obj["target_type"])
		if kind != "movie" && kind != "tv" {
			continue
		}
		target := asObject(obj["target"])
		id := stringValue(obj["target_id"])
		if id == "" {
			id = stringValue(target["id"])
		}
		key := kind + ":" + id
		if id == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, obj)
	}
	return out
}

type imdbMeta struct {
	IMDBID       string `json:"imdb_id"`
	Type         string `json:"type"`
	Name         string `json:"name"`
	OriginalName string `json:"originalName"`
	ReleaseInfo  string `json:"releaseInfo"`
	Year         any    `json:"year"`
	Aliases      []any  `json:"aliases"`
}

func (m imdbMeta) titles() []string {
	raw := []any{m.Name, m.OriginalName}
	raw = append(raw, m.Aliases...)
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if title := normalizeTitle(stringValue(item)); title != "" {
			out = append(out, title)
		}
	}
	return out
}

func selectImdbCandidate(items []any, meta imdbMeta) map[string]any {
	expectedType := "movie"
	if meta.Type == "series" {
		expectedType = "tv"
	}
	expectedTitles := meta.titles()
	expectedYear := yearFrom(meta.Year)
	if expectedYear == 0 {
		expectedYear = yearFrom(meta.ReleaseInfo)
	}

	var best map[string]any
	bestScore := 0
	for _, item := range toSuggestArray(map[string]any{"items": items}) {
		obj := asObject(item)
		kind := stringValue(obj["target_type"])
		if kind != expectedType {
			continue
		}
		target := asObject(obj["target"])
		title := normalizeTitle(firstNonEmpty(stringValue(target["title"]), stringValue(obj["title"])))
		year := yearFrom(firstNonEmpty(stringValue(target["year"]), stringValue(obj["year"])))
		score := 1
		for _, expected := range expectedTitles {
			if title != "" && title == expected {
				score += 8
				break
			}
			if title != "" && (strings.Contains(expected, title) || strings.Contains(title, expected)) {
				score += 3
				break
			}
		}
		if year != 0 && expectedYear != 0 && year == expectedYear {
			score += 5
		}
		if best == nil || score > bestScore {
			best, bestScore = obj, score
		}
	}
	return best
}

func candidateDoubanID(candidate map[string]any) string {
	target := asObject(candidate["target"])
	id := firstNonEmpty(stringValue(candidate["target_id"]), stringValue(target["id"]))
	if !doubanIDPattern.MatchString(id) {
		return ""
	}
	return id
}

func parseJSONBody(body []byte) (any, error) {
	var payload any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("豆瓣上游返回了非 JSON 内容")
	}
	return payload, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
