package main

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

type doubanProvider string

const (
	providerAuto              doubanProvider = "auto"
	providerDirect            doubanProvider = "direct"
	providerCmliussssTencent  doubanProvider = "cmliussss-cdn-tencent"
	providerCmliussssAli      doubanProvider = "cmliussss-cdn-ali"
	providerCorsZwei          doubanProvider = "cors-proxy-zwei"
	providerCustom            doubanProvider = "custom"
	providerNegativeCacheTime                = 90 * time.Second
	proxyProbeTimeout                        = 4500 * time.Millisecond
	// providerDurationFreshness 限制“按耗时排序”只使用近期的成功样本，
	// 避免某次偶然的快速成功长期占据队首。
	providerDurationFreshness = 10 * time.Minute
)

// providerFallbackTimeout 是自动模式下有后备节点可用时，单个 CDN 节点的
// 快速失败上限：卡住就切下一个节点，而不是等满全局请求超时。
// 声明为变量以便测试覆盖，生产环境保持 6 秒。
var providerFallbackTimeout = 6 * time.Second

type doubanProviderAttempt struct {
	Provider     doubanProvider `json:"provider"`
	ProviderName string         `json:"providerName"`
	OK           bool           `json:"ok"`
	Status       int            `json:"status,omitempty"`
	DurationMs   int64          `json:"durationMs"`
	Reason       string         `json:"reason,omitempty"`
}

type doubanProviderStats struct {
	lastSuccess time.Time
	duration    time.Duration
	badUntil    time.Time
	lastError   string
}

type doubanProxyState struct {
	mu    sync.Mutex
	stats map[doubanProvider]*doubanProviderStats
}

var providerLabels = map[doubanProvider]string{
	providerAuto:             "智能自动",
	providerDirect:           "直连（服务器直接请求豆瓣）",
	providerCmliussssAli:     "豆瓣 CDN By CMLiussss（阿里云）",
	providerCmliussssTencent: "豆瓣 CDN By CMLiussss（腾讯云）",
	providerCorsZwei:         "Cors Proxy By Zwei",
	providerCustom:           "自定义代理",
}

func parseDoubanProxyMode(value string) (doubanProvider, error) {
	mode := doubanProvider(strings.ToLower(strings.TrimSpace(value)))
	if mode == "" {
		return providerAuto, nil
	}
	// DecoTV 将“服务器代理”作为智能自动的别名。
	if mode == "server" {
		return providerAuto, nil
	}
	switch mode {
	case providerAuto, providerDirect, providerCmliussssAli, providerCmliussssTencent, providerCorsZwei, providerCustom:
		return mode, nil
	default:
		return "", fmt.Errorf("豆瓣数据代理模式无效")
	}
}

func validateDoubanCustomProxy(value string) (string, error) {
	custom := strings.TrimSpace(value)
	if custom == "" {
		return "", nil
	}
	template := strings.ReplaceAll(custom, "{url}", "https%3A%2F%2Fm.douban.com%2Fprobe")
	u, err := url.Parse(template)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("自定义豆瓣数据代理必须是有效的 http 或 https 地址")
	}
	host := strings.ToLower(u.Hostname())
	if host == "douban.com" || strings.HasSuffix(host, ".douban.com") {
		return "", fmt.Errorf("自定义豆瓣数据代理不能填写豆瓣源站")
	}
	return custom, nil
}

func providerLabel(provider doubanProvider) string {
	if label := providerLabels[provider]; label != "" {
		return label
	}
	return string(provider)
}

func resolveDoubanProviderURL(target string, provider doubanProvider, custom string) (string, error) {
	switch provider {
	case providerDirect:
		return target, nil
	case providerCmliussssAli, providerCmliussssTencent:
		u, err := url.Parse(target)
		if err != nil || u.Host == "" {
			return "", fmt.Errorf("豆瓣请求地址无效")
		}
		if strings.Contains(strings.ToLower(u.Hostname()), ".cmliussss.") {
			return target, nil
		}
		host := strings.ToLower(u.Hostname())
		if host == "m.douban.com" || host == "movie.douban.com" {
			domain := "cmliussss.com"
			if provider == providerCmliussssTencent {
				domain = "cmliussss.net"
			}
			targetDomain := host
			if host == "m.douban.com" {
				targetDomain = "m.douban"
			} else if host == "movie.douban.com" {
				targetDomain = "movie.douban"
			}
			u.Host = targetDomain + "." + domain
			if port := u.Port(); port != "" {
				u.Host += ":" + port
			}
			return u.String(), nil
		}
		return target, nil
	case providerCorsZwei:
		return appendDoubanProxyURL("https://ciao-cors.is-an.org/", target)
	case providerCustom:
		return appendDoubanProxyURL(custom, target)
	default:
		return "", fmt.Errorf("未知的豆瓣数据代理节点")
	}
}

func appendDoubanProxyURL(prefix, target string) (string, error) {
	trimmed := strings.TrimSpace(prefix)
	if trimmed == "" {
		return "", fmt.Errorf("自定义豆瓣数据代理地址为空")
	}
	if strings.Contains(trimmed, "{url}") {
		return strings.ReplaceAll(trimmed, "{url}", url.QueryEscape(target)), nil
	}
	if trimmed == "https://cors-anywhere.com/" {
		return trimmed + target, nil
	}
	return trimmed + url.QueryEscape(target), nil
}

func defaultAutoProviders(custom string) []doubanProvider {
	providers := make([]doubanProvider, 0, 5)
	if strings.TrimSpace(custom) != "" {
		providers = append(providers, providerCustom)
	}
	return append(providers,
		providerCmliussssAli,
		providerCmliussssTencent,
		providerCorsZwei,
		providerDirect,
	)
}

func (s *doubanProxyState) recordSuccess(provider doubanProvider, duration time.Duration) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stats == nil {
		s.stats = map[doubanProvider]*doubanProviderStats{}
	}
	s.stats[provider] = &doubanProviderStats{
		lastSuccess: time.Now(),
		duration:    duration,
	}
}

func (s *doubanProxyState) recordFailure(provider doubanProvider, reason string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stats == nil {
		s.stats = map[doubanProvider]*doubanProviderStats{}
	}
	stats := s.stats[provider]
	if stats == nil {
		stats = &doubanProviderStats{}
		s.stats[provider] = stats
	}
	stats.badUntil = time.Now().Add(providerNegativeCacheTime)
	stats.lastError = reason
}

func (s *doubanProxyState) isBad(provider doubanProvider, now time.Time) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	stats := s.stats[provider]
	return stats != nil && now.Before(stats.badUntil)
}

func (s *doubanProxyState) plan(cfg settings, now time.Time) []doubanProvider {
	providers := defaultAutoProviders(cfg.doubanCustomProxy)
	mode := cfg.doubanProxyMode
	if mode == "" {
		mode = providerAuto
	}
	if mode == providerAuto {
		return s.sortProviders(providers, now)
	}
	selected := mode
	if selected == providerDirect {
		return []doubanProvider{providerDirect}
	}
	if selected == providerCustom {
		return []doubanProvider{providerCustom}
	}
	for i, provider := range providers {
		if provider == selected {
			providers = append(providers[:i], providers[i+1:]...)
			break
		}
	}
	return append([]doubanProvider{selected}, s.sortProviders(providers, now)...)
}

func (s *doubanProxyState) detectionPlan(cfg settings) []doubanProvider {
	// 测速始终返回完整候选列表，方便先比较再选择节点。
	return defaultAutoProviders(cfg.doubanCustomProxy)
}

func (s *doubanProxyState) sortProviders(providers []doubanProvider, now time.Time) []doubanProvider {
	available := make([]doubanProvider, 0, len(providers))
	for _, provider := range providers {
		if !s.isBad(provider, now) {
			available = append(available, provider)
		}
	}
	if len(available) == 0 {
		return append(available, providers...)
	}
	s.orderByLatency(available, now)
	return available
}

// orderByLatency 将“近期有成功耗时记录”的代理节点按耗时升序前移，未测速的节点
// 保持原有相对顺序排在后面。自定义代理（用户显式配置）始终固定在队首；直连固定
// 压在队尾，作为最后兜底——它虽快，但更容易触发豆瓣限流，不应因一次快速成功被提前。
func (s *doubanProxyState) orderByLatency(providers []doubanProvider, now time.Time) {
	if s == nil || len(providers) < 2 {
		return
	}
	durations := make(map[doubanProvider]time.Duration, len(providers))
	for _, provider := range providers {
		if duration, ok := s.freshDuration(provider, now); ok {
			durations[provider] = duration
		}
	}
	// 分离出可排序的代理节点，保持自定义代理在首、直连固定在尾。
	sortable := make([]doubanProvider, 0, len(providers))
	pinnedHead := make([]doubanProvider, 0, 1)
	hasDirect := false
	for _, provider := range providers {
		switch provider {
		case providerCustom:
			pinnedHead = append(pinnedHead, provider)
		case providerDirect:
			hasDirect = true
		default:
			sortable = append(sortable, provider)
		}
	}
	sort.SliceStable(sortable, func(i, j int) bool {
		left, leftOK := durations[sortable[i]]
		right, rightOK := durations[sortable[j]]
		if leftOK && rightOK {
			return left < right
		}
		// 有近期成功样本的节点优先于尚无数据的节点。
		return leftOK && !rightOK
	})
	reordered := make([]doubanProvider, 0, len(providers)+len(pinnedHead))
	reordered = append(reordered, pinnedHead...)
	reordered = append(reordered, sortable...)
	if hasDirect {
		reordered = append(reordered, providerDirect)
	}
	copy(providers, reordered)
}

func (s *doubanProxyState) freshDuration(provider doubanProvider, now time.Time) (time.Duration, bool) {
	if s == nil {
		return 0, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	stats := s.stats[provider]
	if stats == nil || stats.duration <= 0 || stats.lastSuccess.IsZero() {
		return 0, false
	}
	if now.Sub(stats.lastSuccess) > providerDurationFreshness {
		return 0, false
	}
	return stats.duration, true
}

func (s *doubanProxyState) snapshot(cfg settings) map[string]any {
	now := time.Now()
	providers := defaultAutoProviders(cfg.doubanCustomProxy)
	mode := cfg.doubanProxyMode
	if mode == "" {
		mode = providerAuto
	}
	if mode == providerDirect || mode == providerCustom {
		providers = []doubanProvider{mode}
	}
	selected := providerLabels[mode]
	if selected == "" {
		selected = string(mode)
	}
	result := map[string]any{
		"mode":             string(mode),
		"modeLabel":        selected,
		"customConfigured": strings.TrimSpace(cfg.doubanCustomProxy) != "",
		"providers":        []any{},
	}
	if s == nil {
		return result
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	items := make([]any, 0, len(providers))
	for _, provider := range providers {
		stats := s.stats[provider]
		item := map[string]any{
			"id":       string(provider),
			"name":     providerLabel(provider),
			"bad":      stats != nil && now.Before(stats.badUntil),
			"badUntil": nil,
		}
		if stats != nil {
			if !stats.lastSuccess.IsZero() {
				item["lastSuccess"] = stats.lastSuccess.UTC().Format(time.RFC3339)
				item["durationMs"] = stats.duration.Milliseconds()
			}
			if !stats.badUntil.IsZero() && now.Before(stats.badUntil) {
				item["badUntil"] = stats.badUntil.UTC().Format(time.RFC3339)
				item["reason"] = stats.lastError
			}
		}
		items = append(items, item)
	}
	result["providers"] = items
	return result
}
