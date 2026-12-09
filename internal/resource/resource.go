// Package resource 把 URL 落成本地文件（一等存储，按引用回收）。
package resource

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Felix2yu/fengyue/internal/config"
	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/store"
)

// UserAgentFunc 按热配置返回当前出站 UA；返回空串时回落默认值。
// 用函数而不是字符串，是为了让设置页改完 UA 后不用重启服务。
type UserAgentFunc func(ctx context.Context) string

type Store struct {
	store  *store.Store
	dir    string
	client *http.Client
	ua     UserAgentFunc
}

func New(st *store.Store, dataDir string, ua UserAgentFunc) *Store {
	dir := filepath.Join(dataDir, "resources")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("创建资源目录失败: %v", err)
	}
	return &Store{store: st, dir: dir, client: &http.Client{Timeout: 30 * time.Second}, ua: ua}
}

func (s *Store) userAgent(ctx context.Context) string {
	if s.ua != nil {
		if ua := strings.TrimSpace(s.ua(ctx)); ua != "" {
			return ua
		}
	}
	return config.DefaultUserAgent
}

// Acquire 下载并登记资源；同一 URL 只落一份字节。
func (s *Store) Acquire(ctx context.Context, rawURL string) (*model.Resource, error) {
	return s.acquire(ctx, rawURL, false)
}

// AcquireImage 只接受图片资源。代理回源时用它挡住非图片响应，
// 避免把任意 URL 的字节写进资源库。
func (s *Store) AcquireImage(ctx context.Context, rawURL string) (*model.Resource, error) {
	return s.acquire(ctx, rawURL, true)
}

func (s *Store) acquire(ctx context.Context, rawURL string, imageOnly bool) (*model.Resource, error) {
	if strings.TrimSpace(rawURL) == "" {
		return nil, nil
	}
	if strings.HasPrefix(rawURL, "derived:") {
		return nil, fmt.Errorf("派生资源暂不支持: %s", rawURL)
	}
	if existing, err := s.store.GetResource(ctx, rawURL); err != nil {
		return nil, err
	} else if existing != nil {
		if imageOnly && !strings.HasPrefix(existing.MimeType, "image/") {
			return nil, fmt.Errorf("资源不是图片: %s", existing.MimeType)
		}
		return existing, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("构造资源请求失败: %w", err)
	}
	// 多数图床会拦截脚本 UA 或空 Referer：javbus 等站点的图片在缺少浏览器头时直接 403。
	// Referer 只填图片自身的 origin，不伪造其他站点页面，避免把请求伪装成别家引用。
	req.Header.Set("User-Agent", s.userAgent(ctx))
	if parsed, err := url.Parse(rawURL); err == nil && parsed.Scheme != "" && parsed.Host != "" {
		req.Header.Set("Referer", parsed.Scheme+"://"+parsed.Host+"/")
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("下载资源失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("资源返回 %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("资源为空")
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	ext := extFromURL(rawURL)
	ext = sniffExt(data, ext)
	mimeType := sniffMIME(ext, resp.Header.Get("Content-Type"))
	if imageOnly && !strings.HasPrefix(mimeType, "image/") {
		return nil, fmt.Errorf("资源不是图片: %s", mimeType)
	}
	rel := filepath.Join(hash[:2], hash[2:4], hash+ext)
	path := filepath.Join(s.dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return nil, fmt.Errorf("写资源文件失败: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return nil, err
	}
	r := &model.Resource{
		URL: rawURL, FilePath: rel, MimeType: mimeType,
		ContentHash: hash, Meta: model.JSONMap{},
	}
	if err := s.store.SaveResource(ctx, r); err != nil {
		return nil, err
	}
	return r, nil
}

// LocalPath 返回资源的绝对路径。
func (s *Store) LocalPath(r *model.Resource) string {
	return filepath.Join(s.dir, r.FilePath)
}

// RemoveFile 删除资源文件，供清理任务与测试使用。
func (s *Store) RemoveFile(r *model.Resource) error {
	err := os.Remove(filepath.Join(s.dir, r.FilePath))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func extFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ".bin"
	}
	ext := strings.ToLower(filepath.Ext(u.Path))
	if ext == "" || len(ext) > 8 {
		return ".bin"
	}
	return ext
}

func sniffExt(data []byte, fallback string) string {
	switch {
	case len(data) > 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff:
		return ".jpg"
	case len(data) > 8 && string(data[:8]) == "\x89PNG\r\n\x1a\n":
		return ".png"
	case len(data) > 4 && string(data[:4]) == "RIFF" && len(data) > 11 && string(data[8:12]) == "WEBP":
		return ".webp"
	case len(data) > 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a"):
		return ".gif"
	case len(data) > 12 && string(data[:4]) == "\x00\x00\x01\x00":
		return ".ico"
	default:
		return fallback
	}
}

func sniffMIME(ext, header string) string {
	switch ext {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".ico":
		return "image/x-icon"
	}
	if header != "" {
		return header
	}
	return "application/octet-stream"
}
