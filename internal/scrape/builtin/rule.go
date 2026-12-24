package builtin

import (
	"context"
	"net/url"

	"github.com/antchfx/htmlquery"
	"golang.org/x/net/html"
)

// ruleScraper 承载「搜索页 → 候选详情 → XPath 取字段」这一共性流程。
// 站点差异全部收敛在 search / parse 两个闭包里，调度与失败口径由本结构统一。
type ruleScraper struct {
	p       Profile
	search  func(context.Context, Query, *Client) (string, error)
	results string
	href    string
	title   string
	accept  func(title string, q Query) bool
	headers map[string]string
	cookies map[string]string
	limit   int
	parse   func(context.Context, *html.Node, string, string, Query, *Client) (map[string]any, error)
}

func (s *ruleScraper) Profile() Profile { return s.p }

// funcScraper 承载不走「HTML 详情 + XPath」流程的站点：JSON API、Next.js 数据块与离线路由。
type funcScraper struct {
	p     Profile
	fetch func(context.Context, Query, *Client) (map[string]any, error)
}

func (s *funcScraper) Profile() Profile { return s.p }

func (s *funcScraper) Fetch(ctx context.Context, q Query, c *Client) (map[string]any, error) {
	return s.fetch(ctx, q, c)
}

func (s *ruleScraper) Fetch(ctx context.Context, q Query, c *Client) (map[string]any, error) {
	q.Cookies = mergeCookies(s.cookies, q.Cookies)
	start, err := s.search(ctx, q, c)
	if err != nil || start == "" {
		return nil, err
	}
	if s.results == "" {
		return s.load(ctx, start, q.Number, q, c)
	}
	body, err := c.GetText(ctx, start, ruleHeaders(s.headers, q.Headers), q.Cookies, s.p.NeedsBrowser)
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
	items, err := htmlquery.QueryAll(doc, s.results)
	if err != nil {
		return nil, err
	}
	limit := s.limit
	if limit <= 0 {
		limit = len(items)
	}
	for i, item := range items {
		if i >= limit {
			break
		}
		href := xfirst(item, s.href)
		if href == "" {
			continue
		}
		if s.accept != nil && !s.accept(xfirst(item, s.title), q) {
			continue
		}
		candidate := absURL(start, href)
		fields, err := s.load(ctx, candidate, q.Number, q, c)
		if err != nil {
			return nil, err
		}
		if fields != nil {
			return fields, nil
		}
	}
	return nil, nil
}

func (s *ruleScraper) load(ctx context.Context, detailURL, number string, q Query, c *Client) (map[string]any, error) {
	body, err := c.GetText(ctx, detailURL, ruleHeaders(s.headers, q.Headers), q.Cookies, s.p.NeedsBrowser)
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
	return s.parse(ctx, doc, detailURL, number, q, c)
}

func ruleHeaders(site, q map[string]string) map[string]string {
	out := make(map[string]string, len(site)+len(q))
	for k, v := range site {
		out[k] = v
	}
	for k, v := range q {
		out[k] = v
	}
	return out
}

// xfirstAll 依次尝试多个 XPath，返回首个非空值。
func xfirstAll(node *html.Node, expressions ...string) string {
	return xfirst(node, expressions...)
}

// detailBase 从地址取 origin，供站点内部相对地址拼接。
func detailBase(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return u.Scheme + "://" + u.Host
}

// ruleFields 把 XPath 表达式表转换成字段集合。
func ruleFields(doc *html.Node, single map[string][]string, many map[string][]string) map[string]any {
	fields := make(map[string]any, len(single)+len(many))
	for field, expressions := range single {
		if value := xfirstAll(doc, expressions...); value != "" {
			fields[field] = value
		}
	}
	for field, expressions := range many {
		for _, expression := range expressions {
			if values := xall(doc, expression); len(values) > 0 {
				fields[field] = values
				break
			}
		}
	}
	return fields
}

// numberMatches 判定候选页面的番号是否与目标一致；空番号视为未确认。
func numberMatches(found, want string) bool {
	return found != "" && numberMatch(found, want) == 2
}
