// Package api 是 HTTP 适配层：鉴权、静态托管与 REST 路由。业务状态全在 store/engine。
package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Felix2yu/fengyue/internal/apperr"
	"github.com/Felix2yu/fengyue/internal/config"
	fengyuemcp "github.com/Felix2yu/fengyue/internal/mcp"
	"github.com/Felix2yu/fengyue/internal/resource"
	"github.com/Felix2yu/fengyue/internal/store"
	"github.com/Felix2yu/fengyue/internal/task"
	"github.com/Felix2yu/fengyue/internal/thumbnail"
	webfs "github.com/Felix2yu/fengyue/internal/web"
)

type Server struct {
	cfg        config.Config
	store      *store.Store
	engine     *task.Engine
	resources  *resource.Store
	thumbnails *thumbnail.Service
	token      string
	imageToken string
	mux        *http.ServeMux
	static     fs.FS
	loginGate  *loginGate

	// index.html 启动后读一次缓存，避免每个首页请求都整文件 io.ReadAll。
	indexOnce sync.Once
	indexHTML []byte
	indexErr  error
}

// loginGate 限制同一来源 IP 的登录失败频率，防止短 token 被在线爆破。
type loginGate struct {
	mu       sync.Mutex
	failures map[string][]time.Time
}

const (
	loginWindow  = 5 * time.Minute
	loginMaxFail = 10
)

func newLoginGate() *loginGate { return &loginGate{failures: map[string][]time.Time{}} }

func (g *loginGate) allow(ip string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	kept := g.failures[ip][:0]
	for _, t := range g.failures[ip] {
		if now.Sub(t) < loginWindow {
			kept = append(kept, t)
		}
	}
	g.failures[ip] = kept
	return len(kept) < loginMaxFail
}

func (g *loginGate) fail(ip string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.failures[ip] = append(g.failures[ip], time.Now())
}

func clientIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// loginAllowed 判断当前来源 IP 是否还能尝试登录；handleLogin 在校验前调用。
func (s *Server) loginAllowed(r *http.Request) bool {
	return s.loginGate.allow(clientIP(r))
}

func New(cfg config.Config, st *store.Store, engine *task.Engine) (*Server, error) {
	s := &Server{
		cfg: cfg, store: st, engine: engine,
		resources: resource.New(st, cfg.DataDir, func(ctx context.Context) string {
			settings, err := st.GetSettings(ctx)
			if err != nil {
				return ""
			}
			return settings.Scraping.ResolveUserAgent()
		}),
		thumbnails: thumbnail.New(st, cfg.DataDir),
		mux:        http.NewServeMux(),
		loginGate:  newLoginGate(),
	}
	var err error
	s.token, err = credential(cfg.Token, filepath.Join(cfg.DataDir, "token"), "API")
	if err != nil {
		return nil, err
	}
	if s.token != "" {
		s.imageToken, err = credential(cfg.ImageToken, filepath.Join(cfg.DataDir, "image_token"), "图片")
		if err != nil {
			return nil, err
		}
	}
	s.static, err = webfs.FS()
	if err != nil {
		return nil, err
	}
	s.routes()
	// MCP 与 REST 共用同一令牌门禁（authMiddleware 一并校验 /mcp）。
	s.mux.Handle("/mcp", fengyuemcp.HTTPHandler(&fengyuemcp.Deps{Store: st, Engine: engine}))
	return s, nil
}

func credential(configured, path, name string) (string, error) {
	switch configured {
	case "off":
		return "", nil
	case "":
		if b, err := os.ReadFile(path); err == nil {
			if token := strings.TrimSpace(string(b)); token != "" {
				log.Printf("%s token 已从 %s 载入", name, path)
				return token, nil
			}
		}
		buf := make([]byte, 24)
		if _, err := rand.Read(buf); err != nil {
			return "", fmt.Errorf("生成%s token 失败: %w", name, err)
		}
		token := hex.EncodeToString(buf)
		if err := os.WriteFile(path, []byte(token+"\n"), 0o600); err != nil {
			return "", fmt.Errorf("保存%s token 失败: %w", name, err)
		}
		// 仅首次生成打印明文供启动取号（也可从 token 文件读取）；
		// 之后的启动只提示来源，不再把密钥写进日志。
		log.Printf("%s token: %s（仅此一次打印，已写入 %s）", name, token, path)
		return token, nil
	default:
		log.Printf("%s token 已从配置载入", name)
		return configured, nil
	}
}

func (s *Server) Handler() http.Handler {
	return s.recoverMiddleware(s.securityHeaders(s.loggingMiddleware(s.corsMiddleware(s.authMiddleware(s.mux)))))
}

// securityHeaders 补齐基础安全响应头：禁止 MIME 嗅探、防嵌套框架、
// 限制 referrer；CSP 只收紧 frame-ancestors/base/object，
// 不锁 script/style，避免误伤内嵌前端产物。
func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'; base-uri 'self'; object-src 'none'")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" {
			origin := r.Header.Get("Origin")
			w.Header().Add("Vary", "Origin")
			allow := "*"
			if s.token == "" {
				// 鉴权关闭时 CORS 是唯一的浏览器边界：只放行白名单命中的来源。
				// 旧实现在循环里清空 allow，多个条目时只有第一个能命中；
				// 白名单为空时还会把任意 Origin 原样反射出去。
				allow = ""
				for _, trusted := range s.cfg.TrustedOrigins {
					if strings.EqualFold(trusted, origin) {
						allow = origin
						break
					}
				}
			}
			if allow != "" {
				w.Header().Set("Access-Control-Allow-Origin", allow)
				w.Header().Set("Access-Control-Allow-Headers", "Authorization,Content-Type")
				w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PATCH,PUT,DELETE,OPTIONS")
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				log.Printf("panic: %v", err)
				writeError(w, http.StatusInternalServerError, "服务器内部错误")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (s *Server) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(sw, r)
		if !strings.HasPrefix(r.URL.Path, "/api/events") {
			line := fmt.Sprintf("%s %s %d %s", r.Method, r.URL.Path, sw.status, time.Since(start).Round(time.Millisecond))
			log.Printf("%s", line)
			level := "info"
			if sw.status >= 500 {
				level = "error"
			} else if sw.status >= 400 {
				level = "warn"
			}
			s.store.AppendAppLog(r.Context(), level, "api", line, 0)
		}
	})
}

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.isExempt(r) {
			next.ServeHTTP(w, r)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/mcp" {
			next.ServeHTTP(w, r)
			return
		}
		if !s.authorized(r) {
			writeError(w, http.StatusUnauthorized, "需要有效的访问令牌")
			return
		}
		if s.usesCookie(r) && !safeMethod(r.Method) && !s.browserSourceAllowed(r) {
			writeError(w, http.StatusForbidden, "浏览器来源校验失败")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) isExempt(r *http.Request) bool {
	if r.URL.Path == "/healthz" || r.URL.Path == "/api/health" || r.URL.Path == "/api/agent-guide" || r.URL.Path == "/api/auth/status" {
		return true
	}
	if r.URL.Path == "/api/auth/login" && r.Method == http.MethodPost {
		return true
	}
	if r.Method == http.MethodOptions {
		return true
	}
	return false
}

func (s *Server) authorized(r *http.Request) bool {
	if s.token == "" {
		return true
	}
	if strings.HasPrefix(r.URL.Path, "/api/resources/") && r.Method == http.MethodGet && s.imageToken != "" {
		if r.URL.Query().Get("token") == s.imageToken || bearer(r) == s.imageToken {
			return true
		}
	}
	if bearer(r) == s.token {
		return true
	}
	cookie, err := r.Cookie("fengyue_token")
	return err == nil && cookie.Value == s.token
}

func (s *Server) usesCookie(r *http.Request) bool {
	cookie, err := r.Cookie("fengyue_token")
	return err == nil && cookie.Value != ""
}

func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	return ""
}

func safeMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}

func (s *Server) browserSourceAllowed(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
		return site == "same-origin" || site == "none"
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	for _, trusted := range s.cfg.TrustedOrigins {
		if strings.EqualFold(origin, trusted) {
			return true
		}
	}
	return false
}

// maxBatchItems 限制单次批量请求的条目数：防巨量数组拖垮 SQLite 变量上限与响应体。
const maxBatchItems = 500

// batchTooLarge 超出批量上限时写出 400 并返回 true。
func batchTooLarge(w http.ResponseWriter, n int) bool {
	if n > maxBatchItems {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("单次批量最多 %d 条", maxBatchItems))
		return true
	}
	return false
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("写响应失败: %v", err)
	}
}

// internalError 记录内部错误细节，对外只回统一文案，
// 避免把 SQLite/IO 等内部信息透给客户端。
func (s *Server) internalError(w http.ResponseWriter, op string, err error) {
	log.Printf("%s 失败: %v", op, err)
	writeError(w, http.StatusInternalServerError, "服务器内部错误，请查看应用日志")
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"detail": message})
}

// writeRequestError：校验类错误回 400 中文文案；其余错误写入日志并回通用 500，
// 避免把 SQLite / 文件系统等内部信息透给前端。
func writeRequestError(w http.ResponseWriter, err error) {
	if apperr.IsValidation(err) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	log.Printf("请求处理失败: %v", err)
	writeError(w, http.StatusInternalServerError, "服务器内部错误，请查看应用日志")
}

// errorReason 把错误转成可放进逐条回执的原因文案：校验错误保留中文原文，
// 其余错误记日志后只给通用提示。
func errorReason(err error) string {
	if apperr.IsValidation(err) {
		return err.Error()
	}
	log.Printf("处理失败: %v", err)
	return "服务器内部错误"
}

func decodeJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 8<<20))
	if err := dec.Decode(v); err != nil {
		return apperr.New("请求体不是合法 JSON")
	}
	return nil
}

func pathID(r *http.Request, name string) (int64, error) {
	raw := r.PathValue(name)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.Errorf("非法的 %s: %s", name, raw)
	}
	return id, nil
}

func boolQuery(r *http.Request, key string) *bool {
	v, ok := r.URL.Query()[key]
	if !ok || len(v) == 0 || v[0] == "" {
		return nil
	}
	b := v[0] == "true" || v[0] == "1"
	return &b
}

func intQuery(r *http.Request, key string) int {
	n, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil {
		return 0 // 非数字参数按缺省 0 处理，由各查询的默认值兜底
	}
	return n
}

func pageQuery(r *http.Request) (int, int) {
	offset, limit := intQuery(r, "offset"), intQuery(r, "limit")
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = 24
	}
	if limit > 500 {
		limit = 500
	}
	return offset, limit
}

func (s *Server) serveStatic(w http.ResponseWriter, r *http.Request) {
	if !webfs.HasBuild() {
		writeError(w, http.StatusServiceUnavailable, "前端产物未构建；请执行 make build")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/")
	if path == "" {
		path = "index.html"
	}
	f, err := s.static.Open(path)
	if err == nil {
		if closeErr := f.Close(); closeErr != nil {
			log.Printf("关闭静态文件失败: %v", closeErr)
		}
		if path == "index.html" {
			s.writeIndex(w)
			return
		}
		switch {
		case path == "sw.js" || path == "registerSW.js":
			// Service Worker 与注册脚本必须每次回源校验，不能进长期缓存
			w.Header().Set("Cache-Control", "no-cache")
		case strings.HasSuffix(path, ".webmanifest"):
			// Go 内置 MIME 表不认 .webmanifest，不显式声明会被嗅探成纯文本
			w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
		case strings.HasPrefix(path, "_app/immutable/"):
			// SvelteKit 把带内容哈希的产物放在 _app/immutable/ 下，可长期缓存
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		http.FileServer(http.FS(s.static)).ServeHTTP(w, r)
		return
	}
	// SPA catch-all：非资源请求直接回退到 index.html。
	// 不能借 FileServer 改写路径请求 /index.html —— 它会 301 到 ./，把 /libraries 冲成 /。
	if ext := filepath.Ext(path); ext == "" {
		s.writeIndex(w)
		return
	}
	http.NotFound(w, r)
}

func (s *Server) writeIndex(w http.ResponseWriter) {
	s.indexOnce.Do(func() {
		f, err := s.static.Open("index.html")
		if err != nil {
			s.indexErr = err
			return
		}
		defer f.Close()
		s.indexHTML, s.indexErr = io.ReadAll(f)
	})
	if s.indexErr != nil {
		if os.IsNotExist(s.indexErr) {
			writeError(w, http.StatusInternalServerError, "前端入口不可用")
		} else {
			s.internalError(w, "writeIndex", s.indexErr)
		}
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(s.indexHTML); err != nil {
		log.Printf("写前端入口失败: %v", err)
	}
}
