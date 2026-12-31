package builtin

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"context"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"time"
)

type mgStageScraper struct{}

func init() { Register(mgStageScraper{}) }

var (
	mgLocRE    = mustRe(`(?s)<loc>\s*https?://[^<]*?/product/product_detail/([^/\s<]+)/\s*</loc>`)
	mgTailRE   = mustRe(`(\d+)\s*$`)
	mgDetailRE = mustRe(`/product/product_detail/([^/]+)/`)
)

var mgSitemaps = []string{
	"product_detail_sitemap1.xml.gz",
	"product_detail_sitemap2.xml.gz",
	"product_detail_sitemap3.xml.gz",
}

type mgCatalog struct {
	mu     sync.Mutex
	byBase map[string]*mgCatalogEntry
}

type mgCatalogEntry struct {
	mu        sync.Mutex
	byTail    map[string][]string
	fetchedAt time.Time
	retryAt   time.Time
}

func (mgStageScraper) Profile() Profile {
	return Profile{
		ID: "mgstage", Name: "MGStage", DefaultURL: "https://www.mgstage.com",
	}
}

func (s mgStageScraper) Fetch(ctx context.Context, q Query, c *Client) (map[string]any, error) {
	base := strings.TrimRight(firstNonEmpty(q.BaseURL, s.Profile().DefaultURL), "/")
	cookies := mergeCookies(map[string]string{"adc": "1"}, q.Cookies)

	detailURL, err := s.search(ctx, q.Number, base, cookies, c)
	if err != nil {
		return nil, err
	}
	if detailURL == "" {
		return nil, nil
	}
	text, err := c.GetText(ctx, detailURL, nil, cookies, false)
	if err != nil {
		return nil, err
	}
	doc, err := parseHTML(text)
	if err != nil {
		return nil, fmt.Errorf("MGStage 详情解析失败: %w", err)
	}
	title := xfirst(doc, `//*[@id="center_column"]/div[1]/h1/text()`)
	if title == "" {
		return nil, nil
	}
	m := mgDetailRE.FindStringSubmatch(detailURL)
	number := q.Number
	if len(m) == 2 {
		number = m[1]
	}

	tags := xall(doc, `//th[contains(text(),"ジャンル")]/following-sibling::td/a/text()`)
	actors := xall(doc, `//th[contains(text(),"出演")]/following-sibling::td/a/text()`)
	for _, tag := range tags {
		if strings.Contains(tag, "素人") {
			actors = nil // 素人条目的出演栏是站点代名，不是可对齐的演员身份。
			break
		}
	}
	cover := firstNonEmpty(
		xfirst(doc, `//a[@id="EnlargeImage"]/@href`),
		xfirst(doc, `//img[@class="enlarge_image"]/@src`),
	)
	plot := strings.Join(xall(doc, `//dl[@id="introduction"]/dd/p[not(contains(@class,"more"))]//text()`), "\n")
	fanart := make([]string, 0)
	for _, raw := range xall(doc, `//dl[@id="sample-photo"]//li/a/@href`) {
		if absolute := absURL(detailURL, raw); absolute != "" {
			fanart = append(fanart, absolute)
		}
	}

	return map[string]any{
		"title":        title,
		"number":       number,
		"release_date": xfirst(doc, `//th[contains(text(),"配信開始日")]/following-sibling::td/text()`),
		"studio":       xfirst(doc, `//th[contains(text(),"メーカー")]/following-sibling::td/a/text()`),
		"publisher":    xfirst(doc, `//th[contains(text(),"レーベル")]/following-sibling::td/a/text()`),
		"series":       xfirst(doc, `//th[contains(text(),"シリーズ")]/following-sibling::td/a/text()`),
		"actors":       actors,
		"tags":         tags,
		"plot":         plot,
		"poster_url":   mgPoster(absURL(detailURL, cover)),
		"thumb_url":    absURL(detailURL, cover),
		"fanart":       fanart,
	}, nil
}

func (s mgStageScraper) search(ctx context.Context, number, base string, cookies map[string]string, c *Client) (string, error) {
	if hit, ambiguous := s.fromIndex(ctx, number, base, cookies, c); hit != "" {
		return hit, nil
	} else if ambiguous {
		return "", nil
	}
	for _, variant := range numberVariants(number) {
		direct := base + "/product/product_detail/" + variant + "/"
		text, err := c.GetText(ctx, direct, nil, cookies, false)
		if err == nil {
			doc, parseErr := parseHTML(text)
			if parseErr == nil && xfirst(doc, `//*[@id="center_column"]/div[1]/h1/text()`) != "" {
				return direct, nil
			}
		} else if !isNotFound(err) {
			return "", err
		}
		if hit, err := s.keyword(ctx, variant, number, base, cookies, c); err != nil || hit != "" {
			return hit, err
		}
	}
	if m := mgTailRE.FindString(number); m != "" && m != number && len(m) < len(number)-2 {
		return s.keyword(ctx, m, number, base, cookies, c)
	}
	return "", nil
}

func (s mgStageScraper) keyword(ctx context.Context, term, number, base string, cookies map[string]string, c *Client) (string, error) {
	target := base + "/search/cSearch.php?search_word=" + term
	text, err := c.GetText(ctx, target, nil, cookies, false)
	if err != nil {
		if isNotFound(err) {
			return "", nil
		}
		return "", err
	}
	doc, err := parseHTML(text)
	if err != nil {
		return "", err
	}
	links := xall(doc, `//a[contains(@href,"/product/product_detail/")]/@href`)
	candidates := make([]string, 0, len(links))
	found := make([]string, 0, len(links))
	seen := map[string]bool{}
	for _, raw := range links {
		absolute := absURL(base, raw)
		m := mgDetailRE.FindStringSubmatch(absolute)
		if m == nil || seen[absolute] {
			continue
		}
		seen[absolute] = true
		candidates = append(candidates, absolute)
		found = append(found, m[1])
	}
	if index := selectNumberIndex(found, number); index >= 0 {
		return candidates[index], nil
	}
	return "", nil
}

var catalogs = mgCatalog{byBase: map[string]*mgCatalogEntry{}}

// 索引上限：正常索引远小于此；超限说明站点结构异常，宁可不缓存也别把内存吃满。
const (
	maxMGCatalogKeys      = 100_000
	maxMGCatalogBaseCount = 4
)

func (s mgStageScraper) fromIndex(ctx context.Context, number, base string, cookies map[string]string, c *Client) (string, bool) {
	catalogs.mu.Lock()
	entry := catalogs.byBase[base]
	if entry == nil {
		if len(catalogs.byBase) >= maxMGCatalogBaseCount {
			// base 通常来自配置且只有一个；超出则整体淘汰，避免多 base 累积常驻。
			catalogs.byBase = map[string]*mgCatalogEntry{}
		}
		entry = &mgCatalogEntry{byTail: map[string][]string{}}
		catalogs.byBase[base] = entry
	}
	catalogs.mu.Unlock()

	entry.mu.Lock()
	defer entry.mu.Unlock()
	if time.Since(entry.fetchedAt) >= 24*time.Hour && time.Now().After(entry.retryAt) {
		// 逐 shard 取回→解压→解析→释放：不再同时持有所有分片原文与解压副本。
		found, err := fetchMGCatalog(ctx, base, cookies, c)
		if err == nil {
			entry.byTail = found
			entry.fetchedAt = time.Now()
			entry.retryAt = time.Time{}
		} else {
			entry.retryAt = time.Now().Add(10 * time.Minute)
		}
	}
	found := entry.byTail[withoutLeadingDigits(number)]
	if len(found) == 0 {
		return "", false
	}
	index := selectNumberIndex(found, number)
	if index < 0 {
		return "", true // 同尾号多条且无法确认，猜一个会拿错影片。
	}
	return base + "/product/product_detail/" + found[index] + "/", false
}

// fetchMGCatalog 逐分片拉取并构建索引：一个分片解析完即可回收，
// 峰值只有单个分片的解压结果，而不是全部分片的副本。
func fetchMGCatalog(ctx context.Context, base string, cookies map[string]string, c *Client) (map[string][]string, error) {
	found := map[string][]string{}
	for _, shard := range mgSitemaps {
		payload, err := c.GetBytes(ctx, base+"/"+shard, nil, cookies)
		if err != nil {
			return nil, err
		}
		decoded, err := mgDecode(payload)
		if err != nil {
			return nil, err
		}
		if !bytes.Contains(decoded, []byte("<loc>")) {
			return nil, fmt.Errorf("MGCatalog 分片缺少 <loc>")
		}
		for _, m := range mgLocRE.FindAllSubmatch(decoded, -1) {
			number := string(m[1])
			key := withoutLeadingDigits(number)
			if len(found) >= maxMGCatalogKeys && found[key] == nil {
				return nil, fmt.Errorf("MGCatalog 条目超过上限 %d", maxMGCatalogKeys)
			}
			if !contains(found[key], number) {
				found[key] = append(found[key], number)
			}
		}
	}
	for key := range found {
		sort.Strings(found[key])
	}
	return found, nil
}

// parseMGCatalog 保留原签名供测试使用（同样走逐片解析）。
func parseMGCatalog(payloads [][]byte) (map[string][]string, error) {
	found := map[string][]string{}
	for _, payload := range payloads {
		decoded, err := mgDecode(payload)
		if err != nil {
			return nil, err
		}
		if !bytes.Contains(decoded, []byte("<loc>")) {
			return nil, fmt.Errorf("MGCatalog 分片缺少 <loc>")
		}
		for _, m := range mgLocRE.FindAllSubmatch(decoded, -1) {
			number := string(m[1])
			key := withoutLeadingDigits(number)
			if len(found) >= maxMGCatalogKeys && found[key] == nil {
				return nil, fmt.Errorf("MGCatalog 条目超过上限 %d", maxMGCatalogKeys)
			}
			if !contains(found[key], number) {
				found[key] = append(found[key], number)
			}
		}
	}
	for key := range found {
		sort.Strings(found[key])
	}
	return found, nil
}

func mgDecode(payload []byte) ([]byte, error) {
	if len(payload) >= 2 && payload[0] == 0x1f && payload[1] == 0x8b {
		r, err := gzip.NewReader(bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		defer r.Close()
		return io.ReadAll(io.LimitReader(r, 32<<20))
	}
	if len(payload) > 0 && payload[0] == 0x78 {
		r, err := zlib.NewReader(bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		defer r.Close()
		return io.ReadAll(io.LimitReader(r, 32<<20))
	}
	return payload, nil
}

// mgPoster 由横版封面地址推导同目录竖版海报。
func mgPoster(cover string) string {
	index := strings.LastIndex(cover, "/")
	if index < 0 || !strings.HasPrefix(cover[index+1:], "pb_e_") {
		return ""
	}
	return cover[:index+1] + "pf_e_" + strings.TrimPrefix(cover[index+1:], "pb_e_")
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}
