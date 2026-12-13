package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

func renderDetailHTML(data map[string]any, id string) string {
	title := firstNonEmpty(stringValue(data["title"]), "豆瓣条目 "+id)
	year := stringValue(data["year"])
	kind := firstNonEmpty(stringValue(data["type"]), "movie")
	cover := firstNonEmpty(nestedString(data["pic"], "large"), stringValue(data["cover_url"]))
	rating := numberValue(firstNested(data["rating"], "value"))
	votes := intValue(firstNested(data["rating"], "count"))
	directors := names(data["directors"])
	actors := names(data["actors"])
	genres := stringList(data["genres"])
	countries := stringList(data["countries"])
	languages := stringList(data["languages"])
	pubdates := stringList(data["pubdate"])
	durations := stringList(data["durations"])
	aka := stringList(data["aka"])
	episodes := intValue(data["episodes_count"])
	intro := stringValue(data["intro"])
	originalTitle := stringValue(data["original_title"])
	if originalTitle == title {
		originalTitle = ""
	}
	pageTitle := title
	if year != "" {
		pageTitle += " (" + year + ")"
	}
	pageTitle += " - 豆瓣"

	schemaType := "Movie"
	if kind == "tv" {
		schemaType = "TVSeries"
	}
	jsonLD := map[string]any{
		"@context": "https://schema.org",
		"@type":    schemaType,
		"name":     title,
	}
	if originalTitle != "" {
		jsonLD["alternateName"] = originalTitle
	}
	if year != "" {
		jsonLD["datePublished"] = year
	}
	if cover != "" {
		jsonLD["image"] = cover
	}
	if intro != "" {
		jsonLD["description"] = intro
	}
	if rating > 0 {
		jsonLD["aggregateRating"] = map[string]any{
			"@type":       "AggregateRating",
			"ratingValue": rating,
			"ratingCount": votes,
		}
	}
	if len(directors) > 0 {
		people := make([]map[string]any, 0, len(directors))
		for _, name := range directors {
			people = append(people, map[string]any{"@type": "Person", "name": name})
		}
		jsonLD["director"] = people
	}
	if len(actors) > 0 {
		people := make([]map[string]any, 0, len(actors))
		for _, name := range actors {
			people = append(people, map[string]any{"@type": "Person", "name": name})
		}
		jsonLD["actor"] = people
	}
	jsonBytes, _ := json.Marshal(jsonLD)
	jsonText := strings.ReplaceAll(string(jsonBytes), "</", "<\\/")

	var b strings.Builder
	fmt.Fprintf(&b, `<!doctype html>
<html itemscope itemtype="https://schema.org/%s">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>%s</title>
  <meta name="description" content="%s">
  <meta property="og:title" content="%s">
  <meta property="og:description" content="%s">`, schemaType, escapeHTML(pageTitle), escapeHTML(firstRunes(intro, 180)), escapeHTML(pageTitle), escapeHTML(firstRunes(intro, 180)))
	if cover != "" {
		fmt.Fprintf(&b, `
  <meta property="v:image" content="%s">
  <meta itemprop="image" content="%s">`, escapeHTML(cover), escapeHTML(cover))
	}
	fmt.Fprintf(&b, `
  <meta itemprop="name" content="%s">
  <meta itemprop="reviewCount" content="%d">
  <meta itemprop="ratingValue" content="%s">
  <script type="application/ld+json">%s</script>
</head>
<body>
  <div id="content">
    <h1>
      <span property="v:itemreviewed">%s</span>`, escapeHTML(title), votes, trimFloat(rating), jsonText, escapeHTML(title))
	if year != "" {
		fmt.Fprintf(&b, `
      <span class="year">(%s)</span>`, escapeHTML(year))
	}
	fmt.Fprintf(&b, `
    </h1>
    <div class="subjectwrap clearfix">
      <div class="subject clearfix">
        <div id="mainpic">`)
	if cover != "" {
		fmt.Fprintf(&b, `
          <a class="nbgnbg"><img src="%s" rel="v:image" alt="%s"></a>`, escapeHTML(cover), escapeHTML(title))
	}
	b.WriteString(`
        </div>
        <div id="info">`)
	if originalTitle != "" {
		fmt.Fprintf(&b, `
          <span><span class="pl">又名</span>: <span class="attrs">%s</span></span>`, escapeHTML(originalTitle))
	}
	if len(directors) > 0 {
		parts := make([]string, 0, len(directors))
		for _, name := range directors {
			parts = append(parts, `<a rel="v:directedBy">`+escapeHTML(name)+`</a>`)
		}
		fmt.Fprintf(&b, `
          <span><span class="pl">导演</span>: <span class="attrs">%s</span></span>`, strings.Join(parts, " / "))
	}
	if len(actors) > 0 {
		parts := make([]string, 0, len(actors))
		for _, name := range actors {
			parts = append(parts, `<a rel="v:actor">`+escapeHTML(name)+`</a>`)
		}
		fmt.Fprintf(&b, `
          <span><span class="pl">主演</span>: <span class="attrs">%s</span></span>`, strings.Join(parts, " / "))
	}
	if len(genres) > 0 {
		parts := make([]string, 0, len(genres))
		for _, genre := range genres {
			parts = append(parts, `<span property="v:genre">`+escapeHTML(genre)+`</span>`)
		}
		fmt.Fprintf(&b, `
          <span><span class="pl">类型</span>: <span class="attrs">%s</span></span>`, strings.Join(parts, " / "))
	}
	b.WriteString(renderList("制片国家/地区", countries, ""))
	b.WriteString(renderList("语言", languages, ""))
	if len(pubdates) > 0 {
		parts := make([]string, 0, len(pubdates))
		for _, date := range pubdates {
			parts = append(parts, `<span property="v:initialReleaseDate" content="`+escapeHTML(date)+`">`+escapeHTML(date)+`</span>`)
		}
		fmt.Fprintf(&b, `
          <span><span class="pl">上映日期</span>: <span class="attrs">%s</span></span>`, strings.Join(parts, " / "))
	}
	if len(durations) > 0 {
		parts := make([]string, 0, len(durations))
		for _, duration := range durations {
			parts = append(parts, `<span property="v:runtime" content="`+escapeHTML(duration)+`">`+escapeHTML(duration)+`</span>`)
		}
		fmt.Fprintf(&b, `
          <span><span class="pl">片长</span>: <span class="attrs">%s</span></span>`, strings.Join(parts, " / "))
	}
	b.WriteString(renderList("又名", aka, ""))
	if episodes > 0 {
		fmt.Fprintf(&b, `
          <span><span class="pl">集数</span>: <span class="attrs">%d</span></span>`, episodes)
	}
	if info := stringValue(data["episodes_info"]); info != "" {
		fmt.Fprintf(&b, `
          <span><span class="pl">单集片长</span>: <span class="attrs">%s</span></span>`, escapeHTML(info))
	}
	fmt.Fprintf(&b, `
        </div>
      </div>
    </div>
    <div id="interest_sectl">
      <strong class="ll rating_num" property="v:average">%s</strong>
      <span property="v:votes">%s</span>
    </div>
    <div class="related-info">
      <h2>剧情简介</h2>
      <span property="v:summary">%s</span>
    </div>
    <section class="subject-mark" data-type="%s" data-id="%s"></section>
  </div>
</body>
</html>`,
		trimFloat(rating),
		intText(votes),
		strings.ReplaceAll(escapeHTML(intro), "\n", "<br>"),
		escapeHTML(kind),
		escapeHTML(id),
	)
	return b.String()
}

func renderList(label string, values []string, property string) string {
	if len(values) == 0 {
		return ""
	}
	items := make([]string, 0, len(values))
	for _, value := range values {
		attr := ""
		if property != "" {
			attr = " " + property
		}
		items = append(items, "<span"+attr+">"+escapeHTML(value)+"</span>")
	}
	return "\n          <span><span class=\"pl\">" + escapeHTML(label) + "</span>: <span class=\"attrs\">" +
		strings.Join(items, " / ") + "</span></span>"
}

func firstRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func trimFloat(value float64) string {
	if value == 0 {
		return ""
	}
	return fmt.Sprintf("%.1f", value)
}

func intText(value int) string {
	if value == 0 {
		return ""
	}
	return fmt.Sprintf("%d", value)
}
