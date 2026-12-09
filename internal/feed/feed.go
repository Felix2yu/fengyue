// Package feed 发现 RSS/Atom 中的番号并按源配置入队刮削。
package feed

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Felix2yu/fengyue/internal/config"
	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/parsing"
	"github.com/Felix2yu/fengyue/internal/store"
)

type Service struct {
	store  *store.Store
	client *http.Client
}

func New(st *store.Store) *Service {
	return &Service{store: st, client: &http.Client{Timeout: 30 * time.Second}}
}

// userAgent 让订阅拉取复用全局 UA 配置；读取失败时回落默认值，
// 不因为一个展示性参数把整个拉取判失败。
func (s *Service) userAgent(ctx context.Context) string {
	if settings, err := s.store.GetSettings(ctx); err == nil {
		return settings.Scraping.ResolveUserAgent()
	}
	return config.DefaultUserAgent
}

type rssDoc struct {
	Channel struct {
		Items []rssItem `xml:"item"`
	} `xml:"channel"`
}

type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	GUID        string `xml:"guid"`
	PubDate     string `xml:"pubDate"`
	Description string `xml:"description"`
}

type atomDoc struct {
	Entries []atomEntry `xml:"entry"`
}

type atomEntry struct {
	Title   string `xml:"title"`
	ID      string `xml:"id"`
	Updated string `xml:"updated"`
	Link    struct {
		Href string `xml:"href,attr"`
	} `xml:"link"`
	Summary string `xml:"summary"`
}

type discovered struct {
	Key   string
	Title string
	URL   string
	Date  string
	Body  string
}

// Fetch 拉取一个订阅源，返回发现统计。入队由回调提供，避免本包依赖任务引擎。
func (s *Service) Fetch(ctx context.Context, feedID int64, enqueue func(number, contentType string) error, log func(string)) (model.JSONMap, error) {
	result := model.JSONMap{"new": 0, "duplicate": 0, "queued": 0, "skipped": 0}
	f, err := s.store.GetFeed(ctx, feedID)
	if err != nil || f == nil {
		return result, fmt.Errorf("订阅源不存在: %d", feedID)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.URL, nil)
	if err != nil {
		return result, err
	}
	req.Header.Set("User-Agent", s.userAgent(ctx))
	resp, err := s.client.Do(req)
	if err != nil {
		return result, fmt.Errorf("拉取订阅失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return result, fmt.Errorf("订阅源返回 %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return result, err
	}
	items, err := parseFeed(body)
	if err != nil {
		return result, err
	}
	for _, item := range items {
		number := parsing.ParseNumber(item.Title + " " + item.Body + " " + item.URL)
		if number == "" {
			result["skipped"] = result["skipped"].(int) + 1
			continue
		}
		record := &model.FeedItem{
			FeedID: feedID, ItemKey: item.Key, Number: number,
			Title: item.Title, URL: item.URL, Published: item.Date,
		}
		isNew, err := s.store.InsertFeedItem(ctx, record)
		if err != nil {
			return result, err
		}
		if !isNew {
			result["duplicate"] = result["duplicate"].(int) + 1
			continue
		}
		result["new"] = result["new"].(int) + 1
		if f.AutoScrape {
			contentType := f.ContentType
			if contentType == "" || contentType == "unknown" {
				contentType = parsing.DetectContentType(number, item.Title)
			}
			if err := enqueue(number, contentType); err != nil {
				log(fmt.Sprintf("入队失败 %s: %v", number, err))
				continue
			}
			result["queued"] = result["queued"].(int) + 1
			// 只有真正入队成功才置 scraped，界面上的「已入队」才可信。
			if record.ID > 0 {
				if err := s.store.MarkFeedItemScraped(ctx, record.ID); err != nil {
					log(fmt.Sprintf("标记已入队失败 %s: %v", number, err))
				}
			}
		}
	}
	if err := s.store.TouchFeed(ctx, feedID); err != nil {
		return result, err
	}
	return result, nil
}

func parseFeed(body []byte) ([]discovered, error) {
	trimmed := strings.TrimSpace(string(body))
	if strings.HasPrefix(trimmed, "<rss") || strings.HasPrefix(trimmed, "<?xml") && strings.Contains(trimmed, "<rss") {
		var doc rssDoc
		if err := xml.Unmarshal(body, &doc); err != nil {
			return nil, fmt.Errorf("解析 RSS 失败: %w", err)
		}
		out := make([]discovered, 0, len(doc.Channel.Items))
		for _, it := range doc.Channel.Items {
			key := firstNonEmpty(it.GUID, it.Link, it.Title)
			if key == "" {
				continue
			}
			out = append(out, discovered{Key: key, Title: it.Title, URL: it.Link, Date: it.PubDate, Body: it.Description})
		}
		return out, nil
	}
	var doc atomDoc
	if err := xml.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("解析 Atom 失败: %w", err)
	}
	out := make([]discovered, 0, len(doc.Entries))
	for _, it := range doc.Entries {
		key := firstNonEmpty(it.ID, it.Link.Href, it.Title)
		if key == "" {
			continue
		}
		out = append(out, discovered{Key: key, Title: it.Title, URL: it.Link.Href, Date: it.Updated, Body: it.Summary})
	}
	return out, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
