package api

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"text/template"
	"time"

	"github.com/Felix2yu/fengyue/internal/scrape/builtin"
)

// networkCheckHTTPClient 复用连接池，网络自检不再每次请求新建 http.Client。
var networkCheckHTTPClient = &http.Client{Timeout: 8 * time.Second}

type networkCheck struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Target  string `json:"target"`
	OK      bool   `json:"ok"`
	Status  int    `json:"status,omitempty"`
	Latency int64  `json:"latency_ms,omitempty"`
	Error   string `json:"error,omitempty"`
}

func (s *Server) handleNetworkCheck(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.store.GetSettings(r.Context())
	if err != nil {
		s.internalError(w, "handleNetworkCheck", err)
		return
	}
	checks := []networkCheck{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	add := func(c networkCheck) {
		mu.Lock()
		checks = append(checks, c)
		mu.Unlock()
	}
	client := networkCheckHTTPClient
	sem := make(chan struct{}, 8)
	probe := func(name, typ, target string) {
		sem <- struct{}{}
		defer func() { <-sem }()
		start := time.Now()
		req, err := http.NewRequestWithContext(r.Context(), http.MethodHead, target, nil)
		if err != nil {
			add(networkCheck{Name: name, Type: typ, Target: target, Error: err.Error()})
			return
		}
		// 网络自检是用户主动触发的连通性探测，保留自我标识便于源站排障；
		// 它不参与刮削与资源下载，因此不套用伪装 UA。
		req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; FengyueNetworkCheck/1.0)")
		resp, err := client.Do(req)
		latency := time.Since(start).Milliseconds()
		if err != nil {
			// 部分站点拒绝 HEAD，退回 GET 再试一次，避免误报为不通。
			getReq, getErr := http.NewRequestWithContext(r.Context(), http.MethodGet, target, nil)
			if getErr == nil {
				getReq.Header.Set("User-Agent", req.Header.Get("User-Agent"))
				getResp, getErr := client.Do(getReq)
				if getErr == nil {
					if closeErr := getResp.Body.Close(); closeErr != nil {
						log.Printf("关闭探测响应失败: %v", closeErr)
					}
					add(networkCheck{Name: name, Type: typ, Target: target, OK: true,
						Status: getResp.StatusCode, Latency: time.Since(start).Milliseconds()})
					return
				}
				err = getErr
			}
			add(networkCheck{Name: name, Type: typ, Target: target, Error: err.Error(), Latency: latency})
			return
		}
		if closeErr := resp.Body.Close(); closeErr != nil {
			log.Printf("关闭探测响应失败: %v", closeErr)
		}
		add(networkCheck{Name: name, Type: typ, Target: target, OK: true,
			Status: resp.StatusCode, Latency: latency})
	}

	for _, src := range cfg.Sources {
		if !src.Enabled {
			continue
		}
		src := src
		switch src.Type {
		case "builtin", "":
			profile, ok := builtin.ProfileFor(src.ID)
			if !ok || profile.DefaultURL == "" {
				continue
			}
			target := firstNonEmpty(src.BaseURL, profile.DefaultURL)
			wg.Add(1)
			go func() { defer wg.Done(); probe(src.Name, "builtin", target) }()
		case "http":
			target, err := renderSourceHost(src.URLTemplate)
			if err != nil {
				add(networkCheck{Name: src.Name, Type: "http", Target: "", Error: err.Error()})
				continue
			}
			wg.Add(1)
			go func() { defer wg.Done(); probe(src.Name, "http", target) }()
		case "file":
			dir := src.Directory
			if dir == "" {
				dir = "sources"
			}
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(s.cfg.DataDir, dir)
			}
			stat, err := os.Stat(dir)
			ok := err == nil && stat.IsDir()
			check := networkCheck{Name: src.Name, Type: "file", Target: dir, OK: ok}
			if err != nil {
				check.Error = err.Error()
			}
			add(check)
		}
	}

	if s.cfg.CDPURL != "" {
		target := strings.TrimRight(s.cfg.CDPURL, "/") + "/json/version"
		wg.Add(1)
		go func() { defer wg.Done(); probe("外部浏览器渲染", "cdp", target) }()
	}
	wg.Wait()

	// 按名称排序，结果稳定便于对比。
	sortChecks(checks)
	writeJSON(w, http.StatusOK, map[string]any{"items": checks, "checked_at": time.Now().UTC().Format(time.RFC3339)})
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func renderSourceHost(raw string) (string, error) {
	tmpl, err := template.New("url").Option("missingkey=zero").Parse(raw)
	if err != nil {
		return "", err
	}
	var buf strings.Builder
	if err := tmpl.Execute(&buf, struct{ Number, Actor, ContentType string }{
		Number: "ABC-123", Actor: "TEST", ContentType: "censored",
	}); err != nil {
		return "", err
	}
	u, err := url.Parse(buf.String())
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("来源 URL 模板无法解析出主机: %s", raw)
	}
	return u.Scheme + "://" + u.Host, nil
}

func sortChecks(checks []networkCheck) {
	sort.Slice(checks, func(i, j int) bool { return checks[i].Name < checks[j].Name })
}
