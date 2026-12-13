package main

import (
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
	defer func() {
		status := http.StatusOK
		errText := ""
		if resultErr != nil {
			status = http.StatusInternalServerError
			var he *httpError
			if errors.As(resultErr, &he) {
				status = he.status
			}
			errText = resultErr.Error()
		} else if out == nil {
			status = http.StatusNotFound
			errText = "未找到匹配条目"
		}
		state.recordMetadata(metadataDetail(r), status, time.Since(started), errText)
	}()

	kind := "movie"
	if r.Type == "Series" {
		kind = "tv"
	}
	var data map[string]any
	var err error
	if id := providerID(r.ProviderIDs, "Douban"); doubanIDPattern.MatchString(id) {
		var result cacheResult
		result, err = a.getDetail(r.Context, id, kind)
		if err == nil {
			var payload any
			payload, err = parseJSONBody([]byte(result.entry.Body))
			if err == nil {
				data, _ = payload.(map[string]any)
			}
		}
	} else if imdbID := providerID(r.ProviderIDs, "Imdb"); imdbIDPattern.MatchString(imdbID) {
		var result cacheResult
		result, err = a.getIMDbDetail(r.Context, strings.ToLower(imdbID))
		if err == nil {
			var payload any
			payload, err = parseJSONBody([]byte(result.entry.Body))
			if err == nil {
				data, _ = payload.(map[string]any)
			}
		}
	} else {
		data, err = a.searchAndDetail(r.Context, r.Name, r.OriginalTitle, kind, r.Year)
	}
	if err != nil {
		state.addCounter(func(s *counters) { s.MetadataErrors++ })
		var he *httpError
		if errors.As(err, &he) && he.status == http.StatusNotFound {
			h.Debug("豆瓣未找到匹配条目", "type", r.Type, "name", r.Name, "year", r.Year)
			return nil, nil
		}
		h.Warn("豆瓣元数据补全失败", "type", r.Type, "name", r.Name, "error", err.Error())
		return nil, err
	}
	if data == nil {
		return nil, nil
	}
	id := firstNonEmpty(providerID(r.ProviderIDs, "Douban"), stringValue(data["id"]))
	out = metadataFromDouban(data, id)
	if out == nil {
		return nil, nil
	}
	state.addCounter(func(s *counters) { s.MetadataFound++ })
	return out, nil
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
