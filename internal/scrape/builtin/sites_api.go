package builtin

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

func init() {
	registerD2PassFamily()
	registerWPWorksFamily()
	registerAvsox()
	registerPrestige()
	registerOfficial()
}

var d2passSites = []struct {
	id, name, base, pattern, studio, jacket, gallery string
}{
	{"onepondo", "1Pondo", "https://www.1pondo.tv", `^\d{6}_\d{3}$`, "一本道", "/dyn/dla/images/movies/%s/jacket/jacket.jpg", "/assets/sample/%s/popu/%s"},
	{"tenmusume", "10musume", "https://www.10musume.com", `^\d{6}_\d{2}$`, "天然むすめ", "/moviepages/%s/images/jacket.jpg", "/assets/sample/%s/%s"},
	{"pacopacomama", "PacoPacoMama", "https://www.pacopacomama.com", `^\d{6}_\d{3}$`, "パコパコママ", "", "/assets/sample/%s/l/%s"},
	{"muramura", "Muramura", "https://www.muramura.tv", `^\d{6}_\d{3,4}$`, "ムラムラ", "", ""},
}

func registerD2PassFamily() {
	for _, site := range d2passSites {
		s := site
		pattern := regexp.MustCompile(s.pattern)
		Register(&funcScraper{p: Profile{ID: s.id, Name: s.name, DefaultURL: s.base}, fetch: func(ctx context.Context, q Query, c *Client) (map[string]any, error) {
			number := strings.TrimSpace(q.Number)
			if !pattern.MatchString(number) {
				return nil, nil
			}
			base := firstNonEmpty(q.BaseURL, s.base)
			detail := base + "/dyn/phpauto/movie_details/movie_id/" + number + ".json"
			var movie map[string]any
			if err := c.GetJSON(ctx, detail, q.Headers, &movie); err != nil {
				if isNotFound(err) {
					return nil, nil
				}
				return nil, err
			}
			if !strings.EqualFold(asString(movie["MovieID"]), number) {
				return nil, nil
			}
			fields := map[string]any{
				"number":       asString(movie["MovieID"]),
				"title":        firstNonEmpty(asString(movie["Title"]), asString(movie["TitleEn"])),
				"studio":       s.studio,
				"release_date": asString(movie["Release"]),
				"plot":         firstNonEmpty(asString(movie["Desc"]), asString(movie["DescEn"])),
				"series":       asString(movie["Series"]),
				"tags":         toStringSlice(movie["UCNAME"]),
				"thumb_url":    asString(movie["ThumbHigh"]),
			}
			if seconds := intValue(movie["Duration"]); seconds > 0 {
				fields["runtime"] = seconds / 60
			}
			actors := toStringSlice(movie["ActressesJa"])
			if len(actors) == 0 {
				actors = toStringSlice(movie["ActressesEn"])
			}
			fields["actors"] = actors
			if s.jacket != "" {
				fields["poster_url"] = base + fmt.Sprintf(s.jacket, number)
			}
			if thumb := asString(movie["MovieThumb"]); thumb != "" {
				fields["poster_url"] = appendCandidate(fields["poster_url"], thumb)
			}
			for _, sample := range asSlice(movie["SampleFiles"]) {
				entry := asMap(sample)
				if asString(entry["URL"]) == "" {
					continue
				}
				if _, exists := fields["fanart"]; !exists {
					fields["fanart"] = asString(entry["URL"])
				}
				break
			}
			legacy := boolValue(movie["HasGallery"]) && !boolValue(movie["Gallery"])
			if boolValue(movie["Gallery"]) || boolValue(movie["HasGallery"]) {
				path := "/dyn/dla/json/movie_gallery"
				if legacy {
					path = "/dyn/phpauto/movie_galleries/movie_id"
				}
				var gallery struct {
					MovieID string `json:"MovieID"`
					Rows    []struct {
						Img       string `json:"Img"`
						Filename  string `json:"Filename"`
						Protected bool   `json:"Protected"`
					} `json:"Rows"`
				}
				if c.GetJSON(ctx, base+path+"/"+number+".json", q.Headers, &gallery) == nil &&
					(gallery.MovieID == "" || strings.EqualFold(gallery.MovieID, number)) {
					for _, row := range gallery.Rows {
						if row.Protected {
							continue
						}
						if !legacy && row.Img != "" {
							fields["fanart"] = appendStringValue(fields["fanart"], base+"/dyn/dla/images/"+row.Img)
						}
						if legacy && row.Filename != "" && s.gallery != "" {
							fields["fanart"] = appendStringValue(fields["fanart"], base+fmt.Sprintf(s.gallery, number, row.Filename))
						}
					}
				}
			}
			return fields, nil
		}})
	}
}

func appendCandidate(current any, value string) any {
	if current == nil || asString(current) == "" {
		return value
	}
	return []string{asString(current), value}
}

func appendStringValue(current any, value string) any {
	if list, ok := current.([]string); ok {
		return append(list, value)
	}
	if s, ok := current.(string); ok && s != "" {
		return []string{s, value}
	}
	return []string{value}
}

func boolValue(value any) bool {
	b, _ := value.(bool)
	return b
}

func intValue(value any) int {
	switch v := value.(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	return 0
}

func toStringSlice(value any) []string {
	out := make([]string, 0)
	for _, item := range asSlice(value) {
		if s := asString(item); s != "" {
			out = append(out, s)
		}
	}
	return out
}

var wpWorksSites = []struct {
	id, name, base, rest, studio, publisher string
	publishers                              map[string]string
}{
	{"dahlia", "DAHLIA", "https://dahlia-av.jp", "", "DAHLIA", "DAHLIA", nil},
	{"faleno", "FALENO", "https://faleno.jp", "/top", "FALENO", "FALENOstar", map[string]string{"mgold": "maryGOLD", "jimmy": "JimmyScandal"}},
}

func registerWPWorksFamily() {
	for _, site := range wpWorksSites {
		s := site
		Register(&funcScraper{p: Profile{ID: s.id, Name: s.name, DefaultURL: s.base}, fetch: func(ctx context.Context, q Query, c *Client) (map[string]any, error) {
			slug := regexp.MustCompile(`[^0-9a-z]`).ReplaceAllString(strings.ToLower(q.Number), "")
			if slug == "" {
				return nil, nil
			}
			base := firstNonEmpty(q.BaseURL, s.base)
			api := base + s.rest + "/wp-json/wp/v2/works?slug=" + url.QueryEscape(slug)
			var posts []map[string]any
			if err := c.GetJSON(ctx, api, q.Headers, &posts); err != nil {
				if isNotFound(err) {
					return nil, nil
				}
				return nil, err
			}
			var picked map[string]any
			for _, post := range posts {
				if strings.EqualFold(asString(post["slug"]), slug) {
					picked = post
					break
				}
			}
			if picked == nil {
				return nil, nil
			}
			acf := asMap(picked["acf"])
			images := asMap(picked["acf_custom_images"])
			actors := strings.FieldsFunc(asString(acf["出演女優"]), func(r rune) bool {
				return r == '/' || r == '、' || r == ' ' || r == '\t' || r == '\n'
			})
			title := asString(acf["作品名"])
			if title == "" {
				title = stripHTML(asString(asMap(picked["title"])["rendered"]))
			}
			for _, name := range actors {
				if strings.HasSuffix(title, name) {
					title = strings.TrimSpace(strings.TrimSuffix(title, name))
					break
				}
			}
			fields := map[string]any{
				"number":       numberFromSlug(asString(picked["slug"])),
				"title":        title,
				"studio":       s.studio,
				"publisher":    wpPublisher(s, asString(picked["slug"])),
				"release_date": asString(acf["発売日（表示用）"]),
				"runtime":      parseRuntime(asString(acf["収録時間"])),
				"plot":         asString(acf["作品紹介文"]),
				"actors":       actors,
				"poster_url":   asString(images["sub_photo_url"]),
				"thumb_url":    asString(images["main_photo_url"]),
				"fanart":       toStringSlice(images["gallery_urls"]),
			}
			return fields, nil
		}})
	}
}

func wpPublisher(site struct {
	id, name, base, rest, studio, publisher string
	publishers                              map[string]string
}, slug string) string {
	match := regexp.MustCompile(`^[a-z]+`).FindString(strings.ToLower(slug))
	if site.publishers != nil {
		if value, ok := site.publishers[match]; ok {
			return value
		}
	}
	return site.publisher
}

func numberFromSlug(slug string) string {
	match := regexp.MustCompile(`^([a-z]+)(\d+)([a-z]*)$`).FindStringSubmatch(strings.ToLower(slug))
	if len(match) < 2 {
		return strings.ToUpper(slug)
	}
	return strings.ToUpper(match[1]) + "-" + match[2] + strings.ToUpper(match[3])
}

func stripHTML(raw string) string {
	text := regexp.MustCompile(`<[^>]*>`).ReplaceAllString(raw, "")
	return strings.TrimSpace(text)
}

func registerAvsox() {
	Register(&funcScraper{p: Profile{ID: "avsox", Name: "AVSOX", DefaultURL: "https://avsox.click"}, fetch: func(ctx context.Context, q Query, c *Client) (map[string]any, error) {
		base := firstNonEmpty(q.BaseURL, "https://avsox.click")
		shell, err := c.GetText(ctx, base+"/cn/", q.Headers, q.Cookies, false)
		if err != nil {
			if isNotFound(err) {
				return nil, nil
			}
			return nil, err
		}
		token := ""
		if doc, parseErr := parseHTML(shell); parseErr == nil {
			token = xfirst(doc, `//meta[@name="csrf-token"]/@content`)
		}
		headers := map[string]string{
			"Accept":           "application/json, text/plain, */*",
			"Origin":           base,
			"X-Requested-With": "XMLHttpRequest",
		}
		if token != "" {
			headers["X-CSRF-Token"] = token
		}
		var search struct {
			Code int `json:"code"`
			Data []struct {
				MovieID     string `json:"movieId"`
				MovieFanHao string `json:"movieFanHao"`
			} `json:"data"`
		}
		searchHeaders := map[string]string{}
		for k, v := range headers {
			searchHeaders[k] = v
		}
		searchHeaders["Referer"] = base + "/cn/search/" + url.PathEscape(q.Number)
		if err := c.PostJSON(ctx, base+"/javu/data/api/search", searchHeaders, []any{map[string]any{"search": q.Number, "lang": "cn"}, 60, 1}, &search); err != nil {
			if isNotFound(err) {
				return nil, nil
			}
			return nil, err
		}
		id := ""
		for _, item := range search.Data {
			if strings.EqualFold(item.MovieFanHao, q.Number) {
				id = item.MovieID
				break
			}
			if id == "" && numberMatch(item.MovieFanHao, q.Number) == 1 {
				id = item.MovieID
			}
		}
		if id == "" {
			return nil, nil
		}
		detailHeaders := map[string]string{}
		for k, v := range headers {
			detailHeaders[k] = v
		}
		detailHeaders["Referer"] = base + "/cn/movies/" + id
		var response struct {
			Code int `json:"code"`
			Data struct {
				MovieID     string           `json:"movieId"`
				MovieFanHao string           `json:"movieFanHao"`
				Title       string           `json:"title"`
				TitleJA     string           `json:"title_ja"`
				TitleEN     string           `json:"title_en"`
				TitleCN     string           `json:"title_cn"`
				TitleTW     string           `json:"title_tw"`
				ReleaseDate string           `json:"releaseDate"`
				Length      int              `json:"length"`
				Description string           `json:"description"`
				PosterSmall string           `json:"posterSmall"`
				PosterLarge string           `json:"posterLarge"`
				SampleLarge []string         `json:"sampleLarge"`
				Studio      map[string]any   `json:"studio"`
				Star        []map[string]any `json:"star"`
				Genre       []map[string]any `json:"genre"`
				Director    map[string]any   `json:"director"`
				Label       map[string]any   `json:"label"`
				Series      map[string]any   `json:"series"`
			} `json:"data"`
		}
		if err := c.PostJSON(ctx, base+"/javu/data/api/getMovie", detailHeaders, []any{id, "cn"}, &response); err != nil {
			if isNotFound(err) {
				return nil, nil
			}
			return nil, err
		}
		movie := response.Data
		if movie.MovieFanHao == "" {
			return nil, nil
		}
		fields := map[string]any{
			"number":       movie.MovieFanHao,
			"title":        firstNonEmpty(movie.Title, movie.TitleJA, movie.TitleEN, movie.TitleCN, movie.TitleTW),
			"release_date": movie.ReleaseDate,
			"runtime":      movie.Length,
			"plot":         movie.Description,
			"poster_url":   movie.PosterSmall,
			"thumb_url":    movie.PosterLarge,
			"fanart":       movie.SampleLarge,
			"studio":       avsoxName(movie.Studio, "studio"),
			"publisher":    avsoxName(movie.Label, "label"),
			"series":       avsoxName(movie.Series, "series"),
			"director":     avsoxName(movie.Director, "director"),
		}
		for _, star := range movie.Star {
			if name := avsoxName(star, "star"); name != "" {
				fields["actors"] = appendStringValue(fields["actors"], name)
			}
		}
		for _, genre := range movie.Genre {
			if name := avsoxName(genre, "genre"); name != "" {
				fields["tags"] = appendStringValue(fields["tags"], name)
			}
		}
		return fields, nil
	}})
}

func avsoxName(entity map[string]any, prefix string) string {
	for _, suffix := range []string{"", "_ja", "_en", "_cn", "_tw"} {
		if name := asString(entity[prefix+"Name"+suffix]); name != "" {
			return name
		}
	}
	return ""
}

func registerPrestige() {
	Register(&funcScraper{p: Profile{ID: "prestige", Name: "PRESTIGE", DefaultURL: "https://www.prestige-av.com"}, fetch: func(ctx context.Context, q Query, c *Client) (map[string]any, error) {
		base := firstNonEmpty(q.BaseURL, "https://www.prestige-av.com")
		number := strings.ToUpper(strings.TrimSpace(q.Number))
		plain := strings.ReplaceAll(number, "-", "")
		var product map[string]any
		for _, sku := range []string{number, plain, "GOOE" + number, "GOOE" + plain} {
			var payload map[string]any
			if err := c.GetJSON(ctx, base+"/api/sku/item/"+sku, q.Headers, &payload); err != nil {
				continue
			}
			productRef := asMap(payload["product"])
			uuid := firstNonEmpty(asString(payload["productUuid"]), asString(productRef["uuid"]), asString(productRef["productUuid"]))
			if uuid == "" {
				continue
			}
			if err := c.GetJSON(ctx, base+"/api/product/"+uuid, q.Headers, &product); err == nil && len(product) > 0 {
				break
			}
		}
		if len(product) == 0 {
			var hits []map[string]any
			if c.GetJSON(ctx, base+"/api/search?isEnabledQuery=true&searchText="+url.QueryEscape(number)+"&isEnableAggregation=false", q.Headers, &hits) == nil {
				for _, hit := range hits {
					if numberMatch(asString(hit["skuId"]), number) == 2 || numberMatch(asString(hit["name"]), number) == 2 {
						uuid := asString(hit["productUuid"])
						if uuid != "" && c.GetJSON(ctx, base+"/api/product/"+uuid, q.Headers, &product) == nil {
							break
						}
					}
				}
			}
		}
		if len(product) == 0 {
			return nil, nil
		}
		skuID := ""
		if list, ok := product["sku"].([]any); ok {
			for _, item := range list {
				if candidate := asString(asMap(item)["deliveryItemId"]); candidate != "" {
					skuID = candidate
					break
				}
			}
		}
		if skuID == "" {
			return nil, nil
		}
		fields := map[string]any{
			"number":       regexp.MustCompile(`(?i)^(?:GOOE)?`).ReplaceAllString(skuID, ""),
			"title":        asString(product["title"]),
			"release_date": strings.SplitN(firstNonEmpty(asString(product["mgsStartAt"]), asString(product["createdAt"])), "T", 2)[0],
			"runtime":      product["playTime"],
			"studio":       "プレステージ",
			"publisher":    namedValue(product["label"]),
			"series":       namedValue(product["series"]),
			"plot":         asString(product["body"]),
			"actors":       namesOf(product["actress"]),
			"director":     firstNonEmpty(namesOf(product["directors"])...),
			"tags":         namesOf(product["genre"]),
		}
		if maker := namedValue(product["maker"]); maker != "" && asString(fields["publisher"]) == "" {
			fields["publisher"] = maker
		}
		media := func(key string) string {
			path := asString(asMap(product[key])["path"])
			if path == "" {
				return ""
			}
			if strings.HasPrefix(path, "http") {
				return path
			}
			return base + "/api/media/" + path
		}
		fields["poster_url"] = media("thumbnail")
		fields["thumb_url"] = media("packageImage")
		for _, item := range asSlice(product["media"]) {
			if path := asString(asMap(item)["path"]); path != "" {
				fields["fanart"] = appendStringValue(fields["fanart"], base+"/api/media/"+path)
			}
		}
		return fields, nil
	}})
}

func namedValue(value any) string {
	if m := asMap(value); m != nil {
		return asString(m["name"])
	}
	if list, ok := value.([]any); ok && len(list) > 0 {
		return namedValue(list[0])
	}
	return asString(value)
}

func namesOf(value any) []string {
	out := make([]string, 0)
	for _, item := range asSlice(value) {
		if m := asMap(item); m != nil {
			if name := asString(m["name"]); name != "" {
				out = append(out, name)
			}
		} else if name := asString(item); name != "" {
			out = append(out, name)
		}
	}
	return out
}

func registerOfficial() {
	Register(&funcScraper{p: Profile{ID: "official", Name: "Official", DefaultURL: ""}, fetch: func(ctx context.Context, q Query, c *Client) (map[string]any, error) {
		domain := officialDomain(q)
		if domain == "" {
			return nil, nil
		}
		compact := regexp.MustCompile(`[^0-9a-z]+`).ReplaceAllString(strings.ToLower(q.Number), "")
		detail := "https://" + domain + "/works/detail/" + compact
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
		numberField := xfirst(doc, `//div[@class="th"][contains(text(),"品番")]/following-sibling::div[@class="td"]//p/text()`)
		number := regexp.MustCompile(`[A-Z]+\d+`).FindString(numberField)
		if number == "" {
			return nil, nil
		}
		title, studio := officialTitle(body)
		fields := map[string]any{"number": number, "title": title, "studio": studio}
		fields["release_date"] = xfirst(doc, `//div[@class="th"][contains(text(),"発売日")]/following-sibling::div[@class="td"]//a/text()`)
		fields["runtime"] = parseRuntime(xfirst(doc, `//div[@class="th"][contains(text(),"収録時間")]/following-sibling::div[@class="td"]//p/text()`))
		fields["series"] = xfirst(doc, `//div[@class="th"][contains(text(),"シリーズ")]/following-sibling::div[@class="item"]//a/text()`)
		fields["plot"] = strings.Join(xall(doc, `//p[contains(@class,"p-workPage__text")]//text()`), "\n")
		fields["actors"] = xall(doc, `//div[@class="th"][contains(text(),"女優")]/following-sibling::div[@class="td"]//a[contains(@href,"/actress/detail/")]/text()`)
		fields["tags"] = xall(doc, `//div[@class="th"][contains(text(),"ジャンル")]/following-sibling::div[@class="td"]//a[contains(@href,"/works/list/genre/")]/text()`)
		for _, value := range xall(doc, `//div[@class="th"][normalize-space()="監督"]/following-sibling::div[@class="td"]//p/text()`) {
			if value != "---" {
				fields["director"] = value
				break
			}
		}
		slides := xall(doc, `//div[contains(@class,"p-slider")]//img[contains(@class,"swiper-lazy")]/@data-src`)
		if len(slides) == 0 {
			slides = xall(doc, `//div[contains(@class,"p-slider")]//img/@src`)
		}
		if len(slides) > 0 {
			fields["thumb_url"] = slides[0]
			fields["poster_url"] = officialPoster(slides[0])
			if len(slides) > 1 {
				fields["fanart"] = slides[1:]
			}
		}
		return fields, nil
	}})
}

var officialPrefixes = func() []string {
	out := make([]string, 0, len(officialSeriesDomains))
	for prefix := range officialSeriesDomains {
		out = append(out, prefix)
	}
	sort.Slice(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	return out
}()

func officialDomain(q Query) string {
	number := strings.ToUpper(q.Number)
	cleaned := regexp.MustCompile(`[-_0-9]+`).ReplaceAllString(number, "")
	if match := regexp.MustCompile(`^[A-Za-z]+`).FindString(cleaned); match != "" {
		if domain := officialSeriesDomains[strings.ToLower(match)]; domain != "" {
			return domain
		}
	}
	for _, prefix := range officialPrefixes {
		if strings.HasPrefix(number, strings.ToUpper(prefix)) {
			return officialSeriesDomains[prefix]
		}
	}
	return ""
}

func officialTitle(body string) (string, string) {
	doc, err := parseHTML(body)
	if err != nil {
		return "", ""
	}
	raw := strings.TrimSpace(xfirst(doc, `//title/text()`))
	title, suffix, found := strings.Cut(raw, " | ")
	if !found {
		return raw, ""
	}
	studio := ""
	if m := regexp.MustCompile(`【(.+?)】`).FindStringSubmatch(suffix); len(m) > 1 {
		studio = strings.TrimSpace(strings.SplitN(m[1], "(", 2)[0])
	}
	return title, studio
}

func officialPoster(thumb string) string {
	for _, pair := range [][2]string{{"-pl.jpg", "-ps.jpg"}, {"_2.jpg", "_1.jpg"}} {
		if strings.HasSuffix(thumb, pair[0]) {
			return strings.TrimSuffix(thumb, pair[0]) + pair[1]
		}
	}
	return ""
}
