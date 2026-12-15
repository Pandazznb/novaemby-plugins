package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Mzxya/novaemby-plugins/sdk"
)

var (
	minutePattern = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(?:分钟|min)`)
	hourPattern   = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*(?:小时|h)`)
)

type metadataOutcome string

const (
	metadataFound        metadataOutcome = "found"
	metadataUnmatched    metadataOutcome = "unmatched"
	metadataUnrecognized metadataOutcome = "unrecognized"
	metadataFailed       metadataOutcome = "failed"
)

func (a *application) metadata(h *sdk.Host, r *sdk.MetadataRequest) (out *sdk.Metadata, resultErr error) {
	cfg, _, _, state, _ := a.runtime()
	if !cfg.metadataEnabled {
		return nil, nil
	}
	if r.Type != "Movie" && r.Type != "Series" {
		return nil, nil
	}
	started := time.Now()
	state.addCounter(func(s *counters) { s.MetadataCalls++ })
	outcome := metadataUnrecognized
	detailErr := ""
	ctx, trace := withRequestTrace(r.Context)
	defer func() {
		status := metadataStatus(outcome)
		if outcome == metadataFailed {
			status = metadataFailureStatus(resultErr)
		}
		provider, providerName := trace.providerInfo()
		state.recordMetadataWithProvider(
			metadataDetail(r),
			outcome,
			status,
			time.Since(started),
			metadataLogMessage(outcome, detailErr),
			provider,
			providerName,
		)
	}()

	data, resolvedOutcome, err := a.resolveMetadata(ctx, r)
	outcome = resolvedOutcome
	if err != nil {
		detailErr = err.Error()
		if outcome == metadataUnmatched {
			if h != nil {
				h.Debug("豆瓣未匹配到可信条目", "type", r.Type, "name", r.Name, "year", r.Year, "reason", err.Error())
			}
			return nil, nil
		}
		if h != nil {
			h.Warn("豆瓣元数据补全失败", "type", r.Type, "name", r.Name, "error", err.Error())
		}
		return nil, err
	}
	if data == nil {
		if outcome == metadataFound {
			outcome = metadataUnmatched
		}
		return nil, nil
	}
	id := firstNonEmpty(providerID(r.ProviderIDs, "Douban"), stringValue(data["id"]))
	out = metadataFromDouban(data, id)
	if out == nil {
		outcome = metadataUnrecognized
		detailErr = "豆瓣数据缺少可用标题"
		return nil, nil
	}
	outcome = metadataFound
	return out, nil
}

func (a *application) resolveMetadata(ctx context.Context, r *sdk.MetadataRequest) (map[string]any, metadataOutcome, error) {
	kind := "movie"
	if r.Type == "Series" {
		kind = "tv"
	}
	if id := providerID(r.ProviderIDs, "Douban"); doubanIDPattern.MatchString(id) {
		result, err := a.getDetail(ctx, id, kind)
		if err != nil {
			return nil, metadataOutcomeForError(err), err
		}
		data, err := metadataObject(result.entry.Body)
		if err != nil {
			return nil, metadataFailed, err
		}
		return data, metadataFound, nil
	}
	if imdbID := providerID(r.ProviderIDs, "Imdb"); imdbIDPattern.MatchString(imdbID) {
		result, err := a.getIMDbDetail(ctx, strings.ToLower(imdbID))
		if err != nil {
			return nil, metadataOutcomeForError(err), err
		}
		data, err := metadataObject(result.entry.Body)
		if err != nil {
			return nil, metadataFailed, err
		}
		return data, metadataFound, nil
	}
	if strings.TrimSpace(r.Name) == "" && strings.TrimSpace(r.OriginalTitle) == "" {
		return nil, metadataUnrecognized, nil
	}
	data, err := a.searchAndDetail(ctx, r.Name, r.OriginalTitle, kind, r.Year)
	if err != nil {
		return nil, metadataOutcomeForError(err), err
	}
	if data == nil {
		return nil, metadataUnmatched, nil
	}
	return data, metadataFound, nil
}

func metadataObject(body string) (map[string]any, error) {
	payload, err := parseJSONBody([]byte(body))
	if err != nil {
		return nil, err
	}
	data, ok := payload.(map[string]any)
	if !ok || data == nil {
		return nil, fmt.Errorf("豆瓣详情接口返回格式异常")
	}
	return data, nil
}

func metadataOutcomeForError(err error) metadataOutcome {
	var he *httpError
	if errors.As(err, &he) {
		switch he.status {
		case http.StatusNotFound:
			return metadataUnmatched
		case http.StatusBadRequest:
			return metadataUnrecognized
		}
	}
	return metadataFailed
}

func metadataStatus(outcome metadataOutcome) int {
	switch outcome {
	case metadataFound:
		return http.StatusOK
	case metadataUnmatched:
		return http.StatusNotFound
	case metadataUnrecognized:
		return http.StatusUnprocessableEntity
	default:
		return http.StatusInternalServerError
	}
}

func metadataFailureStatus(err error) int {
	var he *httpError
	if errors.As(err, &he) {
		return he.status
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return http.StatusGatewayTimeout
	}
	if errors.Is(err, context.Canceled) {
		return http.StatusRequestTimeout
	}
	return http.StatusInternalServerError
}

func metadataLogMessage(outcome metadataOutcome, detailErr string) string {
	switch outcome {
	case metadataFound:
		return ""
	case metadataUnmatched:
		if detailErr != "" {
			return "未匹配：" + detailErr
		}
		return "未匹配：未找到可信豆瓣条目"
	case metadataUnrecognized:
		if detailErr != "" {
			return "未识别：" + detailErr
		}
		return "未识别：缺少可用标题或有效 ID"
	default:
		return detailErr
	}
}

func metadataFromDouban(data map[string]any, fallbackID string) *sdk.Metadata {
	title := strings.TrimSpace(stringValue(data["title"]))
	if title == "" {
		return nil
	}
	id := firstNonEmpty(stringValue(data["id"]), fallbackID)
	if !doubanIDPattern.MatchString(id) {
		id = ""
	}
	out := &sdk.Metadata{
		Name:           title,
		OriginalTitle:  strings.TrimSpace(stringValue(data["original_title"])),
		Overview:       strings.TrimSpace(stringValue(data["intro"])),
		ProductionYear: yearFrom(data["year"]),
		Genres:         stringList(data["genres"]),
		Countries:      stringList(data["countries"]),
		Studios:        names(data["production_company"]),
		ProviderIDs:    map[string]string{},
		Ratings:        map[string]float64{},
	}
	if out.OriginalTitle == title {
		out.OriginalTitle = ""
	}
	if id != "" {
		out.ProviderIDs["Douban"] = id
	}
	rating := numberValue(firstNested(data["rating"], "value"))
	if rating > 0 && rating <= 10 {
		out.CommunityRating = &rating
		out.Ratings["douban"] = rating
	}
	if durations := stringList(data["durations"]); len(durations) > 0 {
		out.RuntimeMinutes = parseRuntimeMinutes(durations[0])
	}
	if dates := stringList(data["pubdate"]); len(dates) > 0 {
		if date, err := parseDate(dates[0]); err == nil {
			out.PremiereDate = date
		}
	}
	cover := firstNonEmpty(nestedString(data["pic"], "large"), stringValue(data["cover_url"]))
	if cover != "" {
		out.Images = append(out.Images, sdk.Image{Type: "Primary", URL: cover})
	}
	if len(out.ProviderIDs) == 0 {
		out.ProviderIDs = nil
	}
	if len(out.Ratings) == 0 {
		out.Ratings = nil
	}
	return out
}

func providerID(ids map[string]string, key string) string {
	for current, value := range ids {
		if strings.EqualFold(current, key) {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func parseRuntimeMinutes(value string) int {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	total := 0.0
	if match := hourPattern.FindStringSubmatch(value); len(match) > 1 {
		n, _ := strconv.ParseFloat(match[1], 64)
		total += n * 60
	}
	if match := minutePattern.FindStringSubmatch(value); len(match) > 1 {
		n, _ := strconv.ParseFloat(match[1], 64)
		total += n
	}
	if total == 0 {
		if n, err := strconv.ParseFloat(value, 64); err == nil {
			total = n
		}
	}
	if total <= 0 {
		return 0
	}
	return int(total + 0.5)
}

func parseDate(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	for _, layout := range []string{"2006-01-02", time.RFC3339, "2006/01/02"} {
		if date, err := time.Parse(layout, value); err == nil {
			return date, nil
		}
	}
	if len(value) >= 10 {
		if date, err := time.Parse("2006-01-02", value[:10]); err == nil {
			return date, nil
		}
	}
	if year := yearFrom(value); year > 0 {
		return time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC), nil
	}
	return time.Time{}, fmt.Errorf("日期格式无法识别")
}
