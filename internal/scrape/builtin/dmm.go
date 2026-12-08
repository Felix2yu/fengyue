package builtin

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type dmmScraper struct{}

func init() { Register(dmmScraper{}) }

var (
	dmmNumberRE  = regexp.MustCompile(`([a-z]+)-?(\d+)`)
	dmmDetailRE1 = regexp.MustCompile(`detailUrl\\":\\"(.*?)\\"`)
	dmmDetailRE2 = regexp.MustCompile(`"detailUrl":"(.*?)"`)
	dmmSampleRE  = regexp.MustCompile(`-(\d+)\.jpg$`)
	dmmCIDPathRE = regexp.MustCompile(`(?:cid|id|content)=([^/&?]+)`)
)

const dmmDigitalQuery = `query FetchDigitalContent($id: ID!) {
  ppvContent(id: $id) {
    title description deliveryStartDate duration
    actresses { name } directors { name } series { name }
    maker { name } label { name } genres { name }
    packageImage { largeUrl mediumUrl }
    sampleImages { imageUrl largeImageUrl }
  }
  reviewSummary(contentId: $id) { average }
}`

type dmmName struct {
	Name string `json:"name"`
}

type dmmDigitalResponse struct {
	Data struct {
		PPVContent *struct {
			Title             string    `json:"title"`
			Description       string    `json:"description"`
			DeliveryStartDate string    `json:"deliveryStartDate"`
			Duration          int       `json:"duration"`
			Actresses         []dmmName `json:"actresses"`
			Directors         []dmmName `json:"directors"`
			Series            *dmmName  `json:"series"`
			Maker             *dmmName  `json:"maker"`
			Label             *dmmName  `json:"label"`
			Genres            []dmmName `json:"genres"`
			PackageImage      *struct {
				LargeURL  string `json:"largeUrl"`
				MediumURL string `json:"mediumUrl"`
			} `json:"packageImage"`
			SampleImages []struct {
				ImageURL      string `json:"imageUrl"`
				LargeImageURL string `json:"largeImageUrl"`
			} `json:"sampleImages"`
		} `json:"ppvContent"`
		ReviewSummary *struct {
			Average float64 `json:"average"`
		} `json:"reviewSummary"`
	} `json:"data"`
}

func (dmmScraper) Profile() Profile {
	return Profile{
		ID: "dmm", Name: "DMM", DefaultURL: "https://www.dmm.co.jp",
	}
}

func (s dmmScraper) Fetch(ctx context.Context, q Query, c *Client) (map[string]any, error) {
	base := strings.TrimRight(firstNonEmpty(q.BaseURL, s.Profile().DefaultURL), "/")
	cookies := mergeCookies(map[string]string{"age_check_done": "1"}, q.Cookies)

	detailURL, err := s.search(ctx, q.Number, base, cookies, q.Headers, c)
	if err != nil {
		return nil, err
	}
	if detailURL == "" {
		return nil, nil
	}
	switch dmmCategory(detailURL) {
	case "digital":
		return s.fetchDigital(ctx, detailURL, q.Number, dmmGraphQLURL(q.BaseURL), c)
	case "fanza_tv", "dmm_tv":
		return nil, nil // 流媒体柜台字段与影片库不同构，不进入本轮核心链路。
	default:
		return s.fetchHTML(ctx, detailURL, q.Number, c, cookies)
	}
}

func dmmGraphQLURL(base string) string {
	if strings.TrimSpace(base) != "" {
		return strings.TrimRight(base, "/") + "/graphql"
	}
	return "https://api.video.dmm.co.jp/graphql"
}

func (s dmmScraper) fetchDigital(ctx context.Context, detailURL, number, graphqlURL string, c *Client) (map[string]any, error) {
	m := dmmCIDPathRE.FindStringSubmatch(detailURL)
	if len(m) != 2 {
		return nil, nil
	}
	cid := m[1]
	payload := map[string]any{
		"operationName": "FetchDigitalContent",
		"variables":     map[string]string{"id": cid},
		"query":         dmmDigitalQuery,
	}
	var response dmmDigitalResponse
	if err := c.PostJSON(ctx, graphqlURL, nil, payload, &response); err != nil {
		return nil, err
	}
	data := response.Data.PPVContent
	if data == nil || data.Title == "" {
		return nil, nil
	}
	names := func(items []dmmName) []string {
		out := make([]string, 0, len(items))
		for _, item := range items {
			if strings.TrimSpace(item.Name) != "" {
				out = append(out, strings.TrimSpace(item.Name))
			}
		}
		return out
	}
	thumb, poster := "", ""
	if data.PackageImage != nil {
		thumb = firstNonEmpty(data.PackageImage.LargeURL, data.PackageImage.MediumURL)
		poster = data.PackageImage.MediumURL
	}
	fanart := make([]string, 0, len(data.SampleImages))
	for _, image := range data.SampleImages {
		if url := dmmHighRes(firstNonEmpty(image.LargeImageURL, image.ImageURL)); url != "" {
			fanart = append(fanart, url)
		}
	}
	fields := map[string]any{
		"title":        data.Title,
		"number":       dmmCIDToNumber(cid, false),
		"release_date": data.DeliveryStartDate,
		"studio":       nameOf(data.Maker),
		"publisher":    nameOf(data.Label),
		"series":       nameOf(data.Series),
		"director":     names(data.Directors),
		"actors":       names(data.Actresses),
		"tags":         names(data.Genres),
		"plot":         data.Description,
		"poster_url":   poster,
		"thumb_url":    thumb,
		"fanart":       fanart,
		"score_max":    5.0,
	}
	if response.Data.ReviewSummary != nil {
		fields["score"] = response.Data.ReviewSummary.Average
	}
	if number != "" {
		fields["number"] = number
	}
	return fields, nil
}

func (s dmmScraper) fetchHTML(ctx context.Context, detailURL, number string, c *Client, cookies map[string]string) (map[string]any, error) {
	text, err := c.GetText(ctx, detailURL, nil, cookies, false)
	if err != nil {
		return nil, err
	}
	doc, err := parseHTML(text)
	if err != nil {
		return nil, fmt.Errorf("DMM 详情解析失败: %w", err)
	}
	title := xfirst(doc, "//h1/text()", `//h1[@id="title"]/text()`, `//h1[@class="item fn bold"]/text()`)
	if title == "" {
		return nil, nil
	}
	dd := func(label string) string {
		q := regexp.QuoteMeta(label)
		return xfirst(doc,
			fmt.Sprintf(`//dt[contains(text(),"%s")]/following-sibling::dd[1]//span[@class="content-detail__text"]/text()`, q),
			fmt.Sprintf(`//dt[contains(text(),"%s")]/following-sibling::dd[1]/text()`, q),
		)
	}
	table := func(label string) string {
		q := regexp.QuoteMeta(label)
		return xfirst(doc, fmt.Sprintf(`//th[contains(text(),"%s")]/following-sibling::td/a/text()`, q))
	}
	cover := xfirst(doc, `//meta[@property="og:image"]/@content`)
	cover = strings.ReplaceAll(cover, "ps.jpg", "pl.jpg")
	fanart := make([]string, 0)
	for _, raw := range xall(doc, `//div[@id='sample-image-block']//a/@href`) {
		if high := dmmHighRes(absURL(detailURL, raw)); high != "" {
			fanart = append(fanart, high)
		}
	}
	fields := map[string]any{
		"title":        title,
		"number":       number,
		"release_date": dmmDate(firstNonEmpty(dd("配信開始日"), dd("発売日"), table("発売日"))),
		"studio":       firstNonEmpty(dd("メーカー"), table("メーカー")),
		"publisher":    firstNonEmpty(dd("レーベル"), table("レーベル")),
		"series":       firstNonEmpty(dd("シリーズ"), table("シリーズ")),
		"director":     append(xall(doc, `//dt[contains(text(),"監督")]/following-sibling::dd[1]//span/text()`), xall(doc, `//th[contains(text(),"監督")]/following-sibling::td/a/text()`)...),
		"actors":       append(xall(doc, `//dt[contains(text(),"出演者")]/following-sibling::dd[1]//span/text()`), xall(doc, `//span[@id='performer']/a/text()`)...),
		"tags":         append(xall(doc, `//dt[contains(text(),"ジャンル")]/following-sibling::dd[1]//span/text()`), xall(doc, `//td[contains(text(),"ジャンル")]/following-sibling::td/a/text()`)...),
		"plot":         strings.Join(xall(doc, `//div[contains(@class,"wrapper-detailContents")]/following-sibling::div//p/text()`), "\n"),
		"thumb_url":    cover,
		"poster_url":   dmmPoster(cover),
		"fanart":       fanart,
		"score_max":    5.0,
	}
	if m := dmmCIDPathRE.FindStringSubmatch(detailURL); len(m) == 2 {
		fields["number"] = dmmCIDToNumber(m[1], dmmCategory(detailURL) == "mono" || dmmCategory(detailURL) == "rental")
	}
	return fields, nil
}

func (s dmmScraper) search(ctx context.Context, number, base string, cookies, headers map[string]string, c *Client) (string, error) {
	parts := dmmNumberRE.FindStringSubmatch(strings.ToLower(number))
	if len(parts) < 3 {
		return "", nil
	}
	prefix, digits := parts[1], parts[2]
	if len(digits) >= 5 && strings.HasPrefix(digits, "00") {
		digits = digits[2:]
	}
	padded := prefix + strings.Repeat("0", max(0, 5-len(digits))) + digits
	short := prefix + digits

	found := make([]string, 0)
	for _, term := range []string{padded, short} {
		target := base + "/search/=/searchstr=" + term + "/sort=ranking/"
		text, err := c.GetText(ctx, target, headers, cookies, false)
		if err != nil {
			if isNotFound(err) {
				continue
			}
			return "", err
		}
		raws := append(dmmDetailRE1.FindAllStringSubmatch(text, -1), dmmDetailRE2.FindAllStringSubmatch(text, -1)...)
		for _, raw := range raws {
			if len(raw) < 2 {
				continue
			}
			decoded := raw[1]
			if unquoted, err := strconv.Unquote(`"` + decoded + `"`); err == nil {
				decoded = unquoted
			}
			if strings.Contains(decoded, padded) || strings.Contains(decoded, short) {
				found = append(found, decoded)
			}
		}
		if len(found) > 0 {
			break
		}
	}
	if len(found) == 0 {
		return "", nil
	}
	sort.Slice(found, func(i, j int) bool {
		return dmmSelectionKey(found[i], padded, short) > dmmSelectionKey(found[j], padded, short)
	})
	return found[0], nil
}

func dmmSelectionKey(url, padded, short string) int {
	priority := map[string]int{
		"digital": 100, "tv.dmm.co.jp": 90, "tv.dmm.com": 80,
		"/mono/": 60, "/prime/": 50, "/monthly/": 40, "/rental/": 30,
	}[dmmCategory(url)]
	exact := 0
	if m := dmmCIDPathRE.FindStringSubmatch(strings.ToLower(url)); len(m) == 2 {
		if m[1] == padded || m[1] == short {
			exact = 1
		}
	}
	return priority*2 + exact
}

func dmmCategory(rawURL string) string {
	switch {
	case strings.Contains(rawURL, "tv.dmm.co.jp"):
		return "fanza_tv"
	case strings.Contains(rawURL, "tv.dmm.com"):
		return "dmm_tv"
	case strings.Contains(rawURL, "/digital/"), strings.Contains(rawURL, "video.dmm.co.jp"):
		return "digital"
	case strings.Contains(rawURL, "/mono/"):
		return "mono"
	case strings.Contains(rawURL, "/prime/"):
		return "prime"
	case strings.Contains(rawURL, "/monthly/"):
		return "monthly"
	case strings.Contains(rawURL, "/rental/"):
		return "rental"
	default:
		return "other"
	}
}

func nameOf(item *dmmName) string {
	if item == nil {
		return ""
	}
	return item.Name
}

func dmmDate(value string) string {
	value = strings.ReplaceAll(value, "/", "-")
	if m := regexp.MustCompile(`(\d{4}-\d{1,2}-\d{1,2})`).FindString(value); m != "" {
		return m
	}
	return ""
}

func dmmPoster(cover string) string {
	if !strings.HasSuffix(cover, "pl.jpg") {
		return ""
	}
	return strings.TrimSuffix(cover, "pl.jpg") + "ps.jpg"
}

func dmmHighRes(raw string) string {
	url := strings.Split(strings.Split(raw, "?")[0], "#")[0]
	m := dmmSampleRE.FindStringSubmatch(url)
	if len(m) != 2 {
		return ""
	}
	stem := strings.TrimSuffix(url[:len(url)-len(m[0])], "jp")
	return stem + "jp-" + m[1] + ".jpg"
}

func dmmCIDToNumber(cid string, retail bool) string {
	if retail {
		cleaned := regexp.MustCompile(`^(?:d\d+|\d+)`).ReplaceAllString(cid, "")
		if regexp.MustCompile(`^[a-z]`).MatchString(cleaned) {
			cid = cleaned
		}
	}
	cid = regexp.MustCompile(`^[a-z]_\d+`).ReplaceAllString(cid, "")
	cid = regexp.MustCompile(`(?:so|sp|tk|hd|hhb|hib)$`).ReplaceAllString(cid, "")
	m := regexp.MustCompile(`(\d*[a-z]+)(0*)(\d+)`).FindStringSubmatch(cid)
	if m == nil {
		return strings.ToUpper(cid)
	}
	digits := m[3]
	if retail {
		digits = m[2] + m[3]
	}
	return strings.ToUpper(m[1]) + "-" + digits
}
