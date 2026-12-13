package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type cacheResult struct {
	entry cacheEntry
	state string
}

func (a *application) getCachedResource(
	ctx context.Context,
	key string,
	ttl time.Duration,
	accept string,
	loader func(context.Context, string) (cacheEntry, error),
) (cacheResult, error) {
	_, _, cache, state, _ := a.runtime()
	entry, exists := cache.get(key)
	now := time.Now()
	if exists && cache.fresh(entry, now) {
		state.addCounter(func(s *counters) { s.CacheHits++ })
		return cacheResult{entry: entry, state: "hit"}, nil
	}
	if until, reason, _ := state.cooldown(); !until.IsZero() {
		if exists {
			state.addCounter(func(s *counters) { s.StaleHits++ })
			return cacheResult{entry: entry, state: "stale"}, nil
		}
		return cacheResult{}, &httpError{
			status:     http.StatusServiceUnavailable,
			message:    "豆瓣上游正在冷却且没有可用缓存：" + reason,
			retryAfter: time.Until(until),
		}
	}
	state.addCounter(func(s *counters) { s.CacheMisses++ })
	fresh, err := loader(ctx, accept)
	if err == nil {
		if saveErr := cache.set(key, fresh, ttl); saveErr != nil {
			// A cache write failure must not discard a valid upstream response.
			_ = saveErr
		}
		if saved, ok := cache.get(key); ok {
			return cacheResult{entry: saved, state: "miss"}, nil
		}
		return cacheResult{entry: fresh, state: "miss"}, nil
	}
	if exists {
		state.addCounter(func(s *counters) { s.StaleHits++ })
		return cacheResult{entry: entry, state: "stale"}, nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return cacheResult{}, &httpError{status: http.StatusGatewayTimeout, message: "请求已取消或超时"}
	}
	return cacheResult{}, err
}

func (a *application) getSearch(ctx context.Context, query url.Values) (cacheResult, error) {
	cfg, _, _, _, _ := a.runtime()
	target, err := buildSearchURL(cfg.upstreamBase, query)
	if err != nil {
		return cacheResult{}, err
	}
	return a.getCachedResource(ctx, "search-v2:"+target, searchTTL, "application/json",
		func(ctx context.Context, accept string) (cacheEntry, error) {
			_, _, _, _, upstream := a.runtime()
			result, err := upstream.fetch(ctx, target, accept)
			if err != nil {
				return cacheEntry{}, err
			}
			payload, err := parseJSONBody(result.body)
			if err != nil {
				return cacheEntry{}, err
			}
			normalized, err := normalizeSearchPayload(payload)
			if err != nil {
				return cacheEntry{}, err
			}
			body, err := json.Marshal(normalized)
			if err != nil {
				return cacheEntry{}, err
			}
			return cacheEntry{Body: string(body), ContentType: "application/json; charset=utf-8"}, nil
		})
}

func (a *application) getDetail(ctx context.Context, id, requestedType string) (cacheResult, error) {
	if !doubanIDPattern.MatchString(id) {
		return cacheResult{}, newHTTPError(http.StatusBadRequest, "豆瓣条目 ID 无效")
	}
	if requestedType != "" && requestedType != "movie" && requestedType != "tv" {
		return cacheResult{}, newHTTPError(http.StatusBadRequest, "豆瓣条目类型无效")
	}
	cfg, _, _, _, _ := a.runtime()
	key := "detail-v2:" + firstNonEmpty(requestedType, "auto") + ":" + id
	return a.getCachedResource(ctx, key, detailTTL, "application/json",
		func(ctx context.Context, accept string) (cacheEntry, error) {
			_, _, _, _, upstream := a.runtime()
			types := []string{requestedType}
			if requestedType == "" {
				types = []string{"movie", "tv"}
			}
			var lastErr error
			for _, kind := range types {
				target := cfg.upstreamBase + "/rexxar/api/v2/" + kind + "/" + url.PathEscape(id)
				result, err := upstream.fetch(ctx, target, accept)
				if err != nil {
					lastErr = err
					var he *httpError
					if errors.As(err, &he) && he.status == http.StatusNotFound {
						continue
					}
					return cacheEntry{}, err
				}
				payload, err := parseJSONBody(result.body)
				if err != nil {
					return cacheEntry{}, err
				}
				obj, ok := payload.(map[string]any)
				if !ok {
					return cacheEntry{}, fmt.Errorf("豆瓣详情接口返回格式异常")
				}
				if stringValue(obj["type"]) == "" {
					obj["type"] = kind
				}
				body, err := json.Marshal(obj)
				if err != nil {
					return cacheEntry{}, err
				}
				return cacheEntry{
					Body:        string(body),
					ContentType: "application/json; charset=utf-8",
					SubjectType: kind,
				}, nil
			}
			if lastErr != nil {
				return cacheEntry{}, lastErr
			}
			return cacheEntry{}, newHTTPError(http.StatusNotFound, "豆瓣条目不存在")
		})
}

func (a *application) getCollection(ctx context.Context, name string, query url.Values) (cacheResult, error) {
	cfg, _, _, _, _ := a.runtime()
	target, err := buildCollectionURL(cfg.upstreamBase, name, query)
	if err != nil {
		return cacheResult{}, err
	}
	return a.getCachedResource(ctx, "collection:"+target, collectionTTL, "application/json",
		func(ctx context.Context, accept string) (cacheEntry, error) {
			_, _, _, _, upstream := a.runtime()
			result, err := upstream.fetch(ctx, target, accept)
			if err != nil {
				return cacheEntry{}, err
			}
			if _, err := parseJSONBody(result.body); err != nil {
				return cacheEntry{}, err
			}
			contentType := result.contentType
			if contentType == "" {
				contentType = "application/json; charset=utf-8"
			}
			return cacheEntry{Body: string(result.body), ContentType: contentType}, nil
		})
}

func (a *application) getIMDbDetail(ctx context.Context, imdbID string) (cacheResult, error) {
	imdbID = strings.ToLower(strings.TrimSpace(imdbID))
	if !imdbIDPattern.MatchString(imdbID) {
		return cacheResult{}, newHTTPError(http.StatusBadRequest, "IMDb ID 无效")
	}
	return a.getCachedResource(ctx, "imdb-v2:"+imdbID, detailTTL, "application/json",
		func(ctx context.Context, accept string) (cacheEntry, error) {
			meta, err := a.fetchIMDbMeta(ctx, imdbID)
			if err != nil {
				var he *httpError
				if errors.As(err, &he) && he.status == http.StatusNotFound {
					return cacheEntry{}, newHTTPError(http.StatusNotFound, "未找到 IMDb 条目")
				}
				return cacheEntry{}, err
			}
			query := url.Values{}
			query.Set("q", firstNonEmpty(meta.Name, meta.OriginalName))
			query.Set("type", map[string]string{"series": "tv", "movie": "movie"}[meta.Type])
			query.Set("count", "20")
			search, err := a.getSearch(ctx, query)
			if err != nil {
				return cacheEntry{}, err
			}
			payload, err := parseJSONBody([]byte(search.entry.Body))
			if err != nil {
				return cacheEntry{}, err
			}
			selected := selectImdbCandidate(toSuggestArray(payload), meta)
			if selected == nil {
				return cacheEntry{}, newHTTPError(http.StatusNotFound, "未找到 IMDb 对应的豆瓣条目")
			}
			id := candidateDoubanID(selected)
			if id == "" {
				return cacheEntry{}, newHTTPError(http.StatusNotFound, "豆瓣条目 ID 无效")
			}
			kind := stringValue(selected["target_type"])
			detail, err := a.getDetail(ctx, id, kind)
			if err != nil {
				return cacheEntry{}, err
			}
			return detail.entry, nil
		})
}

func (a *application) fetchIMDbMeta(ctx context.Context, imdbID string) (imdbMeta, error) {
	cfg, client, _, _, _ := a.runtime()
	var lastErr error
	for _, kind := range []string{"movie", "series"} {
		reqCtx, cancel := context.WithTimeout(ctx, cfg.requestTimeout)
		target := "https://v3-cinemeta.strem.io/meta/" + kind + "/" + url.PathEscape(imdbID) + ".json"
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, target, nil)
		if err != nil {
			cancel()
			return imdbMeta{}, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "api-client/1 com.douban.frodo/7.22.0")
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			lastErr = err
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		_ = resp.Body.Close()
		cancel()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode == http.StatusNotFound {
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("IMDb 元数据上游返回 HTTP %d", resp.StatusCode)
			continue
		}
		var payload struct {
			Meta imdbMeta `json:"meta"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			lastErr = err
			continue
		}
		if payload.Meta.IMDBID != "" {
			return payload.Meta, nil
		}
	}
	if lastErr == nil {
		lastErr = newHTTPError(http.StatusNotFound, "未找到 IMDb 条目")
	}
	return imdbMeta{}, lastErr
}

func (a *application) searchAndDetail(ctx context.Context, name, originalName, kind string, year int) (map[string]any, error) {
	query := url.Values{}
	query.Set("q", firstNonEmpty(name, originalName))
	query.Set("type", kind)
	query.Set("count", "20")
	search, err := a.getSearch(ctx, query)
	if err != nil {
		return nil, err
	}
	payload, err := parseJSONBody([]byte(search.entry.Body))
	if err != nil {
		return nil, err
	}
	meta := imdbMeta{Name: name, OriginalName: originalName, Year: year}
	if kind == "tv" {
		meta.Type = "series"
	} else {
		meta.Type = "movie"
	}
	selected := selectImdbCandidate(toSuggestArray(payload), meta)
	if selected == nil {
		return nil, nil
	}
	id := candidateDoubanID(selected)
	if id == "" {
		return nil, nil
	}
	detail, err := a.getDetail(ctx, id, stringValue(selected["target_type"]))
	if err != nil {
		return nil, err
	}
	payload, err = parseJSONBody([]byte(detail.entry.Body))
	if err != nil {
		return nil, err
	}
	obj, ok := payload.(map[string]any)
	if !ok || obj == nil {
		return nil, fmt.Errorf("豆瓣详情接口返回格式异常")
	}
	return obj, nil
}
