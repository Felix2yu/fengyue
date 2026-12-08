package builtin

import (
	"net/url"
	"strings"

	"github.com/antchfx/htmlquery"
	"golang.org/x/net/html"
)

func parseHTML(text string) (*html.Node, error) {
	return htmlquery.Parse(strings.NewReader(text))
}

// xfirst 按 XPath 顺序取首个非空文本；属性表达式返回属性值，文本节点返回其文本。
func xfirst(node *html.Node, expressions ...string) string {
	for _, expr := range expressions {
		found, err := htmlquery.Query(node, expr)
		if err != nil || found == nil {
			continue
		}
		if text := strings.TrimSpace(htmlquery.InnerText(found)); text != "" {
			return text
		}
	}
	return ""
}

// xall 取 XPath 命中的全部非空文本。
func xall(node *html.Node, expression string) []string {
	nodes, err := htmlquery.QueryAll(node, expression)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if text := strings.TrimSpace(htmlquery.InnerText(n)); text != "" {
			out = append(out, text)
		}
	}
	return out
}

// absURL 把相对地址按页面地址补成绝对地址。
func absURL(base, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	refURL, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	if refURL.IsAbs() {
		return refURL.String()
	}
	baseURL, err := url.Parse(base)
	if err != nil {
		return ref
	}
	return baseURL.ResolveReference(refURL).String()
}

func mergeCookies(defaults, overrides map[string]string) map[string]string {
	out := make(map[string]string, len(defaults)+len(overrides))
	for k, v := range defaults {
		out[k] = v
	}
	for k, v := range overrides {
		out[k] = v
	}
	return out
}
