package builtin

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/antchfx/htmlquery"
	"golang.org/x/net/html"
)

type javDBScraper struct{}

func init() { Register(javDBScraper{}) }

var javDBScoreRE = regexp.MustCompile(`(\d+(?:\.\d+)?)`)
var javDBRuntimeRE = regexp.MustCompile(`(\d+)`)

func (javDBScraper) Profile() Profile {
	return Profile{
		ID: "javdb", Name: "JavDB", DefaultURL: "https://javdb.com", NeedsBrowser: true,
	}
}

func (s javDBScraper) Fetch(ctx context.Context, q Query, c *Client) (map[string]any, error) {
	base := strings.TrimRight(firstNonEmpty(q.BaseURL, s.Profile().DefaultURL), "/")
	headers := mergeCookies(map[string]string{"Accept-Language": "zh-CN,zh;q=0.9"}, q.Headers)

	detailURL, err := s.search(ctx, q.Number, base, q.Cookies, headers, c)
	if err != nil {
		return nil, err
	}
	if detailURL == "" {
		return nil, nil
	}
	text, err := c.GetText(ctx, detailURL, headers, q.Cookies, true)
	if err != nil {
		return nil, err
	}
	doc, err := parseHTML(text)
	if err != nil {
		return nil, fmt.Errorf("JavDB 详情解析失败: %w", err)
	}
	if requireLogin(doc) {
		return nil, fmt.Errorf("JavDB 要求登录，请配置站点 Cookie")
	}
	number := xfirst(doc, `//a[@class="button is-white copy-to-clipboard"]/@data-clipboard-text`)
	if number == "" {
		return nil, nil
	}

	fields := map[string]any{
		"title":        xfirst(doc, `//h2[@class="title is-4"]/strong[@class="current-title"]/text()`),
		"number":       number,
		"release_date": valueOf(doc, "日期:"),
		"studio":       linkOf(doc, "片商:"),
		"publisher":    linkOf(doc, "發行:"),
		"series":       linkOf(doc, "系列:"),
		"director":     linksOf(doc, "導演:"),
		"tags":         linksOf(doc, "類別:"),
		"actors":       javDBActors(doc),
		"thumb_url":    absURL(detailURL, xfirst(doc, `//img[@class='video-cover']/@src`)),
		"score":        javDBScore(xfirst(doc, `//span[@class='score-stars']/following-sibling::text()[1]`)),
		"score_max":    5.0,
		"fanart":       xall(doc, `//div[@class='tile-images preview-images']/a[@class='tile-item']/@href`),
	}
	if runtime := firstMatch(javDBRuntimeRE, valueOf(doc, "時長")); runtime != "" {
		if n, err := strconv.Atoi(runtime); err == nil && n > 0 {
			fields["runtime"] = n
		}
	}
	return fields, nil
}

func (s javDBScraper) search(ctx context.Context, number, base string, cookies, headers map[string]string, c *Client) (string, error) {
	for _, term := range numberVariants(number) {
		searchURL := base + "/search?q=" + url.QueryEscape(term) + "&locale=zh"
		text, err := c.GetText(ctx, searchURL, headers, cookies, true)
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
		if requireLogin(doc) {
			return "", fmt.Errorf("JavDB 要求登录，请配置站点 Cookie")
		}
		links, err := htmlquery.QueryAll(doc, `//a[@class='box']`)
		if err != nil {
			return "", err
		}
		candidates := make([]string, 0, len(links))
		found := make([]string, 0, len(links))
		for _, item := range links {
			href := xfirst(item, "./@href")
			label := xfirst(item, "./div[@class='video-title']/strong/text()")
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

func requireLogin(doc *html.Node) bool {
	node, err := htmlquery.Query(doc,
		`//form[contains(@class,"auth-view")][.//input[@type="password"]][not(ancestor::div[contains(@class,"modal")])]`)
	return err == nil && node != nil
}

func valueOf(doc *html.Node, label string) string {
	quoted := regexp.QuoteMeta(label)
	return xfirst(doc,
		fmt.Sprintf(`//strong[contains(text(),"%s")]/following-sibling::span/text()`, quoted),
		fmt.Sprintf(`//strong[contains(text(),"%s")]/../span/text()`, quoted),
	)
}

func linkOf(doc *html.Node, label string) string {
	quoted := regexp.QuoteMeta(label)
	return xfirst(doc,
		fmt.Sprintf(`//strong[contains(text(),"%s")]/following-sibling::span/a/text()`, quoted),
		fmt.Sprintf(`//strong[contains(text(),"%s")]/../span/a/text()`, quoted),
	)
}

func linksOf(doc *html.Node, label string) []string {
	quoted := regexp.QuoteMeta(label)
	out := xall(doc, fmt.Sprintf(`//strong[contains(text(),"%s")]/following-sibling::span/a/text()`, quoted))
	if len(out) == 0 {
		out = xall(doc, fmt.Sprintf(`//strong[contains(text(),"%s")]/../span/a/text()`, quoted))
	}
	return out
}

func javDBActors(doc *html.Node) []string {
	container, err := htmlquery.Query(doc, `//strong[contains(text(),"演員")]/following-sibling::span[contains(@class,"value")][1]`)
	if err != nil || container == nil {
		return nil
	}
	return xall(container, "./a/text()")
}

func javDBScore(text string) float64 {
	if m := javDBScoreRE.FindString(text); m != "" {
		if score, err := strconv.ParseFloat(m, 64); err == nil {
			return score
		}
	}
	return 0
}

func firstMatch(re *regexp.Regexp, text string) string {
	if m := re.FindString(text); m != "" {
		return m
	}
	return ""
}
