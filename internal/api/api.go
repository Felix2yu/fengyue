// Package api 是 HTTP 适配层：鉴权、静态托管与 REST 路由。业务状态全在 store/engine。
package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Felix2yu/fengyue/internal/config"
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
}

func New(cfg config.Config, st *store.Store, engine *task.Engine) (*Server, error) {
	s := &Server{
		cfg: cfg, store: st, engine: engine,
		resources:  resource.New(st, cfg.DataDir),
		thumbnails: thumbnail.New(st, cfg.DataDir),
		mux:        http.NewServeMux(),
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
	return s, nil
}

func credential(configured, path, name string) (string, error) {
	switch configured {
	case "off":
		return "", nil
	case "":
		if b, err := os.ReadFile(path); err == nil {
			if token := strings.TrimSpace(string(b)); token != "" {
				log.Printf("%s token: %s", name, token)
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
		log.Printf("%s token: %s", name, token)
		return token, nil
	default:
		log.Printf("%s token: %s", name, configured)
		return configured, nil
	}
}

func (s *Server) Handler() http.Handler {
	return s.recoverMiddleware(s.loggingMiddleware(s.corsMiddleware(s.authMiddleware(s.mux))))
}

func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" {
			allow := "*"
			if s.token == "" {
				allow = r.Header.Get("Origin")
				for _, trusted := range s.cfg.TrustedOrigins {
					if strings.EqualFold(trusted, allow) {
						break
					}
					allow = ""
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
			s.store.AppendAppLog(level, "api", line, 0)
		}
	})
}

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.isExempt(r) {
			next.ServeHTTP(w, r)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") {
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
	if r.URL.Path == "/api/health" || r.URL.Path == "/api/agent-guide" || r.URL.Path == "/api/auth/status" {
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

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"detail": message})
}

func decodeJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 8<<20))
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("请求体不是合法 JSON: %w", err)
	}
	return nil
}

func pathID(r *http.Request, name string) (int64, error) {
	raw := r.PathValue(name)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("非法的 %s: %s", name, raw)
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
	n, _ := strconv.Atoi(r.URL.Query().Get(key))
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
		_ = f.Close()
		if path == "index.html" {
			s.writeIndex(w)
			return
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
	f, err := s.static.Open("index.html")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "前端入口不可用")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
