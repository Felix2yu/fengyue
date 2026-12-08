package api

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Felix2yu/fengyue/internal/config"
	"github.com/Felix2yu/fengyue/internal/model"
)

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "fengyue"})
}

func (s *Server) handleAgentGuide(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(`风月 API 接入说明
=====================
所有 /api/* 端点需 Authorization: Bearer <token>（浏览器登录后使用 Cookie）。
token 在容器首次启动时打印到 docker logs，也可从数据目录 token 文件读取。

常用端点：
  GET  /api/health                 就绪探测（免鉴权）
  GET  /api/metadata               分页浏览番号条目
  GET  /api/metadata/{id}          条目详情（含 raw 与来源）
  POST /api/scrape                 {"number":"ABC-123"} 发起刮削
  POST /api/tasks                   {"type":"scan_library","payload":{}}
  GET  /api/tasks?status=failed    查询任务状态
  GET  /api/config                 查看热配置（来源与字段优先级）
  PATCH /api/config                整体替换某个配置段

写入类操作只经 REST；不要直接修改 SQLite。`))
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.token != "" && req.Token != s.token {
		writeError(w, http.StatusUnauthorized, "令牌错误")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: "fengyue_token", Value: s.token, Path: "/api", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Expires: time.Now().Add(30 * 24 * time.Hour),
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"auth_enabled": s.token != "", "image_token_enabled": s.imageToken != "",
	})
}

func (s *Server) handleSystem(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"version": "0.1.0", "data_dir": s.cfg.DataDir, "database": s.store.DBPath,
		"auth_enabled": s.token != "", "cdp_enabled": s.cfg.CDPURL != "",
	})
}

func (s *Server) handleGetConfig(w http.ResponseWriter, _ *http.Request) {
	cfg, err := s.store.GetSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handlePatchConfig(w http.ResponseWriter, r *http.Request) {
	var patch map[string]any
	if err := decodeJSON(r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	cfg, err := s.store.PatchSettings(patch)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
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
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.pathAllowed(abs) {
		writeError(w, http.StatusForbidden, "路径不在安全目录内")
		return
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		if os.IsNotExist(err) {
			writeError(w, http.StatusNotFound, "目录不存在")
		} else {
			writeError(w, http.StatusInternalServerError, err.Error())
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
	res, err := s.store.GetResourceByHash(hash)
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
	res, err := s.store.GetResource(raw)
	if err != nil || res == nil {
		writeError(w, http.StatusNotFound, "资源尚未缓存")
		return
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

func (s *Server) enqueue(taskType string, payload any, priority int) (int64, error) {
	if _, ok := allowedTaskTypes[taskType]; !ok {
		return 0, fmt.Errorf("未知任务类型: %s", taskType)
	}
	return s.engine.Enqueue(taskType, payload, priority, model.NoID())
}

var allowedTaskTypes = map[string]bool{
	"scan_library": true, "scrape": true, "rescrape": true,
	"organize": true, "feed_fetch": true, "cleanup": true,
}
