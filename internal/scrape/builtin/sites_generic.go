package builtin

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/antchfx/htmlquery"
	"golang.org/x/net/html"
)

var runtimeDigitsRE = regexp.MustCompile(`\d+`)

// queryAll 执行写死在代码里的 XPath 查询；查询本身是常量，出错只可能来自
// 文档解析异常，这里记日志并返回空列表，不再把错误吞进 _。
func queryAll(n *html.Node, expr string) []*html.Node {
	nodes, err := htmlquery.QueryAll(n, expr)
	if err != nil {
		log.Printf("XPath 查询失败 %s: %v", expr, err)
		return nil
	}
	return nodes
}

func parseRuntime(text string) any {
	match := runtimeDigitsRE.FindString(text)
	if match == "" {
		return nil
	}
	value, err := strconv.Atoi(match)
	if err != nil || value <= 0 {
		return nil
	}
	return value
}

func init() {
	registerAirav()
	registerFreejavbt()
	registerGetchu()
	registerIqqtv()
	registerXcity()
	registerGiga()
	registerJavLibrary()
	registerFC2Club()
	registerFC2PPVDB()
	registerKin8()
}

func registerAirav() {
	const defaultBase = "https://airav.io"
	Register(&ruleScraper{
		p: Profile{ID: "airav", Name: "Airav", DefaultURL: defaultBase},
		// search 直接返回命中的详情地址，交给 Fetch 按详情页解析。
		search: func(ctx context.Context, q Query, c *Client) (string, error) {
			terms := []string{q.Number}
			if m := regexp.MustCompile(`(?i)fc2-?ppv-?(\d+)|fc2-?(\d+)`).FindStringSubmatch(q.Number); len(m) > 2 {
				id := m[1]
				if id == "" {
					id = m[2]
				}
				terms = append([]string{"FC2-PPV-" + id}, terms...)
			} else if _, bare := splitSourceLabel(q.Number); bare != q.Number {
				terms = append(terms, bare)
			}
			base := strings.TrimRight(firstNonEmpty(q.BaseURL, defaultBase), "/")
			for _, term := range terms {
				u := base + "/search_result?kw=" + url.QueryEscape(term)
				body, err := c.GetText(ctx, u, ruleHeaders(nil, q.Headers), q.Cookies, false)
				if err != nil {
					if isNotFound(err) {
						continue
					}
					return "", err
				}
				doc, err := parseHTML(body)
				if err != nil {
					return "", err
				}
				items := queryAll(doc, `//div[contains(@class,"oneVideo")]`)
				for _, item := range items {
					href := xfirst(item, `.//a/@href`)
					heading := xfirst(item, `.//h5`)
					token := leadingToken(heading)
					if href != "" && matchesSourceNumber(token, q.Number) {
						return absURL(u, href), nil
					}
				}
			}
			return "", nil
		},
		parse: func(_ context.Context, doc *html.Node, detailURL, _ string, _ Query, _ *Client) (map[string]any, error) {
			pageNumber := xfirst(doc, `//li[contains(text(),"番")]/span/text()`)
			_, pageNumber = splitSourceLabel(pageNumber)
			heading := xfirst(doc, `//div[contains(@class,"video-title")]//h1/text()`)
			if pageNumber == "" || heading == "" {
				return nil, nil
			}
			fields := map[string]any{"number": pageNumber}
			token := leadingToken(heading)
			_, tokenNumber := splitSourceLabel(token)
			if numberMatch(tokenNumber, pageNumber) == 2 {
				fields["title"] = strings.TrimSpace(heading[len(token):])
			} else {
				fields["title"] = heading
			}
			cover := absURL(detailURL, xfirst(doc, `//meta[@property="og:image"]/@content`))
			return mergeRuleFields(fields, ruleFields(doc,
				map[string][]string{
					"studio":       {`//a[contains(@href,"tag?fid=")]/text()`},
					"release_date": {`//div[contains(@class,"video-item")]//i[contains(@class,"fa-clock")]/parent::*/text()`},
					"plot":         {`//div[contains(@class,"video-info")]/p/text()`},
				},
				map[string][]string{
					"actors": {`//a[contains(@href,"actor?id=")]/text()`},
					"tags":   {`//a[contains(@href,"tag?tid=")]/text()`},
					"fanart": {`//div[contains(@class,"video-info")]//img/@src`},
				}), cover, ""), nil
		},
	})
}

func mergeRuleFields(base map[string]any, extra map[string]any, cover, poster string) map[string]any {
	for key, value := range extra {
		if _, exists := base[key]; !exists {
			base[key] = value
		}
	}
	if cover != "" {
		if _, exists := base["thumb_url"]; !exists {
			base["thumb_url"] = cover
		}
	}
	if poster != "" {
		if _, exists := base["poster_url"]; !exists {
			base["poster_url"] = poster
		}
	}
	return base
}

func registerFreejavbt() {
	numberFromURL := func(raw string) string {
		path := strings.SplitN(raw, "?", 2)[0]
		path = strings.TrimRight(path, "/")
		if path == "" {
			return ""
		}
		last := path[strings.LastIndex(path, "/")+1:]
		decoded, err := url.PathUnescape(last)
		if err != nil {
			return last
		}
		return decoded
	}
	Register(&ruleScraper{
		p:       Profile{ID: "freejavbt", Name: "FreeJavBT", DefaultURL: "https://freejavbt.com"},
		results: `//div[contains(@class,"category-page") and contains(@class,"video-list-item")]`,
		href:    `.//a/@href`,
		search: func(ctx context.Context, q Query, c *Client) (string, error) {
			for _, term := range numberVariants(q.Number) {
				u := "https://freejavbt.com/search/" + term
				body, err := c.GetText(ctx, u, ruleHeaders(nil, q.Headers), q.Cookies, false)
				if err != nil {
					if isNotFound(err) {
						continue
					}
					return "", err
				}
				doc, err := parseHTML(body)
				if err != nil {
					return "", err
				}
				items := queryAll(doc, `//div[contains(@class,"category-page") and contains(@class,"video-list-item")]`)
				for _, item := range items {
					href := xfirst(item, `.//a/@href`)
					if href != "" && numberMatch(numberFromURL(href), q.Number) == 2 {
						return absURL(u, href), nil
					}
				}
			}
			return "", nil
		},
		parse: func(_ context.Context, doc *html.Node, detailURL, number string, _ Query, _ *Client) (map[string]any, error) {
			title := strings.TrimSpace(xfirst(doc, `string(//h1)`))
			if title == "" {
				return nil, nil
			}
			title = regexp.MustCompile(`\s*(?:免費AV在線看|免费AV在线看|Watch for free|Смотреть онлайн)\s*$`).ReplaceAllString(title, "")
			if len(number) <= len(title) && strings.EqualFold(title[:len(number)], number) {
				title = strings.TrimSpace(title[len(number):])
			}
			fields := map[string]any{"number": numberFromURL(detailURL), "title": title}
			rows := queryAll(doc, `//div[contains(@class,"single-video-meta")][not(.//a)]`)
			for _, row := range rows {
				text := strings.TrimSpace(htmlquery.InnerText(row))
				if i := strings.Index(text, ":"); i >= 0 {
					text = strings.TrimSpace(text[i+1:])
				}
				if regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`).MatchString(text) {
					if _, ok := fields["release_date"]; !ok {
						fields["release_date"] = text
					}
				} else if runtime := parseRuntime(text); runtime != nil {
					if _, ok := fields["runtime"]; !ok {
						fields["runtime"] = runtime
					}
				}
			}
			cover := xfirst(doc, `//meta[@property="og:image"]/@content`)
			return mergeRuleFields(fields, ruleFields(doc, map[string][]string{
				"series": {`//div[contains(@class,"series")]//a/text()`},
			}, map[string][]string{
				"actors":   {`//a[contains(@class,"actress")]/text()`},
				"director": {`//div[contains(@class,"director")]//a/text()`},
				"tags":     {`//div[contains(@class,"single-video-meta")]//a[contains(@class,"btn-danger")]/text()`},
				"fanart":   {`//div[contains(@class,"preview")]//a[contains(@class,"tile-item")]/@href`},
			}), cover, ""), nil
		},
	})
}

func registerGetchu() {
	Register(&ruleScraper{
		p:       Profile{ID: "getchu", Name: "Getchu", DefaultURL: "http://www.getchu.com"},
		results: `//a[contains(@href,"soft.phtml")]`,
		href:    `./@href`,
		cookies: map[string]string{"getchu_adalt_flag": "getchu.com", "gc": "gc"},
		search: func(ctx context.Context, q Query, c *Client) (string, error) {
			return "http://www.getchu.com/php/nsearch.phtml?search_keyword=" + url.QueryEscape(q.Number) + "&gc=gc", nil
		},
		headers: map[string]string{},
		parse: func(_ context.Context, doc *html.Node, detailURL, _ string, _ Query, _ *Client) (map[string]any, error) {
			title := xfirst(doc, `//h1[@id="soft-title"]/text()`)
			if title == "" {
				return nil, nil
			}
			fields := map[string]any{"number": leadingToken(title), "title": title}
			cover := absURL(detailURL, xfirst(doc, `//img[@class="product_img"]/@src`))
			return mergeRuleFields(fields, ruleFields(doc, map[string][]string{
				"release_date": {`//td[contains(text(),"発売日")]/following-sibling::td/text()`},
				"studio":       {`//td[contains(text(),"ブランド")]/following-sibling::td/a/text()`},
			}, map[string][]string{
				"tags": {`//a[contains(@href,"genre")]/text()`},
			}), cover, ""), nil
		},
	})
}

// iqqtvNumberFromTitle 取详情标题末段的番号：剥除来源名前缀与 -PPV 标记。
func iqqtvNumberFromTitle(title string) string {
	parts := strings.Fields(title)
	number := title
	if len(parts) > 1 {
		number = parts[len(parts)-1]
	}
	_, bare := splitSourceLabel(number)
	return strings.Trim(strings.ReplaceAll(bare, "-PPV", ""), " _-")
}

func registerIqqtv() {
	const defaultBase = "https://iqqbl.com"
	excluded := []string{"克破", "无码破解", "無碼破解", "无码流出", "無碼流出"}
	Register(&ruleScraper{
		p:       Profile{ID: "iqqtv", Name: "IQQTV", DefaultURL: defaultBase},
		results: `//span[@class="title"]`,
		href:    `./a/@href`,
		title:   `./a/@title`,
		limit:   30,
		headers: map[string]string{"Accept-Language": "zh-CN,zh;q=0.9"},
		accept: func(title string, q Query) bool {
			for _, token := range strings.Fields(title) {
				if matchesSourceNumber(token, q.Number) {
					return true
				}
			}
			return false
		},
		search: func(ctx context.Context, q Query, _ *Client) (string, error) {
			base := strings.TrimRight(firstNonEmpty(q.BaseURL, defaultBase), "/")
			return base + "/cn/search.php?kw=" + url.QueryEscape(q.Number), nil
		},
		parse: func(_ context.Context, doc *html.Node, detailURL, _ string, _ Query, _ *Client) (map[string]any, error) {
			title := xfirst(doc, `//h1[@class="h4 b"]/text()`)
			if title == "" || strings.Contains(title, "克破") || strings.Contains(title, "无码破解") {
				return nil, nil
			}
			number := xfirst(doc, `//div[@class="number"]/text()`)
			if number != "" {
				_, number = splitSourceLabel(number)
			} else {
				number = iqqtvNumberFromTitle(title)
			}
			if len(strings.Fields(title)) > 1 {
				parts := strings.Fields(title)
				parts = parts[:len(parts)-2]
				title = strings.Join(parts, " ")
			}
			fields := map[string]any{"number": number, "title": title}
			fields["release_date"] = strings.ReplaceAll(xfirst(doc, `//div[@class="date"]/text()`), "/", "-")
			studio := xfirst(doc, `//a[contains(@href,"fac")]/div[@itemprop]/text()`)
			fields["studio"] = studio
			fields["publisher"] = studio
			return mergeRuleFields(fields, ruleFields(doc, map[string][]string{
				"series": {`//a[contains(@href, "series")]/text()`},
				"plot":   {`//div[contains(@class,"intro")]/p/text()`},
			}, map[string][]string{
				"actors": {`//div[contains(@class,"tag-info")]//a[contains(@href,"actor")]/span/text()`},
				"tags":   {`//div[contains(@class,"tag-info")]//a[contains(@href,"tag")]/text()`},
			}), xfirst(doc, `//meta[@property="og:image"]/@content`), ""), nil
		},
	})
	_ = excluded
}

func registerXcity() {
	Register(&ruleScraper{
		p:       Profile{ID: "xcity", Name: "XCity", DefaultURL: "https://xcity.jp"},
		results: `//table[contains(@class,"resultList")]//a[contains(@href,"/avod/detail/")]`,
		href:    `./@href`,
		limit:   3,
		headers: map[string]string{"Referer": "https://xcity.jp/main/"},
		search: func(ctx context.Context, q Query, c *Client) (string, error) {
			return "https://xcity.jp/result_published/?q=" + strings.ReplaceAll(q.Number, "-", "") + "&num=30", nil
		},
		parse: func(_ context.Context, doc *html.Node, detailURL, number string, _ Query, _ *Client) (map[string]any, error) {
			title := xfirst(doc, `//span[@id="program_detail_title"]/text()`)
			found := xfirst(doc, `//span[@id="hinban"]/text()`)
			if title == "" || !numberMatches(found, number) {
				return nil, nil
			}
			absolute := func(raw string) string {
				if strings.HasPrefix(raw, "//") {
					return "https:" + raw
				}
				return absURL(detailURL, raw)
			}
			fields := map[string]any{"number": found, "title": title}
			fields["runtime"] = parseRuntime(xfirst(doc, `//li[span[normalize-space()="収録時間"]]/text()[normalize-space()]`))
			fields["release_date"] = xfirst(doc, `//li[span[normalize-space()="発売日"]]/text()[normalize-space()]`)
			cover := absolute(xfirst(doc, `//div[@class="photo"]//a[contains(@href,"/package-b/")]/@href`))
			poster := absolute(xfirst(doc, `//div[@class="photo"]//img/@src`))
			for _, raw := range xall(doc, `//div[@id="sample_images"]//a[contains(@href,"/scene/")]/@href`) {
				fields["fanart"] = appendString(fields["fanart"], strings.ReplaceAll(absolute(raw), "/scene/small/", "/scene/large/"))
			}
			return mergeRuleFields(fields, ruleFields(doc, map[string][]string{
				"studio":    {`//span[@id="program_detail_maker_name"]/text()`},
				"publisher": {`//span[@id="program_detail_label_name"]/text()`},
				"series":    {`//li[span[normalize-space()="シリーズ"]]//a//text()[normalize-space()]`},
				"plot":      {`//p[contains(@class,"lead")]//text()`},
			}, map[string][]string{
				"actors": {`//li[span[normalize-space()="出演"]]//a[contains(@href,"/idol/detail/")]/text()`},
				"tags":   {`//li[span[normalize-space()="ジャンル"]]//a[contains(@href,"/avod/genre/")]/text()`},
			}), cover, poster), nil
		},
	})
}

func appendString(current any, value string) any {
	if value == "" {
		return current
	}
	switch list := current.(type) {
	case []string:
		return append(list, value)
	default:
		return []string{value}
	}
}

func fieldString(fields map[string]any, key string) string {
	if value, ok := fields[key].(string); ok {
		return value
	}
	return ""
}

func registerGiga() {
	Register(&ruleScraper{
		p:       Profile{ID: "giga", Name: "GIGA", DefaultURL: "https://www.giga-web.jp"},
		results: `//div[contains(@class,"thumBox")]//a`,
		href:    `./@href`,
		headers: map[string]string{"Referer": "https://www.giga-web.jp/"},
		search: func(ctx context.Context, q Query, c *Client) (string, error) {
			u := "https://www.giga-web.jp/search/?keyword=" + url.QueryEscape(q.Number)
			body, err := c.GetText(ctx, u, ruleHeaders(map[string]string{"Referer": "https://www.giga-web.jp/"}, q.Headers), q.Cookies, false)
			if err != nil {
				return "", err
			}
			doc, err := parseHTML(body)
			if err != nil {
				return "", err
			}
			for _, href := range xall(doc, `//div[contains(@class,"thumBox")]//a/@href`) {
				if strings.Contains(href, "/product/index.php") {
					return absURL(u, href), nil
				}
			}
			return "", nil
		},
		parse: func(_ context.Context, doc *html.Node, detailURL, _ string, _ Query, _ *Client) (map[string]any, error) {
			title := xfirst(doc, `//div[@id="works_pic"]//h5/text()`)
			if title == "" {
				return nil, nil
			}
			field := func(label string) string {
				return xfirst(doc, fmt.Sprintf(`//div[@id="works_txt"]//dl[dt[text()="%s"]]/dd/text()`, label))
			}
			fields := map[string]any{
				"number":       field("作品番号"),
				"title":        title,
				"studio":       "GIGA",
				"release_date": field("DVDリリース日"),
				"runtime":      parseRuntime(field("収録時間")),
			}
			cover := absURL(detailURL, xfirst(doc, `//div[@id="works_pic"]//img/@src`))
			for _, raw := range xall(doc, `//div[contains(@class,"gasatsu_images_pc")]//img/@src`) {
				fields["fanart"] = appendString(fields["fanart"], absURL(detailURL, raw))
			}
			return mergeRuleFields(fields, ruleFields(doc, map[string][]string{
				"plot": {`//div[@id="story_list2"]//li[contains(@class,"story_window")]//text()[not(ancestor::a)]`},
			}, map[string][]string{
				"actors":   {`//div[@id="works_txt"]//a[contains(@href,"actor_id")]/text()`},
				"director": {`//div[@id="works_txt"]//dl[dt[text()="監督"]]/dd//a/text()`, `//div[@id="works_txt"]//dl[dt[text()="監督"]]/dd/text()`},
				"tags":     {`(//div[@id="tag"])[1]//a[contains(@href,"tag_id=")]/text()`},
			}), cover, ""), nil
		},
	})
}

func registerJavLibrary() {
	Register(&ruleScraper{
		p:       Profile{ID: "javlibrary", Name: "JAVLibrary", DefaultURL: "https://www.javlibrary.com", NeedsBrowser: true},
		results: `//div[@class="video"]`,
		href:    `.//a[@href]/@href`,
		title:   `.//a[@href]/@title`,
		search: func(ctx context.Context, q Query, c *Client) (string, error) {
			u := "https://www.javlibrary.com/cn/vl_searchbyid.php?keyword=" + url.QueryEscape(q.Number)
			body, err := c.GetText(ctx, u, ruleHeaders(nil, q.Headers), q.Cookies, true)
			if err != nil {
				return "", err
			}
			doc, err := parseHTML(body)
			if err != nil {
				return "", err
			}
			items := queryAll(doc, `//div[@class="video"]`)
			if len(items) == 0 {
				found := xfirst(doc, `//div[@id="video_id"]//td[@class="text"]/text()`)
				canonical := xfirst(doc, `//link[@rel="canonical"]/@href`)
				if canonical != "" && numberMatches(found, q.Number) {
					return absURL(u, canonical), nil
				}
				return "", nil
			}
			var fallback string
			for _, item := range items {
				href := xfirst(item, `.//a[@href]/@href`)
				if href == "" {
					continue
				}
				full := absURL(u, href)
				if fallback == "" {
					fallback = full
				}
				if strings.Contains(strings.ToUpper(xfirst(item, `.//a[@href]/@title`)), strings.ToUpper(q.Number)) {
					return full, nil
				}
			}
			return fallback, nil
		},
		parse: func(_ context.Context, doc *html.Node, _ string, number string, _ Query, _ *Client) (map[string]any, error) {
			found := xfirst(doc, `//div[@id="video_id"]//td[@class="text"]/text()`)
			if !numberMatches(found, number) {
				return nil, nil
			}
			fields := map[string]any{"number": found}
			scoreText := xfirst(doc, `//span[@class="score"]/text()`)
			if match := regexp.MustCompile(`\(([\d.]+)\)`).FindStringSubmatch(scoreText); len(match) > 1 {
				fields["score"] = match[1]
				fields["score_max"] = 10
			}
			return mergeRuleFields(fields, ruleFields(doc, map[string][]string{
				"title":        {`//h3[contains(@class,"post-title")]/a/text()`},
				"release_date": {`//div[@id="video_date"]//td[@class="text"]/text()`},
				"director":     {`//div[@id="video_director"]//td[@class="text"]//a/text()`},
				"studio":       {`//div[@id="video_maker"]//td[@class="text"]//a/text()`},
				"publisher":    {`//div[@id="video_label"]//td[@class="text"]//a/text()`},
			}, map[string][]string{
				"actors": {`//span[@class="cast"]/span[@class="star"]/a/text()`},
				"tags":   {`//div[@id="video_genres"]//td[@class="text"]/span[@class="genre"]/a/text()`},
			}), xfirst(doc, `//img[@id="video_jacket_img"]/@src`), ""), nil
		},
	})
}

func registerFC2Club() {
	Register(&ruleScraper{
		p: Profile{ID: "fc2club", Name: "FC2Club", DefaultURL: "https://fc2club.top"},
		search: func(_ context.Context, q Query, _ *Client) (string, error) {
			num := regexp.MustCompile(`(?i)fc2[-_]?(?:ppv[-_]?)?`).ReplaceAllString(q.Number, "")
			return "https://fc2club.top/html/FC2-" + num + ".html", nil
		},
		parse: func(_ context.Context, doc *html.Node, detailURL, _ string, _ Query, _ *Client) (map[string]any, error) {
			title := xfirst(doc, `//div[@class="show-top-grids"]//h3/text()`)
			if title == "" {
				return nil, nil
			}
			num := ""
			if m := regexp.MustCompile(`FC2-(\d+)`).FindStringSubmatch(detailURL); len(m) > 1 {
				num = m[1]
			}
			fields := map[string]any{"number": "FC2-" + num, "title": title}
			release := ""
			for _, raw := range xall(doc, `//p/text()`) {
				if strings.Contains(raw, "日期") {
					if m := regexp.MustCompile(`(\d{4}[-/]\d{2}[-/]\d{2})`).FindStringSubmatch(raw); len(m) > 1 {
						release = m[1]
					}
					break
				}
			}
			fields["release_date"] = release
			return mergeRuleFields(fields, ruleFields(doc, map[string][]string{}, map[string][]string{
				"actors": {`//ul[@class="slides"]//h5[@class="title"]/text()`},
				"tags":   {`//a[contains(@href,"/tag/")]/text()`},
			}), xfirst(doc, `//div[@class="show-top-grids"]//img/@src`), ""), nil
		},
	})
}

func registerFC2PPVDB() {
	Register(&ruleScraper{
		p: Profile{ID: "fc2ppvdb", Name: "FC2PPVDB", DefaultURL: "https://fc2ppvdb.com"},
		search: func(_ context.Context, q Query, _ *Client) (string, error) {
			num := regexp.MustCompile(`(?i)fc2[-_]?(?:ppv[-_]?)?`).ReplaceAllString(q.Number, "")
			return "https://fc2ppvdb.com/articles/" + num, nil
		},
		parse: func(_ context.Context, doc *html.Node, detailURL, _ string, _ Query, _ *Client) (map[string]any, error) {
			title := xfirst(doc, `//h1[@class="title"]/text()`, `//h2[@class="title"]/text()`)
			if title == "" {
				return nil, nil
			}
			num := ""
			if m := regexp.MustCompile(`/articles/(\d+)`).FindStringSubmatch(detailURL); len(m) > 1 {
				num = m[1]
			}
			fields := map[string]any{"number": "FC2-" + num, "title": title}
			fields["release_date"] = firstNonEmpty(xfirst(doc, `//time/@datetime`), xfirst(doc, `//time/text()`))
			return mergeRuleFields(fields, ruleFields(doc, map[string][]string{}, map[string][]string{
				"actors": {`//a[contains(@href,"/actresses/")]/text()`},
				"tags":   {`//a[contains(@href,"/tags/")]/text()`},
			}), xfirst(doc, `//div[@class="article-image"]//img/@src`), ""), nil
		},
	})
}

func registerKin8() {
	Register(&ruleScraper{
		p: Profile{ID: "kin8", Name: "KIN8", DefaultURL: "https://www.kin8tengoku.com"},
		search: func(_ context.Context, q Query, _ *Client) (string, error) {
			m := regexp.MustCompile(`(?i)^KIN8(?:TENGOKU)?[-_ ]?(\d+)$`).FindStringSubmatch(strings.TrimSpace(q.Number))
			if len(m) < 2 {
				return "", nil
			}
			digits := strings.TrimLeft(m[1], "0")
			if digits == "" || len(digits) > 4 {
				return "", nil
			}
			return fmt.Sprintf("https://www.kin8tengoku.com/movie/%04s", digits), nil
		},
		parse: func(_ context.Context, doc *html.Node, detailURL, _ string, _ Query, _ *Client) (map[string]any, error) {
			title := strings.TrimSpace(strings.SplitN(xfirst(doc, `//meta[@property="og:title"]/@content`, `//title/text()`), "|", 2)[0])
			if title == "" {
				return nil, nil
			}
			num := ""
			if m := regexp.MustCompile(`/movie/(\d+)`).FindStringSubmatch(detailURL); len(m) > 1 {
				num = m[1]
			}
			fields := map[string]any{"number": num, "title": title}
			return mergeRuleFields(fields, ruleFields(doc, map[string][]string{}, map[string][]string{
				"actors": {`//div[starts-with(@class,"Movie_Detail_actor_")]//a/text()`},
				"tags":   {`//div[contains(@class,"Movie_Detail_actor-type")]//a/text()`},
			}), xfirst(doc, `//meta[@property="og:image"]/@content`), ""), nil
		},
	})
}

// leadingToken 取标题开头的番号候选。
func leadingToken(title string) string {
	parts := strings.Fields(strings.TrimSpace(title))
	if len(parts) == 0 {
		return ""
	}
	return parts[0]
}
