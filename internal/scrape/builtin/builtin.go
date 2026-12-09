// Package builtin 提供内置站点爬虫的注册表与统一抓取入口。
// 站点适配器只负责请求与解析，调度、并发、字段择优与持久化仍由上层 scrape.Service 负责。
package builtin

import (
	"context"
	"fmt"
	"sort"
	"sync"
)

// Query 是单站单次抓取请求。番号与内容类型由上层任务给出，凭据由热配置注入。
// 欧美片没有番号：Region 与 Site/ReleaseDate/Name 一起构成解析锚点。
type Query struct {
	Number      string
	Region      string
	Site        string
	ReleaseDate string
	Name        string
	Title       string
	ContentType string
	Cookies     map[string]string
	Headers     map[string]string
	APIToken    string
	BaseURL     string
}

// Profile 是站点声明。NeedsBrowser 表示命中拦截页时允许升级到外部 CDP 渲染。
// Regions 声明站点覆盖的产地，留空表示只服务日本区。
type Profile struct {
	ID           string
	Name         string
	DefaultURL   string
	NeedsBrowser bool
	Regions      []string
}

// SupportsRegion 判断站点是否覆盖给定产地；空产地图按日本处理。
func (p Profile) SupportsRegion(region string) bool {
	if region == "" {
		region = "jp"
	}
	if len(p.Regions) == 0 {
		return region == "jp"
	}
	for _, r := range p.Regions {
		if r == region {
			return true
		}
	}
	return false
}

// Scraper 是站点适配器统一接口。返回的字段使用 model.EditableFields 中的名字。
type Scraper interface {
	Profile() Profile
	Fetch(ctx context.Context, q Query, c *Client) (map[string]any, error)
}

// Registry 保存内置爬虫，注册与读取均可并发。
type Registry struct {
	mu    sync.RWMutex
	items map[string]Scraper
}

// NewRegistry 创建一个空注册表。
func NewRegistry() *Registry {
	return &Registry{items: make(map[string]Scraper)}
}

// Register 按站点 ID 注册适配器。
func (r *Registry) Register(s Scraper) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.items[s.Profile().ID] = s
}

// Get 返回指定站点的适配器。
func (r *Registry) Get(id string) (Scraper, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.items[id]
	return s, ok
}

// ProfileFor 返回站点声明，供网络检测等场景读取默认地址。
func ProfileFor(id string) (Profile, bool) {
	s, ok := Get(id)
	if !ok {
		return Profile{}, false
	}
	return s.Profile(), true
}

// IDs 返回全部站点 ID，字典序。
func (r *Registry) IDs() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	ids := make([]string, 0, len(r.items))
	for id := range r.items {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// All 返回全部适配器，顺序与 ID 一致。
func (r *Registry) All() []Scraper {
	r.mu.RLock()
	defer r.mu.RUnlock()
	ids := make([]string, 0, len(r.items))
	for id := range r.items {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]Scraper, 0, len(ids))
	for _, id := range ids {
		out = append(out, r.items[id])
	}
	return out
}

// DefaultRegistry 是进程级默认注册表，各适配器在 init 中登记。
var DefaultRegistry = NewRegistry()

// Register 向默认注册表登记适配器。
func Register(s Scraper) { DefaultRegistry.Register(s) }

// Get 从默认注册表取适配器。
func Get(id string) (Scraper, bool) { return DefaultRegistry.Get(id) }

// IDs 返回默认注册表的站点清单。
func IDs() []string { return DefaultRegistry.IDs() }

// All 返回默认注册表的全部适配器。
func All() []Scraper { return DefaultRegistry.All() }

// Fetcher 是内置来源的门面：查注册表、调用适配器、归一字段。
type Fetcher struct {
	client *Client
}

// NewFetcher 创建内置来源门面。
func NewFetcher(c *Client) *Fetcher {
	return &Fetcher{client: c}
}

// SetUserAgent 把热配置里的 UA 透传给底层客户端；空串回落默认值。
func (f *Fetcher) SetUserAgent(ua string) {
	f.client.SetUserAgent(ua)
}

// Fetch 抓取单站字段；站点不存在时返回明确错误，未命中时返回 nil 字段与 nil 错误。
func (f *Fetcher) Fetch(ctx context.Context, id string, q Query) (map[string]any, error) {
	s, ok := Get(id)
	if !ok {
		return nil, fmt.Errorf("未知内置来源 %s", id)
	}
	fields, err := s.Fetch(ctx, q, f.client)
	if err != nil || fields == nil {
		return fields, err
	}
	return Normalize(fields), nil
}
