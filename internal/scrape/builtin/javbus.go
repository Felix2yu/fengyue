package builtin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/antchfx/htmlquery"
)

type javBusScraper struct{}

func init() { Register(javBusScraper{}) }

var javBusCoverRE = regexp.MustCompile(`/(pics|imgs)/cover/([^/]+?)(?:_b)?\.jpg`)

func (javBusScraper) Profile() Profile {
	return Profile{
		ID: "javbus", Name: "JavBus", DefaultURL: "https://www.javbus.com", NeedsBrowser: true,
	}
}

func (s javBusScraper) Fetch(ctx context.Context, q Query, c *Client) (map[string]any, error) {
	base := strings.TrimRight(firstNonEmpty(q.BaseURL, s.Profile().DefaultURL), "/")
	cookies := mergeCookies(map[string]string{"dv": "1"}, q.Cookies)
	headers := mergeCookies(map[string]string{
		"Accept-Language": "zh-CN,zh;q=0.9,en;q=0.8,ja;q=0.7",
	}, q.Headers)

	detailURL, err := s.search(ctx, q.Number, base, cookies, headers, c)
	if err != nil {
		return nil, err
	}
	if detailURL == "" {
		return nil, nil
	}
	text, err := c.GetText(ctx, detailURL, headers, cookies, true)
	if err != nil {
		return nil, err
	}
	doc, err := parseHTML(text)
	if err != nil {
		return nil, fmt.Errorf("JavBus 详情解析失败: %w", err)
	}
	title := xfirst(doc, "//h3/text()")
	if title == "" {
		return nil, nil
	}
	number := xfirst(doc,
		`//span[@class="header"][contains(text(),"識別碼:")]/following-sibling::span/text()`,
		`//span[@class="header"][contains(text(),"识别码:")]/following-sibling::span/text()`,
	)

	cover := xfirst(doc, `//a[@class="bigImage"]/@href`)
	fanart := make([]string, 0)
	for _, raw := range xall(doc, `//div[@id='sample-waterfall']/a/@href`) {
		if absolute := absURL(detailURL, raw); absolute != "" {
			fanart = append(fanart, absolute)
		}
	}

	fields := map[string]any{
		"title":        title,
		"number":       firstNonEmpty(number, q.Number),
		"release_date": xfirst(doc, `//span[@class="header"][contains(text(),"發行日期:")]/parent::p/text()`),
		"studio":       xfirst(doc, `//a[contains(@href,"/studio/")]/text()`),
		"publisher":    xfirst(doc, `//a[contains(@href,"/label/")]/text()`),
		"director":     xall(doc, `//a[contains(@href,"/director/")]/text()`),
		"series":       xfirst(doc, `//a[contains(@href,"/series/")]/text()`),
		"actors":       xall(doc, `//div[@class="star-name"]/a/text()`),
		"tags":         xall(doc, `//span[@class="genre"]/label/a[contains(@href,"/genre/")]/text()`),
		"poster_url":   javBusPoster(base, cover),
		"thumb_url":    absURL(detailURL, cover),
		"fanart":       fanart,
	}
	return fields, nil
}

func (s javBusScraper) search(ctx context.Context, number, base string, cookies, headers map[string]string, c *Client) (string, error) {
	for _, variant := range numberVariants(number) {
		direct := base + "/" + url.PathEscape(variant)
		text, err := c.GetText(ctx, direct, headers, cookies, true)
		if err == nil {
			if strings.Contains(text, "movie-box") {
				doc, parseErr := parseHTML(text)
				if parseErr == nil && xfirst(doc, "//h3/text()") != "" {
					return direct, nil
				}
			}
		} else if !isNotFound(err) {
			return "", err
		}

		searchURL := base + "/search/" + url.PathEscape(variant) + "&type=&parent=ce"
		text, err = c.GetText(ctx, searchURL, headers, cookies, true)
		if err != nil {
			if isNotFound(err) {
				continue
			}
			return "", err
		}
		doc, err := parseHTML(text)
		if err != nil {
			return "", err
		}
		links, err := htmlquery.QueryAll(doc, `//a[@class='movie-box']`)
		if err != nil {
			return "", err
		}
		candidates := make([]string, 0, len(links))
		found := make([]string, 0, len(links))
		for _, item := range links {
			href := xfirst(item, "./@href")
			label := xfirst(item, ".//div[@class='photo-info']//date[1]/text()")
			if href == "" || label == "" {
				continue
			}
			candidates = append(candidates, absURL(base, href))
			found = append(found, label)
		}
		if index := selectNumberIndex(found, number); index >= 0 {
			return candidates[index], nil
		}
	}
	return "", nil
}

// javBusPoster 由封面路径推导同根竖版海报；跨根推导会拿到另一部作品的图，认不出时留空。
func javBusPoster(base, cover string) string {
	m := javBusCoverRE.FindStringSubmatch(cover)
	if len(m) != 3 {
		return ""
	}
	root := map[string]string{"pics": "/pics/thumb/", "imgs": "/imgs/thumbs/"}[m[1]]
	if root == "" {
		return ""
	}
	return strings.TrimRight(base, "/") + root + m[2] + ".jpg"
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func isNotFound(err error) bool {
	var status *HTTPStatusError
	return errors.As(err, &status) && (status.Code == http.StatusNotFound || status.Code == http.StatusGone)
}
