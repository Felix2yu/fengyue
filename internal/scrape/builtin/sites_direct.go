package builtin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/antchfx/htmlquery"
	"golang.org/x/net/html"
)

func init() {
	registerJav321()
	registerCaribbeancom()
	registerHeyzo()
	registerH4610Family()
	registerFC2()
	registerAvbase()
}

func registerJav321() {
	Register(&funcScraper{p: Profile{ID: "jav321", Name: "JAV321", DefaultURL: "https://www.jav321.com"}, fetch: func(ctx context.Context, q Query, c *Client) (map[string]any, error) {
		base := firstNonEmpty(q.BaseURL, "https://www.jav321.com")
		body, err := c.PostForm(ctx, base+"/search", map[string]string{"Referer": base + "/"}, q.Cookies, url.Values{"sn": {q.Number}})
		if err != nil {
			if isNotFound(err) {
				return nil, nil
			}
			return nil, err
		}
		doc, err := parseHTML(body)
		if err != nil {
			return nil, err
		}
		if !numberMatches(jav321Field(doc, "品番"), q.Number) {
			return nil, nil
		}
		href := xfirst(doc, `//ul[contains(@class,"dropdown-menu")]//a[contains(@href,"/video/")]/@href`)
		if href == "" {
			return nil, nil
		}
		detail := absURL(base, href)
		body, err = c.GetText(ctx, detail, q.Headers, q.Cookies, false)
		if err != nil {
			if isNotFound(err) {
				return nil, nil
			}
			return nil, err
		}
		doc, err = parseHTML(body)
		if err != nil {
			return nil, err
		}
		title := xfirst(doc, `//div[@class="panel-heading"]/h3/text()`)
		number := jav321Field(doc, "品番")
		if title == "" || number == "" {
			return nil, nil
		}
		panel := xfirst(doc, `//div[@class="panel-body"]//img/@src`)
		samples := xall(doc, `//a[starts-with(@href,"/snapshot/")]/img/@src`)
		cover := firstNonEmpty(firstValue(samples), panel)
		fields := map[string]any{
			"number": number, "title": title,
			"release_date": jav321Field(doc, "配信開始日"),
			"runtime":      parseRuntime(jav321Field(doc, "収録時間")),
			"poster_url":   panel,
			"thumb_url":    cover,
			"plot":         xfirst(doc, `//div[@class="panel-body"]/div[@class="row"]/div[@class="col-md-12"]/text()`),
		}
		studio := jav321Links(doc, "メーカー")
		series := jav321Links(doc, "シリーズ")
		if len(studio) > 0 {
			fields["studio"] = studio[0]
		}
		if len(series) > 0 {
			fields["series"] = series[0]
		}
		fields["actors"] = jav321Links(doc, "出演者")
		fields["tags"] = jav321Links(doc, "ジャンル")
		if len(samples) > 1 {
			fields["fanart"] = samples[1:]
		}
		return fields, nil
	}})
}

func firstValue(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

// jav321Field 取 <b>标签</b>: 值<br> 的兄弟文本。
func jav321Field(doc *html.Node, label string) string {
	raw := xfirst(doc, fmt.Sprintf(`//b[contains(text(),"%s")]/following-sibling::text()[1]`, label))
	return strings.TrimLeft(raw, ":： ")
}

func jav321Links(doc *html.Node, label string) []string {
	labels, err := htmlquery.QueryAll(doc, fmt.Sprintf(`//b[contains(text(),"%s")]`, label))
	if err != nil || len(labels) == 0 {
		return nil
	}
	level := 1
	if raw := xfirst(labels[0], `count(preceding-sibling::b)`); raw != "" {
		if n, err := fmt.Sscanf(raw, "%d", &level); err != nil || n == 0 {
			level = 1
		}
	}
	return xall(doc, fmt.Sprintf(`//b[contains(text(),"%s")]/following-sibling::a[count(preceding-sibling::b)=%d]/text()`, label, level))
}

func registerCaribbeancom() {
	Register(&funcScraper{p: Profile{ID: "caribbeancom", Name: "CaribbeanCom", DefaultURL: "https://www.caribbeancom.com"}, fetch: func(ctx context.Context, q Query, c *Client) (map[string]any, error) {
		number := strings.TrimSpace(q.Number)
		if !regexp.MustCompile(`^\d{6}-\d{3}$`).MatchString(number) {
			return nil, nil
		}
		base := firstNonEmpty(q.BaseURL, "https://www.caribbeancom.com")
		detail := base + "/moviepages/" + number + "/index.html"
		body, err := c.GetText(ctx, detail, q.Headers, q.Cookies, false)
		if err != nil {
			if isNotFound(err) {
				return nil, nil
			}
			return nil, err
		}
		doc, err := parseHTML(body)
		if err != nil {
			return nil, err
		}
		title := xfirst(doc, `//div[contains(@class,"movie-info")]//h1[@itemprop='name']/text()`)
		if title == "" {
			return nil, nil
		}
		if m := regexp.MustCompile(`movie_id['"]?\s*:\s*['"]([0-9]{6}-[0-9]{3})['"]`).FindStringSubmatch(body); len(m) > 1 && !strings.EqualFold(m[1], number) {
			return nil, nil
		}
		fields := map[string]any{"number": number, "title": title, "studio": "カリビアンコム"}
		fields["release_date"] = xfirst(doc, `//div[contains(@class,"movie-info")]//li[.//span[@class='spec-title'][normalize-space()='配信日']]//span[@class='spec-content']/text()`)
		fields["series"] = xfirst(doc, `//div[contains(@class,"movie-info")]//li[.//span[@class='spec-title'][normalize-space()='シリーズ']]//a/text()`)
		fields["plot"] = xfirst(doc, `//div[contains(@class,"movie-info")]//p[@itemprop='description']/text()`)
		fields["actors"] = xall(doc, `//div[contains(@class,"movie-info")]//a[@itemprop='actor']//span[@itemprop='name']/text()`)
		fields["tags"] = xall(doc, `//div[contains(@class,"movie-info")]//a[@class='spec-item']/text()`)
		fields["poster_url"] = base + "/moviepages/" + number + "/images/jacket.jpg"
		fields["thumb_url"] = base + "/moviepages/" + number + "/images/l_l.jpg"
		for _, href := range xall(doc, `//div[contains(@class,"movie-gallery")]//a[contains(@class,"gallery-item")]/@href`) {
			if !strings.HasPrefix(href, "/member/") {
				fields["fanart"] = appendString(fields["fanart"], base+href)
			}
		}
		return fields, nil
	}})
}

func registerHeyzo() {
	Register(&funcScraper{p: Profile{ID: "heyzo", Name: "HEYZO", DefaultURL: "https://www.heyzo.com"}, fetch: func(ctx context.Context, q Query, c *Client) (map[string]any, error) {
		prefix, suffix, ok := strings.Cut(strings.TrimSpace(q.Number), "-")
		if !ok || !strings.EqualFold(prefix, "heyzo") || !regexp.MustCompile(`^\d{4}$`).MatchString(suffix) {
			return nil, nil
		}
		base := firstNonEmpty(q.BaseURL, "https://www.heyzo.com")
		detail := base + "/movie/" + suffix
		headers := map[string]string{"Accept": "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"}
		body, err := c.GetText(ctx, detail, ruleHeaders(headers, q.Headers), q.Cookies, false)
		if err != nil {
			if isNotFound(err) {
				return nil, nil
			}
			return nil, err
		}
		cover := ogMeta(body, "og:image")
		title := ogMeta(body, "og:title")
		if title == "" {
			if doc, err := parseHTML(body); err == nil && doc != nil {
				title = xfirst(doc, `//title/text()`)
			}
		}
		if cover == "" || title == "" {
			return nil, nil
		}
		if head, _, found := strings.Cut(title, " | "); found {
			title = head
		}
		doc, err := parseHTML(body)
		if err != nil {
			return nil, err
		}
		fields := map[string]any{
			"number": "HEYZO-" + suffix, "title": strings.TrimSpace(title),
			"studio": "HEYZO", "plot": ogMeta(body, "og:description"),
			"thumb_url": cover,
		}
		fields["actors"] = xall(doc, `//span[normalize-space()="出演"]/following-sibling::span//a/text()`)
		fields["tags"] = xall(doc, `//span[normalize-space()="タグ"]/following-sibling::div//a/text()`)
		fields["series"] = xfirst(doc, `//span[normalize-space()="シリーズ"]/following-sibling::a/text()`)
		for _, label := range []string{"配信日", "配信期間"} {
			raw := xfirst(doc, fmt.Sprintf(`//span[normalize-space()="%s"]/following-sibling::text()`, label))
			if m := regexp.MustCompile(`(\d{4})年(\d{1,2})月(\d{1,2})日`).FindStringSubmatch(raw); len(m) > 3 {
				fields["release_date"] = fmt.Sprintf("%s-%02s-%02s", m[1], pad2(m[2]), pad2(m[3]))
				break
			}
		}
		if trailer := ogMeta(body, "og:video"); trailer != "" {
			fields["fanart"] = []string{trailer}
		}
		if strings.Contains(cover, "/images/") {
			prefixPart := cover[strings.Index(cover, "/images/")+len("/images/"):]
			prefixPart = strings.Split(prefixPart, "/")[0]
			_ = prefixPart
			basePath := strings.SplitN(cover, "/images/", 2)[0]
			for _, index := range uniqueNumbers(regexp.MustCompile(`/gallery/thumbnail_(\d{3})\.jpg`).FindAllString(body, -1)) {
				fields["fanart"] = appendString(fields["fanart"], basePath+"/gallery/"+index+".jpg")
			}
		}
		return fields, nil
	}})
}

func pad2(value string) string {
	if len(value) == 1 {
		return "0" + value
	}
	return value
}

func uniqueNumbers(matches []string) []string {
	seen := make(map[string]bool, len(matches))
	out := make([]string, 0, len(matches))
	re := regexp.MustCompile(`(\d{3})`)
	for _, match := range matches {
		found := re.FindString(match)
		if found != "" && !seen[found] {
			seen[found] = true
			out = append(out, found)
		}
	}
	return out
}

func ogMeta(body, prop string) string {
	re := regexp.MustCompile(`<meta property="` + regexp.QuoteMeta(prop) + `" content="([^"]*)"`)
	if m := re.FindStringSubmatch(body); len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	return ""
}

func registerH4610Family() {
	sites := []struct {
		id, name, base, prefix, studio string
	}{
		{"h4610", "H4610", "https://www.h4610.com", "H4610", "エッチな4610"},
		{"c0930", "C0930", "https://www.c0930.com", "C0930", "エッチな0930"},
		{"h0930", "H0930", "https://www.h0930.com", "H0930", "エッチな0930"},
	}
	for _, site := range sites {
		s := site
		Register(&funcScraper{p: Profile{ID: s.id, Name: s.name, DefaultURL: s.base}, fetch: func(ctx context.Context, q Query, c *Client) (map[string]any, error) {
			m := regexp.MustCompile(`(?i)^(H4610|C0930|H0930)-([A-Za-z0-9]+)$`).FindStringSubmatch(strings.TrimSpace(q.Number))
			if len(m) < 3 || !strings.EqualFold(m[1], s.prefix) {
				return nil, nil
			}
			detail := s.base + "/moviepages/" + m[2] + "/index.html"
			body, err := c.GetText(ctx, detail, q.Headers, q.Cookies, false)
			if err != nil {
				if isNotFound(err) {
					return nil, nil
				}
				return nil, err
			}
			own := regexp.MustCompile(`movie_id\s*:\s*'([A-Za-z0-9]+)'`).FindStringSubmatch(body)
			if len(own) < 2 || !strings.EqualFold(own[1], m[2]) {
				return nil, nil
			}
			doc, err := parseHTML(body)
			if err != nil {
				return nil, err
			}
			title := xfirst(doc, `//div[@class="moviePlay_title"]//h1//text()`)
			if title == "" {
				return nil, nil
			}
			ld := parseJSONLD(body)
			fields := map[string]any{"number": m[2], "title": title, "studio": s.studio}
			fields["actors"] = ldNames(ld["actor"])
			fields["plot"] = ldString(ld["description"])
			fields["release_date"] = firstN(ldString(ld["dateCreated"]), 10)
			fields["runtime"] = parseRuntime(ldString(ld["duration"]))
			fields["thumb_url"] = coverFromLD(ld["image"])
			if video, ok := ld["video"].(map[string]any); ok {
				if trailer := asString(video["contentUrl"]); trailer != "" {
					fields["fanart"] = []string{trailer}
				}
			}
			fields["tags"] = strings.Fields(xfirst(doc, `//dt[normalize-space()="プレイ内容"]/following-sibling::dd[1]/text()`))
			return fields, nil
		}})
	}
}

func parseJSONLD(body string) map[string]any {
	re := regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`)
	m := re.FindStringSubmatch(body)
	if len(m) < 2 {
		return nil
	}
	var out map[string]any
	if json.Unmarshal([]byte(m[1]), &out) != nil {
		return nil
	}
	return out
}

func asString(value any) string {
	if s, ok := value.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func ldString(value any) string { return asString(value) }

func firstN(value string, n int) string {
	if len(value) > n {
		return value[:n]
	}
	return value
}

func coverFromLD(value any) string {
	raw := asString(value)
	if strings.HasPrefix(raw, "//") {
		return "https:" + raw
	}
	return raw
}

func ldNames(value any) []string {
	switch list := value.(type) {
	case []any:
		out := make([]string, 0, len(list))
		for _, item := range list {
			if m, ok := item.(map[string]any); ok {
				if name := asString(m["name"]); name != "" {
					out = append(out, name)
				}
			}
		}
		return out
	case map[string]any:
		if name := asString(list["name"]); name != "" {
			return []string{name}
		}
	}
	return nil
}

func registerFC2() {
	Register(&funcScraper{p: Profile{ID: "fc2", Name: "FC2", DefaultURL: "https://adult.contents.fc2.com"}, fetch: func(ctx context.Context, q Query, c *Client) (map[string]any, error) {
		id := regexp.MustCompile(`(?i)^(?:FC2-?PPV-?|FC2-?)?(\d+)$`).FindStringSubmatch(strings.TrimSpace(q.Number))
		if len(id) < 2 {
			return nil, nil
		}
		base := firstNonEmpty(q.BaseURL, "https://adult.contents.fc2.com")
		detail := base + "/article/" + id[1] + "/"
		body, err := c.GetText(ctx, detail, q.Headers, q.Cookies, false)
		if err != nil {
			if isNotFound(err) {
				return nil, nil
			}
			return nil, err
		}
		doc, err := parseHTML(body)
		if err != nil {
			return nil, err
		}
		if _, err := htmlquery.Query(doc, `//div[@data-section="userInfo"]`); err != nil {
			return nil, nil
		}
		title := xfirst(doc, `//div[@class="items_article_MainitemThumb"]//img/@alt`)
		if title == "" {
			return nil, nil
		}
		fields := map[string]any{"number": "FC2-PPV-" + id[1], "title": title, "plot": xfirst(doc, `//meta[@name="description"]/@content`)}
		fields["studio"] = xfirst(doc, `//div[@class="items_article_headerInfo"]/ul/li[last()]/a/text()`)
		fields["poster_url"] = httpsPrefix(xfirst(doc, `//div[@class="items_article_MainitemThumb"]/span/img/@src`))
		fields["release_date"] = strings.ReplaceAll(releaseFromText(xfirst(doc, `//div[@class="items_article_softDevice"]/p[contains(text(),"販売日")]/text()`)), "/", "-")
		fields["tags"] = xall(doc, `//a[@class="tag tagTag"]/text()`)
		for _, raw := range xall(doc, `//ul[@class="items_article_SampleImagesArea"]/li/a/@href`) {
			fields["fanart"] = appendString(fields["fanart"], httpsPrefix(raw))
		}
		fields["thumb_url"] = firstOf(fields["fanart"])
		return fields, nil
	}})
}

func httpsPrefix(raw string) string {
	if strings.HasPrefix(raw, "//") {
		return "https:" + raw
	}
	return raw
}

func firstOf(value any) string {
	if list, ok := value.([]string); ok && len(list) > 0 {
		return list[0]
	}
	return ""
}

func releaseFromText(raw string) string {
	m := regexp.MustCompile(`(\d{4}/\d{1,2}/\d{1,2})`).FindStringSubmatch(raw)
	if len(m) < 2 {
		return ""
	}
	parts := strings.Split(m[1], "/")
	return fmt.Sprintf("%s-%s-%s", parts[0], pad2(parts[1]), pad2(parts[2]))
}

func registerAvbase() {
	Register(&funcScraper{p: Profile{ID: "avbase", Name: "AVBase", DefaultURL: "https://www.avbase.net"}, fetch: func(ctx context.Context, q Query, c *Client) (map[string]any, error) {
		base := firstNonEmpty(q.BaseURL, "https://www.avbase.net")
		key := workKey(q.Number)
		if key == "" {
			return nil, nil
		}
		var detail string
		for _, term := range avbaseForms(q.Number) {
			body, err := c.GetText(ctx, base+"/works?q="+url.QueryEscape(term), q.Headers, q.Cookies, false)
			if err != nil {
				if isNotFound(err) {
					continue
				}
				return nil, err
			}
			props := nextDataProps(body)
			works, _ := props["works"].([]any)
			picked := pickAvbaseWork(works, key)
			if picked == nil {
				continue
			}
			detail = base + "/works/" + avbaseWorkPath(picked)
			break
		}
		if detail == "" {
			return nil, nil
		}
		body, err := c.GetText(ctx, detail, q.Headers, q.Cookies, false)
		if err != nil {
			if isNotFound(err) {
				return nil, nil
			}
			return nil, err
		}
		work, _ := nextDataProps(body)["work"].(map[string]any)
		if work == nil {
			return nil, nil
		}
		return avbaseFields(work, detail), nil
	}})
}

func workKey(value string) string {
	compact := regexp.MustCompile(`[^0-9a-z]+`).ReplaceAllString(strings.ToLower(value), "")
	parts := regexp.MustCompile(`\d+|[a-z]+`).FindAllString(compact, -1)
	var b strings.Builder
	for _, part := range parts {
		if regexp.MustCompile(`^\d+$`).MatchString(part) {
			var n int
			if _, err := fmt.Sscanf(part, "%d", &n); err == nil {
				b.WriteString(fmt.Sprint(n))
				continue
			}
		}
		b.WriteString(part)
	}
	return b.String()
}

func avbaseForms(number string) []string {
	plain := strings.ReplaceAll(strings.ReplaceAll(number, "-", ""), " ", "")
	forms := []string{number}
	if plain != number {
		forms = append(forms, plain)
	}
	if !strings.Contains(number, "-") {
		if m := regexp.MustCompile(`^([A-Za-z]+)(\d+)$`).FindStringSubmatch(plain); len(m) > 2 {
			forms = append(forms, m[1]+"-"+m[2])
		}
	}
	return forms
}

func asMap(value any) map[string]any {
	if m, ok := value.(map[string]any); ok {
		return m
	}
	return nil
}

func pickAvbaseWork(works []any, key string) map[string]any {
	exact := make([]map[string]any, 0, len(works))
	loose := make(map[string][]map[string]any)
	for _, item := range works {
		work := asMap(item)
		if work == nil {
			continue
		}
		found := workKey(asString(work["work_id"]))
		if found == key {
			exact = append(exact, work)
		} else if numberMatch(found, key) == 1 {
			loose[found] = append(loose[found], work)
		}
	}
	if len(exact) > 0 {
		return exact[0]
	}
	if len(loose) == 1 {
		for _, list := range loose {
			if len(list) == 1 {
				return list[0]
			}
		}
	}
	return nil
}

func avbaseWorkPath(work map[string]any) string {
	prefix, id := asString(work["prefix"]), asString(work["work_id"])
	if prefix != "" {
		return url.PathEscape(prefix) + ":" + url.PathEscape(id)
	}
	return url.PathEscape(id)
}

func nextDataProps(body string) map[string]any {
	re := regexp.MustCompile(`(?s)<script id="__NEXT_DATA__"[^>]*>(.*?)</script>`)
	m := re.FindStringSubmatch(body)
	if len(m) < 2 {
		return nil
	}
	var data map[string]any
	if json.Unmarshal([]byte(m[1]), &data) != nil {
		return nil
	}
	return asMap(asMap(data["props"])["pageProps"])
}

func avbaseFields(work map[string]any, detail string) map[string]any {
	products := make([]map[string]any, 0)
	if list, ok := work["products"].([]any); ok {
		for _, item := range list {
			if product := asMap(item); product != nil {
				products = append(products, product)
			}
		}
	}
	fields := map[string]any{
		"number": asString(work["work_id"]),
		"title":  asString(work["title"]),
		"plot":   asString(work["description"]),
	}
	if date := regexp.MustCompile(`(\d{4}) (\w{3}) (\d{1,2})`).FindStringSubmatch(asString(work["min_date"])); len(date) > 3 {
		months := map[string]string{"Jan": "01", "Feb": "02", "Mar": "03", "Apr": "04", "May": "05", "Jun": "06", "Jul": "07", "Aug": "08", "Sep": "09", "Oct": "10", "Nov": "11", "Dec": "12"}
		if month := months[date[2]]; month != "" {
			fields["release_date"] = fmt.Sprintf("%s-%s-%s", date[1], month, pad2(date[3]))
		}
	}
	for _, cast := range asSlice(work["casts"]) {
		actor := asMap(asMap(cast)["actor"])
		if name := asString(actor["name"]); name != "" {
			fields["actors"] = appendString(fields["actors"], name)
		}
	}
	for _, genre := range asSlice(work["genres"]) {
		if name := asString(asMap(genre)["name"]); name != "" {
			fields["tags"] = appendString(fields["tags"], name)
		}
	}
	for _, product := range products {
		if fields["studio"] == nil {
			if maker := asMap(product["maker"])["name"]; asString(maker) != "" {
				fields["studio"] = asString(maker)
			}
		}
		if fields["publisher"] == nil {
			if label := asMap(product["label"])["name"]; asString(label) != "" {
				fields["publisher"] = asString(label)
			}
		}
		if fields["series"] == nil {
			if series := asMap(product["series"])["name"]; asString(series) != "" {
				fields["series"] = asString(series)
			}
		}
		if fields["runtime"] == nil {
			if volume := asString(asMap(product["iteminfo"])["volume"]); volume != "" {
				fields["runtime"] = parseRuntime(volume)
			}
		}
		if fields["thumb_url"] == nil {
			if cover := asString(product["image_url"]); cover != "" {
				fields["thumb_url"] = cover
			}
		}
		if fields["poster_url"] == nil {
			if poster := asString(product["thumbnail_url"]); poster != "" {
				fields["poster_url"] = poster
			}
		}
	}
	_ = detail
	return fields
}

func asSlice(value any) []any {
	if list, ok := value.([]any); ok {
		return list
	}
	return nil
}
