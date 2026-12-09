// Package scrape 实现多来源字段择优。站点特定爬虫被 Docker 场景可配置的
// JSON 来源适配器替代，raw 快照、字段优先级/排除、锁定与缓存行为保持一致。
package scrape

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"text/template"
	"time"

	"github.com/Felix2yu/fengyue/internal/config"
	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/scrape/builtin"
	"github.com/Felix2yu/fengyue/internal/store"
)

// Result 是单个来源的抓取结果。
type Result struct {
	SiteID string
	Fields map[string]any
	Err    error
	Used   bool
}

// Service 负责按当前热配置抓取来源并聚合。
type Service struct {
	store   *store.Store
	dataDir string
	client  *http.Client
	builtin *builtin.Fetcher
	cdp     *builtin.CDPRenderer
}

func New(st *store.Store, dataDir string) *Service {
	s := &Service{
		store:   st,
		dataDir: dataDir,
		client:  &http.Client{Timeout: 20 * time.Second},
	}
	s.rebuildBuiltin()
	return s
}

func (s *Service) rebuildBuiltin() {
	var renderer builtin.Renderer
	if s.cdp != nil {
		renderer = s.cdp
	}
	s.builtin = builtin.NewFetcher(builtin.NewClient(s.client, renderer, s.client.Timeout))
}

// ConfigureCDP 设置外部浏览器渲染端点；空地址表示只用直连。
func (s *Service) ConfigureCDP(raw string) error {
	renderer, err := builtin.NewCDPRenderer(raw)
	if err != nil {
		return err
	}
	s.cdp = renderer
	s.rebuildBuiltin()
	return nil
}

type templateData struct {
	Number      string
	Actor       string
	ContentType string
	TimeoutSec  int
}

// FetchAll 并发请求所有命中来源，按配置顺序返回结果。
func (s *Service) FetchAll(ctx context.Context, number, contentType string, useCache bool, cached model.RawMap) []Result {
	cfg, err := s.store.GetSettings(ctx)
	if err != nil {
		return []Result{{Err: err}}
	}
	data := templateData{Number: number, ContentType: contentType, TimeoutSec: cfg.Scraping.TimeoutSec}
	type job struct {
		idx int
		src config.Source
	}
	results := make([]Result, 0, len(cfg.Sources))
	jobs := make([]job, 0, len(cfg.Sources))
	for _, src := range cfg.Sources {
		if !src.Enabled || !matchesType(src, contentType) || (useCache && hasCached(cached, src.ID)) {
			continue
		}
		results = append(results, Result{SiteID: src.ID, Used: true})
		jobs = append(jobs, job{idx: len(results) - 1, src: src})
	}
	// results 在起 goroutine 前建完：worker 只写各自下标，不再与 append 交错，
	// 消除对切片头的未同步读写（go test -race 的窗口问题）。
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, cfg.Scraping.Concurrency)
	for _, j := range jobs {
		wg.Add(1)
		go func(j job) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			fields, err := s.fetchOne(ctx, j.src, data)
			mu.Lock()
			results[j.idx].Fields, results[j.idx].Err = fields, err
			mu.Unlock()
		}(j)
	}
	wg.Wait()
	return results
}

// FetchActor 从配置了 actor 内容类型的 file / http 来源抓取演员资料。
// 内置影片站点没有演员详情路由，这里跳过；字段优先级沿用配置的 field_priority。
func (s *Service) FetchActor(ctx context.Context, name string) []Result {
	cfg, err := s.store.GetSettings(ctx)
	if err != nil {
		return []Result{{Err: err}}
	}
	data := templateData{Actor: name, ContentType: "actor", TimeoutSec: cfg.Scraping.TimeoutSec}
	results := []Result{}
	for _, src := range cfg.Sources {
		if !src.Enabled || (src.Type != "file" && src.Type != "http") {
			continue
		}
		if len(src.ContentTypes) > 0 {
			matched := false
			for _, t := range src.ContentTypes {
				if t == "actor" || t == "*" {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		fields, err := s.fetchActorOne(ctx, src, data)
		results = append(results, Result{SiteID: src.ID, Fields: fields, Err: err, Used: err == nil})
	}
	return results
}

func (s *Service) fetchActorOne(ctx context.Context, src config.Source, data templateData) (map[string]any, error) {
	if src.Type == "file" {
		dir := src.Directory
		if dir == "" {
			dir = "sources"
		}
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(s.dataDir, dir)
		}
		for _, name := range []string{
			"actor-" + data.Actor + ".json",
			strings.ToLower("actor-"+data.Actor) + ".json",
		} {
			candidate, err := joinSourceFile(dir, name)
			if err != nil {
				return nil, fmt.Errorf("来源 %s: %w", src.ID, err)
			}
			if body, err := os.ReadFile(candidate); err == nil {
				return mapFields(src.Fields, body)
			}
		}
		return nil, fmt.Errorf("来源 %s 未找到 actor-%s.json", src.ID, data.Actor)
	}
	if src.URLTemplate == "" {
		return nil, fmt.Errorf("来源 %s 缺少 url_template", src.ID)
	}
	tmpl, err := template.New("url").Option("missingkey=zero").Parse(src.URLTemplate)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, buf.String(), nil)
	if err != nil {
		return nil, err
	}
	for k, v := range src.Headers {
		req.Header.Set(k, v)
	}
	client := *s.client
	client.Timeout = timeDuration(data.TimeoutSec)
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("来源 %s 请求失败: %w", src.ID, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("来源 %s 返回 %s", src.ID, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	return mapFields(src.Fields, body)
}

func mapFields(fields map[string]string, body []byte) (map[string]any, error) {
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("JSON 解析失败: %w", err)
	}
	out := make(map[string]any)
	for field, path := range fields {
		if path == "" {
			continue
		}
		out[field] = lookup(doc, path)
	}
	return out, nil
}

func hasCached(raw model.RawMap, site string) bool {
	_, ok := raw[site]
	return ok
}

func matchesType(src config.Source, contentType string) bool {
	if len(src.ContentTypes) == 0 {
		return true
	}
	for _, t := range src.ContentTypes {
		if t == contentType || t == "*" {
			return true
		}
	}
	return false
}

// joinSourceFile 把来源文件名限定在来源目录内：名字不允许带路径分隔符，
// 拼接清理后再验证父目录，防止番号/演员名（都可能来自外部输入）拼出
// ../ 型路径，读到 sources 目录之外的任意文件。
func joinSourceFile(dir, name string) (string, error) {
	if name == "" || strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("非法的来源文件名: %q", name)
	}
	p := filepath.Join(dir, name)
	if filepath.Dir(p) != filepath.Clean(dir) {
		return "", fmt.Errorf("来源文件名越界: %q", name)
	}
	return p, nil
}

func (s *Service) fetchOne(ctx context.Context, src config.Source, data templateData) (map[string]any, error) {
	var body []byte
	switch src.Type {
	case "file", "":
		dir := src.Directory
		if dir == "" {
			dir = "sources"
		}
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(s.dataDir, dir)
		}
		candidates := make([]string, 0, 2)
		for _, name := range []string{data.Number + ".json", strings.ToLower(data.Number) + ".json"} {
			p, err := joinSourceFile(dir, name)
			if err != nil {
				return nil, fmt.Errorf("来源 %s: %w", src.ID, err)
			}
			candidates = append(candidates, p)
		}
		var err error
		for _, p := range candidates {
			body, err = os.ReadFile(p)
			if err == nil {
				break
			}
		}
		if body == nil {
			return nil, fmt.Errorf("来源 %s 未找到 %s.json", src.ID, data.Number)
		}
	case "builtin":
		requestCtx, cancel := context.WithTimeout(ctx, timeDuration(data.TimeoutSec))
		defer cancel()
		fields, err := s.builtin.Fetch(requestCtx, src.ID, builtin.Query{
			Number:      data.Number,
			ContentType: data.ContentType,
			Cookies:     src.Cookies,
			Headers:     src.Headers,
			APIToken:    src.APIToken,
			BaseURL:     src.BaseURL,
		})
		if err != nil {
			return nil, fmt.Errorf("内置来源 %s: %w", src.ID, err)
		}
		if fields == nil {
			return nil, nil // 站点确无该番号，不算来源失败。
		}
		return fields, nil
	case "http":
		if src.URLTemplate == "" {
			return nil, fmt.Errorf("来源 %s 缺少 url_template", src.ID)
		}
		tmpl, err := template.New("url").Option("missingkey=zero").Parse(src.URLTemplate)
		if err != nil {
			return nil, fmt.Errorf("来源 %s URL 模板错误: %w", src.ID, err)
		}
		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, data); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, buf.String(), nil)
		if err != nil {
			return nil, err
		}
		for k, v := range src.Headers {
			req.Header.Set(k, v)
		}
		client := *s.client
		client.Timeout = timeDuration(data.TimeoutSec)
		if src.TimeoutSec > 0 {
			client.Timeout = timeDuration(src.TimeoutSec)
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("来源 %s 请求失败: %w", src.ID, err)
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("来源 %s 返回 %s", src.ID, resp.Status)
		}
		body, err = io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		if err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("未知来源类型 %s", src.Type)
	}
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("来源 %s JSON 解析失败: %w", src.ID, err)
	}
	out := make(map[string]any)
	for field, path := range src.Fields {
		if path == "" {
			continue
		}
		out[field] = lookup(doc, path)
	}
	return out, nil
}

// lookup 支持点分路径与数组下标，如 actress.0.name。
func lookup(doc any, path string) any {
	cur := doc
	for _, part := range strings.Split(path, ".") {
		switch x := cur.(type) {
		case map[string]any:
			cur = x[part]
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(x) {
				return nil
			}
			cur = x[i]
		default:
			return nil
		}
	}
	return cur
}

// Aggregate 按内容类型路由与字段优先级择优，返回字段、来源映射与原始快照。
func Aggregate(results []Result, cfg config.Settings, contentType string) (map[string]any, model.StringMap, model.RawMap, model.JSONMap) {
	fields := map[string]any{}
	sources := model.StringMap{}
	raw := model.RawMap{}
	scores := model.JSONMap{}
	ordered := make([]string, 0, len(results))
	for _, r := range results {
		ordered = append(ordered, r.SiteID)
		if r.Fields != nil && r.Err == nil {
			raw[r.SiteID] = r.Fields
		}
	}
	base := cfg.ContentRoutes[contentType]
	if len(base) == 0 {
		base = ordered
	}
	bySite := map[string]Result{}
	for _, r := range results {
		bySite[r.SiteID] = r
	}
	for _, field := range model.EditableFields {
		order := fieldOrder(field, base, cfg)
		if field == "score" {
			for _, site := range order {
				r, ok := bySite[site]
				if !ok || r.Err != nil {
					continue
				}
				if v := r.Fields[field]; !model.Empty(v) {
					scores[site] = v
				}
			}
			if len(scores) > 0 {
				first := firstKey(scores, order)
				fields[field] = scores[first]
				sources[field] = first
			}
			continue
		}
		if field == "fanart" {
			merged := model.StringList{}
			firstSite := ""
			for _, site := range order {
				r, ok := bySite[site]
				if !ok || r.Err != nil {
					continue
				}
				list := model.List(r.Fields[field])
				if len(list) == 0 {
					continue
				}
				if firstSite == "" {
					firstSite = site
				}
				for _, item := range list {
					if !containsString(merged, item) {
						merged = append(merged, item)
					}
				}
			}
			if len(merged) > 0 {
				fields[field] = merged
				sources[field] = firstSite
			}
			continue
		}
		for _, site := range order {
			r, ok := bySite[site]
			if !ok || r.Err != nil {
				continue
			}
			v := r.Fields[field]
			if model.Empty(v) {
				continue
			}
			fields[field] = v
			sources[field] = site
			break
		}
	}
	return fields, sources, raw, scores
}

func fieldOrder(field string, base []string, cfg config.Settings) []string {
	priority := cfg.FieldPriority[field]
	blacklist := cfg.FieldBlacklist[field]
	out := make([]string, 0, len(base))
	seen := map[string]bool{}
	appendSite := func(site string) {
		if seen[site] || containsString(blacklist, site) {
			return
		}
		for _, b := range base {
			if b == site {
				seen[site] = true
				out = append(out, site)
				return
			}
		}
	}
	for _, site := range priority {
		appendSite(site)
	}
	for _, site := range base {
		appendSite(site)
	}
	return out
}

func firstKey(m model.JSONMap, order []string) string {
	for _, k := range order {
		if _, ok := m[k]; ok {
			return k
		}
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) > 0 {
		return keys[0]
	}
	return ""
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func timeDuration(seconds int) time.Duration {
	return time.Duration(seconds) * time.Second
}
