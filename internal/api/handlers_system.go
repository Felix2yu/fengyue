package api

import (
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Felix2yu/fengyue/internal/apperr"
	"github.com/Felix2yu/fengyue/internal/config"
	fengyuemcp "github.com/Felix2yu/fengyue/internal/mcp"
	"github.com/Felix2yu/fengyue/internal/model"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "fengyue"})
}

func (s *Server) handleAgentGuide(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if _, err := w.Write([]byte(fengyuemcp.AgentGuide)); err != nil {
		log.Printf("写接入说明失败: %v", err)
	}
}

// handleStats 用一次查询供齐首页所需的计数，替代前端十余个分页请求。
func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.store.GetStats(r.Context())
	if err != nil {
		s.internalError(w, "handleStats", err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.loginAllowed(r) {
		writeError(w, http.StatusTooManyRequests, "尝试过于频繁，请稍后再试")
		return
	}
	var req struct {
		Token string `json:"token"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeRequestError(w, err)
		return
	}
	if s.token != "" && req.Token != s.token {
		s.loginGate.fail(clientIP(r))
		writeError(w, http.StatusUnauthorized, "令牌错误")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: "fengyue_token", Value: s.token, Path: "/api", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Expires: time.Now().Add(30 * 24 * time.Hour),
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"auth_enabled": s.token != "", "image_token_enabled": s.imageToken != "",
	})
}

func (s *Server) handleSystem(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"version": "0.1.0", "data_dir": s.cfg.DataDir, "database": s.store.DBPath,
		"auth_enabled": s.token != "", "cdp_enabled": s.cfg.CDPURL != "",
	})
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.store.GetSettings(r.Context())
	if err != nil {
		s.internalError(w, "handleGetConfig", err)
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handlePatchConfig(w http.ResponseWriter, r *http.Request) {
	var patch map[string]any
	if err := decodeJSON(r, &patch); err != nil {
		writeRequestError(w, err)
		return
	}
	cfg, err := s.store.PatchSettings(r.Context(), patch)
	if err != nil {
		writeRequestError(w, err)
		return
	}
	// 收藏是键固定的系统标签：改名只换展示名，已有收藏关联保持不变。
	if cfg.FeatureTags.Favorite != "" {
		if _, err := s.store.EnsureFavoriteTag(r.Context(), cfg.FeatureTags.Favorite); err != nil {
			log.Printf("同步收藏标签失败: %v", err)
		}
	}
	// 热配置即时生效：通知 worker 监督者按新并发数增减 worker。
	s.engine.NotifyConfigChanged()
	writeJSON(w, http.StatusOK, cfg)
}

type fileEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	IsDir bool   `json:"is_dir"`
	Size  int64  `json:"size"`
}

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	if len(s.cfg.SafeDirs) == 0 {
		writeError(w, http.StatusInternalServerError, "没有配置安全目录")
		return
	}
	// roots 暴露全部安全目录根，前端据此列出可进入的目录，而不是固定停在第一个根。
	roots := make([]string, 0, len(s.cfg.SafeDirs))
	for _, dir := range s.cfg.SafeDirs {
		if dir == "ALLOW_ALL" {
			continue
		}
		if root, err := filepath.Abs(dir); err == nil {
			roots = append(roots, root)
		}
	}
	raw := r.URL.Query().Get("path")
	if raw == "" {
		raw = string(filepath.Separator)
		for _, root := range roots {
			if info, err := os.Stat(root); err == nil && info.IsDir() {
				raw = root
				break
			}
		}
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		writeRequestError(w, err)
		return
	}
	if !s.pathAllowed(abs) {
		writeError(w, http.StatusForbidden, "路径不在安全目录内")
		return
	}
	// 目录浏览确实访问了媒体盘，标记为活动；定时器据此决定是否值得检查变化。
	if libs, err := s.store.LibrariesForPath(r.Context(), abs); err == nil {
		for _, lib := range libs {
			if err := s.store.MarkLibraryActivity(r.Context(), lib.ID); err != nil {
				log.Printf("标记媒体库 %d 活动失败: %v", lib.ID, err)
			}
		}
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		if os.IsNotExist(err) {
			writeError(w, http.StatusNotFound, "目录不存在")
		} else {
			s.internalError(w, "handleFiles", err)
		}
		return
	}
	out := make([]fileEntry, 0, len(entries))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, fileEntry{
			Name: e.Name(), Path: filepath.Join(abs, e.Name()), IsDir: e.IsDir(), Size: info.Size(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	writeJSON(w, http.StatusOK, map[string]any{"path": abs, "roots": roots, "entries": out})
}

func (s *Server) pathAllowed(abs string) bool {
	return config.IsPathAllowed(s.cfg.SafeDirs, abs)
}

func (s *Server) handleResource(w http.ResponseWriter, r *http.Request) {
	hash := r.PathValue("hash")
	res, err := s.store.GetResourceByHash(r.Context(), hash)
	if err != nil || res == nil {
		writeError(w, http.StatusNotFound, "资源不存在")
		return
	}
	path := s.resources.LocalPath(res)
	f, err := os.Open(path)
	if err != nil {
		writeError(w, http.StatusNotFound, "资源文件不存在")
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", res.MimeType)
	w.Header().Set("ETag", `"`+res.ContentHash+`"`)
	w.Header().Set("Cache-Control", "public, no-cache")
	http.ServeContent(w, r, filepath.Base(path), time.Time{}, f)
}

func (s *Server) handleProxy(w http.ResponseWriter, r *http.Request) {
	raw := r.URL.Query().Get("url")
	if raw == "" {
		writeError(w, http.StatusBadRequest, "缺少 url 参数")
		return
	}
	res, err := s.store.GetResource(r.Context(), raw)
	if err != nil {
		s.internalError(w, "handleProxy", err)
		return
	}
	if res == nil {
		// 未缓存时按需回源：历史条目与关闭「下载海报」的部署也能出图。
		// 只接受图片，避免这个端点被当成通用下载代理。
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		res, err = s.resources.AcquireImage(ctx, raw)
		if err != nil || res == nil {
			writeError(w, http.StatusNotFound, "资源尚未缓存，且按需回源失败")
			return
		}
	}
	f, err := os.Open(s.resources.LocalPath(res))
	if err != nil {
		writeError(w, http.StatusNotFound, "资源文件不存在")
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", res.MimeType)
	w.Header().Set("ETag", `"`+res.ContentHash+`"`)
	w.Header().Set("Cache-Control", "public, no-cache")
	http.ServeContent(w, r, filepath.Base(res.FilePath), time.Time{}, f)
}

func (s *Server) enqueue(ctx context.Context, taskType string, payload any, priority int) (int64, error) {
	if _, ok := allowedTaskTypes[taskType]; !ok {
		return 0, apperr.Errorf("未知任务类型: %s", taskType)
	}
	return s.engine.Enqueue(ctx, taskType, payload, priority, model.NoID())
}

var allowedTaskTypes = map[string]bool{
	"scan_library": true, "scrape": true, "rescrape": true,
	"organize": true, "feed_fetch": true, "cleanup": true,
}
