package builtin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Felix2yu/fengyue/internal/config"
	"golang.org/x/text/encoding/htmlindex"
)

// metaCharsetRE 匹配 HTML 里声明的字符集，供非 UTF-8 页面转码。
var metaCharsetRE = regexp.MustCompile(`(?i)<meta[^>]+charset=["']?([a-z0-9_-]+)`)

// defaultAcceptLanguage 同时用于直连请求与 CDP 的 UA 覆盖，避免两处声明不同语言偏好。
const defaultAcceptLanguage = "zh-CN,zh;q=0.9,ja;q=0.8,en;q=0.7"

// HTTPStatusError 让适配器区分「站点没有该番号」(404) 与真实的获取失败。
type HTTPStatusError struct {
	Code   int
	Status string
}

func (e *HTTPStatusError) Error() string { return "HTTP " + e.Status }

// Doer 是最小 HTTP 抽象，便于测试注入与代理注入。
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// Renderer 在直连命中拦截页时把页面交给外部浏览器渲染。
type Renderer interface {
	Render(ctx context.Context, pageURL string, cookies map[string]string) (string, error)
}

// Client 是站点适配器共用的 HTTP 入口，统一超时、请求头、Cookie 与编码处理。
type Client struct {
	doer     Doer
	renderer Renderer
	timeout  time.Duration
	// ua 由热配置注入；原子值让运行中修改 UA 不必重建客户端。
	ua atomic.Pointer[string]
}

// NewClient 创建客户端；doer 为 nil 时使用 http.DefaultClient。
func NewClient(d Doer, r Renderer, timeout time.Duration) *Client {
	if d == nil {
		d = http.DefaultClient
	}
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	// (*CDPRenderer)(nil) 赋给接口后并非 nil；在这里收掉 typed nil，避免空指针渲染。
	if r != nil {
		v := reflect.ValueOf(r)
		if v.Kind() == reflect.Pointer && v.IsNil() {
			r = nil
		}
	}
	return &Client{doer: d, renderer: r, timeout: timeout}
}

// SetUserAgent 设置出站 UA；空串回落默认浏览器标识。
// 热配置每次任务前读取，改完下一次请求即生效。
func (c *Client) SetUserAgent(ua string) {
	ua = strings.TrimSpace(ua)
	if ua == "" {
		ua = config.DefaultUserAgent
	}
	c.ua.Store(&ua)
}

func (c *Client) userAgent() string {
	if p := c.ua.Load(); p != nil {
		return *p
	}
	return config.DefaultUserAgent
}

// Renderer 返回当前配置的外部渲染器，未配置时为 nil。
func (c *Client) Renderer() Renderer { return c.renderer }

// GetText 请求页面文本。needsBrowser 为 true 时，直连命中拦截页或失败会升级到外部渲染。
func (c *Client) GetText(ctx context.Context, pageURL string, headers, cookies map[string]string, needsBrowser bool) (string, error) {
	body, err := c.getRaw(ctx, http.MethodGet, pageURL, headers, cookies, nil)
	if err == nil && (!needsBrowser || !isBlocked(body)) {
		return body, nil
	}
	if c.renderer == nil || !needsBrowser {
		return body, err
	}
	rendered, renderErr := c.renderer.Render(ctx, pageURL, cookies)
	if renderErr != nil {
		if err != nil {
			return "", fmt.Errorf("直连失败且渲染失败: %v; %w", renderErr, err)
		}
		return "", renderErr
	}
	return rendered, nil
}

// GetBytes 返回响应原始字节，供 gzip/deflate 目录等非文本资源使用。
func (c *Client) GetBytes(ctx context.Context, pageURL string, headers, cookies map[string]string) ([]byte, error) {
	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, pageURL, nil)
	if err != nil {
		return nil, err
	}
	c.applyRequest(req, headers, cookies)
	resp, err := c.doer.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &HTTPStatusError{Code: resp.StatusCode, Status: resp.Status}
	}
	return io.ReadAll(io.LimitReader(resp.Body, 32<<20))
}

// PostForm 发送表单请求并返回文本，供 jav321 这类以 POST 检索的站点使用。
func (c *Client) PostForm(ctx context.Context, pageURL string, headers, cookies map[string]string, form url.Values) (string, error) {
	h := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	for k, v := range headers {
		h[k] = v
	}
	return c.getRaw(ctx, http.MethodPost, pageURL, h, cookies, strings.NewReader(form.Encode()))
}

// GetJSON 请求并解析 JSON。
func (c *Client) GetJSON(ctx context.Context, pageURL string, headers map[string]string, out any) error {
	body, err := c.getRaw(ctx, http.MethodGet, pageURL, headers, nil, nil)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(body), out)
}

// PostJSON 发送 JSON 请求并解析响应。
func (c *Client) PostJSON(ctx context.Context, pageURL string, headers map[string]string, payload, out any) error {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	h := map[string]string{"Content-Type": "application/json"}
	for k, v := range headers {
		h[k] = v
	}
	body, err := c.getRaw(ctx, http.MethodPost, pageURL, h, nil, bytes.NewReader(encoded))
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(body), out)
}

func (c *Client) getRaw(ctx context.Context, method, pageURL string, headers, cookies map[string]string, body io.Reader) (string, error) {
	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, method, pageURL, body)
	if err != nil {
		return "", err
	}
	c.applyRequest(req, headers, cookies)
	resp, err := c.doer.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", &HTTPStatusError{Code: resp.StatusCode, Status: resp.Status}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return "", err
	}
	return decodeBody(raw, resp.Header.Get("Content-Type"))
}

func (c *Client) applyRequest(req *http.Request, headers, cookies map[string]string) {
	req.Header.Set("User-Agent", c.userAgent())
	req.Header.Set("Accept-Language", defaultAcceptLanguage)
	// 来源级自定义头最后应用，允许单个站点覆盖 UA（例如需要特定 App 标识的接口）。
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	for k, v := range cookies {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
}

func decodeBody(raw []byte, contentType string) (string, error) {
	charset := ""
	if mediaType, params, err := mime.ParseMediaType(contentType); err == nil {
		_ = mediaType
		charset = params["charset"]
	}
	if charset == "" {
		end := len(raw)
		if end > 4096 {
			end = 4096
		}
		if m := metaCharsetRE.FindSubmatch(raw[:end]); len(m) > 1 {
			charset = strings.ToLower(string(m[1]))
		}
	}
	if charset == "" || charset == "utf8" || strings.EqualFold(charset, "utf-8") {
		return string(raw), nil
	}
	enc, err := htmlindex.Get(charset)
	if err != nil {
		return string(raw), nil
	}
	decoded, err := enc.NewDecoder().Bytes(raw)
	if err != nil {
		return string(raw), nil
	}
	return string(decoded), nil
}

// isBlocked 识别常见的挑战页与 javdb 登录面板（两者都返回 200）。
func isBlocked(body string) bool {
	lower := strings.ToLower(body)
	for _, marker := range []string{
		"cf-challenge", "just a moment...", "checking your browser",
		"attention required! | cloudflare", "enable javascript and cookies to continue",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return strings.Contains(body, "auth-view") && strings.Contains(lower, `type="password"`)
}
