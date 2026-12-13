package main

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/Mzxya/novaemby-plugins/sdk"
)

func describeRequest(r *sdk.Request) requestLog {
	if r == nil {
		return requestLog{Action: "未知请求", Source: "未知来源"}
	}
	route := normalizedRoute(r.Route)
	if route == "" {
		route = normalizedRoute(r.Path)
	}

	info := requestLog{Source: describeSource(r)}
	switch {
	case route == "/j/subject_suggest":
		info.Action = "搜索建议"
		info.Detail = searchDetail(r.Query)
	case route == "/rexxar/api/v2/search/subjects":
		info.Action = "搜索豆瓣"
		info.Detail = searchDetail(r.Query)
	case strings.HasPrefix(route, "/rexxar/api/v2/movie/imdb/"), strings.HasPrefix(route, "/api/v2/movie/imdb/"):
		info.Action = "按 IMDb 查找电影"
		info.Detail = "IMDb " + firstNonEmpty(r.Params["imdbId"], pathTail(route))
	case strings.HasPrefix(route, "/rexxar/api/v2/movie/"), strings.HasPrefix(route, "/api/v2/movie/"):
		info.Action = "获取电影详情"
		info.Detail = doubanIDDetail(firstNonEmpty(r.Params["id"], pathTail(route)))
	case strings.HasPrefix(route, "/rexxar/api/v2/tv/"), strings.HasPrefix(route, "/api/v2/tv/"):
		info.Action = "获取剧集详情"
		info.Detail = doubanIDDetail(firstNonEmpty(r.Params["id"], pathTail(route)))
	case strings.HasPrefix(route, "/subject/"):
		info.Action = "打开豆瓣详情页"
		info.Detail = doubanIDDetail(firstNonEmpty(r.Params["id"], pathTail(route)))
	case strings.Contains(route, "/subject_collection/") && strings.HasSuffix(route, "/items"):
		info.Action = "获取豆瓣榜单"
		info.Detail = collectionDetail(firstNonEmpty(r.Params["name"], collectionName(route)), r.Query)
	case route == "/image-proxy":
		info.Action = "代理海报图片"
		info.Detail = imageDetail(r.Query.Get("url"))
	case route == "/api/douban-api/health":
		info.Action = "健康检查"
		info.Detail = "插件运行状态"
	case route == "/api/douban-api/page":
		info.Action = "打开管理页"
		info.Detail = "豆瓣API 管理页"
	case route == "/api/douban-api/status":
		info.Action = "读取管理页状态"
		info.Detail = "后台自动刷新"
	case route == "/api/douban-api/unban":
		info.Action = "解除豆瓣冷却"
		info.Detail = "管理员操作"
	case route == "/api/douban-api/cache/clear":
		info.Action = "清空插件缓存"
		info.Detail = "管理员操作"
	default:
		info.Action = "调用插件接口"
		info.Detail = truncateText(firstNonEmpty(r.OriginalPath, r.Path, route), 100)
	}
	return info
}

func shouldShowInRecent(method, requestPath string) bool {
	if method != http.MethodGet && method != http.MethodHead {
		return true
	}
	switch normalizedRoute(requestPath) {
	case "/api/douban-api/page", "/api/douban-api/status":
		return false
	default:
		return true
	}
}

func normalizedRoute(value string) string {
	value = strings.TrimSpace(value)
	if index := strings.IndexByte(value, ' '); index >= 0 {
		value = strings.TrimSpace(value[index+1:])
	}
	if value == "/emby" {
		return "/"
	}
	if strings.HasPrefix(value, "/emby/") {
		value = strings.TrimPrefix(value, "/emby")
	}
	return value
}

func searchDetail(query url.Values) string {
	keyword := strings.TrimSpace(query.Get("q"))
	if keyword == "" {
		return "缺少搜索关键词"
	}
	detail := "“" + truncateText(keyword, 60) + "”"
	switch strings.TrimSpace(query.Get("type")) {
	case "movie":
		detail += " · 电影"
	case "tv":
		detail += " · 剧集"
	default:
		detail += " · 电影 / 剧集"
	}
	return detail
}

func doubanIDDetail(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return "豆瓣 ID 未知"
	}
	return "豆瓣 ID " + truncateText(id, 40)
}

func collectionDetail(name string, query url.Values) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "未知榜单"
	}
	detail := "榜单 " + truncateText(name, 60)
	if count := strings.TrimSpace(query.Get("count")); count != "" {
		detail += " · " + truncateText(count, 8) + " 条"
	}
	return detail
}

func collectionName(route string) string {
	const marker = "/subject_collection/"
	index := strings.Index(route, marker)
	if index < 0 {
		return ""
	}
	value := route[index+len(marker):]
	value = strings.TrimSuffix(value, "/items")
	return strings.Trim(value, "/")
}

func imageDetail(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Hostname() == "" {
		return "豆瓣图片地址"
	}
	return parsed.Hostname() + truncateText(parsed.EscapedPath(), 80)
}

func pathTail(route string) string {
	route = strings.TrimRight(route, "/")
	if index := strings.LastIndexByte(route, '/'); index >= 0 {
		return route[index+1:]
	}
	return route
}

func describeSource(r *sdk.Request) string {
	parts := make([]string, 0, 3)
	path := normalizedRoute(r.Path)
	switch {
	case strings.HasPrefix(path, "/api/douban-api/"):
		parts = append(parts, "管理页")
	case strings.HasPrefix(path, "/rexxar/"), strings.HasPrefix(path, "/j/"), strings.HasPrefix(path, "/subject"), path == "/image-proxy":
		parts = append(parts, "Nova 刮削")
	default:
		parts = append(parts, "插件调用")
	}
	if client := shortUserAgent(r.Header.Get("User-Agent")); client != "" {
		parts = append(parts, client)
	}
	if referer := refererHost(r.Header.Get("Referer")); referer != "" {
		parts = append(parts, "来自 "+referer)
	}
	if remote := remoteHost(r.RemoteAddr); remote != "" && !isLoopback(remote) {
		parts = append(parts, remote)
	}
	return strings.Join(parts, " · ")
}

func shortUserAgent(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	lower := strings.ToLower(value)
	switch {
	case strings.Contains(lower, "infuse"):
		return "Infuse"
	case strings.Contains(lower, "vidhub"):
		return "VidHub"
	case strings.Contains(lower, "nova"):
		return "NovaEmby"
	case strings.Contains(lower, "emby"):
		return "Emby 客户端"
	case strings.Contains(lower, "okhttp"):
		return "Android 客户端"
	case strings.Contains(lower, "curl"):
		return "curl"
	case strings.Contains(lower, "go-http-client"):
		return "Go 客户端"
	default:
		return truncateText(value, 48)
	}
}

func refererHost(value string) string {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}

func remoteHost(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	host, _, err := net.SplitHostPort(value)
	if err == nil {
		return host
	}
	return strings.Trim(value, "[]")
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func metadataDetail(r *sdk.MetadataRequest) string {
	if r == nil {
		return "未知媒体"
	}
	kind := "媒体"
	switch r.Type {
	case "Movie":
		kind = "电影"
	case "Series":
		kind = "剧集"
	}
	name := strings.TrimSpace(r.Name)
	if name == "" {
		name = "未命名"
	}
	detail := fmt.Sprintf("%s《%s》", kind, truncateText(name, 60))
	if r.Year > 0 {
		detail += fmt.Sprintf(" (%d)", r.Year)
	}
	return detail
}

func truncateText(value string, limit int) string {
	value = strings.TrimSpace(value)
	if limit <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}
