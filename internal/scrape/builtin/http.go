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
	"time"

	"golang.org/x/text/encoding/htmlindex"
)

const defaultUA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"

var metaCharsetRE = regexp.MustCompile(`(?i)<meta[^>]+charset=["']?([a-z0-9_-]+)`)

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
	applyRequest(req, headers, cookies)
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
	applyRequest(req, headers, cookies)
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

func applyRequest(req *http.Request, headers, cookies map[string]string) {
	req.Header.Set("User-Agent", defaultUA)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,ja;q=0.8,en;q=0.7")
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
