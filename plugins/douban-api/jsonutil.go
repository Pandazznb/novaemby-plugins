package main

import (
	"fmt"
	"html"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var yearPattern = regexp.MustCompile(`\d{4}`)

func asSlice(value any) []any {
	switch v := value.(type) {
	case []any:
		return v
	case nil:
		return nil
	default:
		return []any{v}
	}
}

func asObject(value any) map[string]any {
	if v, ok := value.(map[string]any); ok {
		return v
	}
	return map[string]any{}
}

func stringValue(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case jsonNumber:
		return v.String()
	case float64:
		if math.Trunc(v) == v {
			return strconv.FormatInt(int64(v), 10)
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case bool:
		if v {
			return "true"
		}
		return "false"
	default:
		return ""
	}
}

// jsonNumber avoids importing encoding/json just for the small helper signature.
type jsonNumber interface {
	String() string
}

func firstString(value any) string {
	for _, item := range asSlice(value) {
		if text := strings.TrimSpace(stringValue(item)); text != "" {
			return text
		}
	}
	return ""
}

func numberValue(value any) float64 {
	switch v := value.(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case string:
		n, _ := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return n
	default:
		return 0
	}
}

func intValue(value any) int {
	return int(numberValue(value))
}

func names(value any) []string {
	out := make([]string, 0)
	for _, item := range asSlice(value) {
		name := ""
		switch v := item.(type) {
		case string:
			name = v
		case map[string]any:
			name = stringValue(v["name"])
		}
		if name = strings.TrimSpace(name); name != "" {
			out = append(out, name)
		}
	}
	return out
}

func stringList(value any) []string {
	out := make([]string, 0)
	for _, item := range asSlice(value) {
		text := strings.TrimSpace(stringValue(item))
		if text != "" {
			out = append(out, text)
		}
	}
	return out
}

func firstNested(value any, path ...string) any {
	current := value
	for _, key := range path {
		obj, ok := current.(map[string]any)
		if !ok {
			return nil
		}
		current = obj[key]
	}
	return current
}

func nestedString(value any, path ...string) string {
	return stringValue(firstNested(value, path...))
}

func yearFrom(value any) int {
	match := yearPattern.FindString(stringValue(value))
	if match == "" {
		return 0
	}
	year, _ := strconv.Atoi(match)
	return year
}

func normalizeTitle(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	for _, r := range value {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func escapeHTML(value any) string {
	return html.EscapeString(stringValue(value))
}

func parseIntClamp(raw string, fallback, low, high int) int {
	if strings.TrimSpace(raw) == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	if n < low {
		return low
	}
	if n > high {
		return high
	}
	return n
}

func jsonError(status int, message string) map[string]any {
	return map[string]any{"error": message}
}

func compactJSON(value any) string {
	return fmt.Sprint(value)
}
