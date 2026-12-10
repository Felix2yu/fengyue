package api

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Felix2yu/fengyue/internal/config"
	"github.com/Felix2yu/fengyue/internal/model"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "fengyue"})
}

func (s *Server) handleAgentGuide(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if _, err := w.Write([]byte(`风月 API 接入说明
=====================
所有 /api/* 端点需 Authorization: Bearer <token>（浏览器登录后使用 Cookie）。
token 在容器首次启动时打印到 docker logs，也可从数据目录 token 文件读取。

只读：
  GET  /api/health                 就绪探测（免鉴权）
  GET  /api/stats                  全局计数（片库/文件/库/订阅/任务）
  GET  /api/metadata               分页浏览番号条目
  GET  /api/metadata/{id}          条目详情（含 raw、来源与 favorite 布尔）
  GET  /api/metadata/{id}/cover    封面图：WebP 缓存/本地资源/媒体目录优先，远程回退
  POST /api/metadata/{id}/cover/refresh 清除该条目的 WebP 封面缓存
  POST /api/libraries/{id}/activity 标记媒体库磁盘已活动（外部改盘后调用）
  GET  /api/media?library_id=&region=&content_type=
                                   媒体文件索引（含关联番号）
  GET  /api/libraries              媒体库列表（region 为建库时指定的片区）
  GET  /api/tasks?status=failed    查询任务状态
  GET  /api/config                 查看热配置（来源与字段优先级）
  GET  /api/categories             演员/标签/片商/发行商/系列/导演聚合计数（pending_tags 为待审核数）
  GET  /api/tags?status=&q=        标签规范词列表（含别名与挂载数）
  POST /api/tags                   {"label_zh":"巨乳","label_en":"Big Tits","aliases":["big-tits"]}
  PATCH /api/tags/{id}             改中文名/英文名/作用域/状态（active 审核通过、hidden 隐藏）
  POST /api/tags/{id}/merge        {"target_id":5} 合并标签，不可撤销
  POST /api/tags/{id}/split        {"label_zh":"新词","aliases":["x"],"metadata_ids":[1,2]}
                                   从源标签拆出新规范词，迁移指定别名与条目关联
  POST /api/tags/{id}/aliases      {"alias":"x","action":"attach|detach"}
  GET  /api/studios?q=             厂牌规范名列表（含别名与挂载数）
  POST /api/studios/merge          {"target_id":1,"source_id":2} 合并厂牌，改写条目 studio
  POST /api/studios/{id}/aliases   {"alias":"x","action":"attach|detach"}
  GET  /api/cn-keywords            国产关键词归一表（keyword + kind + synonyms）
  POST /api/cn-keywords            {"keyword":"麻豆传媒","kind":"tag","synonyms":["麻豆","MD"]}
                                   kind：tag 写标签、studio 写厂牌、actor 写演员
  PATCH/DELETE /api/cn-keywords/{id}
                                   关键词维护；重扫国产媒体库时按文件名套用
  GET  /api/actors                 演员列表（search/tag/sort_by/order）
  GET  /api/actors/{id}            演员详情与出演作品
  GET  /api/logs                   应用日志流水（level/q）；DELETE 清空
  POST /api/network/check          来源与 CDP 连通性检测

建档与刮削：
  POST /api/metadata               {"number":"ABC-123"} 仅建档，番号需可识别；
                                   {"region":"cn","title":"标题"} 国产无番号建档，按标题去重；
                                   重复返回 409（含已存在 id），新建返回 201
  POST /api/metadata/import        {"text":"ABC-123\nDEF-456","scrape":true,"region":"jp"}
                                   批量建档，逐行回执 invalid / existed
  POST /api/scrape                 {"number":"ABC-123"} 或 {"media_file_id":1} 发起刮削
  POST /api/metadata/batch/scrape  {"ids":[1,2]} 批量重新刮削
  POST /api/metadata/batch         {"ids":[1],"action":"favorite|unfavorite|delete"}
                                   批量接口 ids 单次最多 500 条
  POST /api/metadata/merge         {"target_id":1,"source_id":2,"rescrape":false}
  POST /api/metadata/{id}/adopt-source {"field":"title","site":"javdb"} 采用来源快照并锁定字段
  POST /api/actors                 {"name":"演员名"} 建档
  PATCH /api/actors/{id}           编辑演员资料
  POST /api/actors/{id}/scrape     演员刮削入队
  POST /api/actors/batch/scrape    {"ids":[1,2]} 批量刮削
  POST /api/actors/merge           {"target_id":1,"source_id":2} 合并同一人的多个艺名
  POST /api/actors/{id}/tags       {"tag":"标签","action":"attach|detach"} 走统一规范词
  POST /api/actors/{id}/aliases    {"alias":"艺名","action":"attach|detach"}

媒体库与整理：
  POST /api/libraries/{id}/scan    扫描并回收已消失文件的索引
  POST /api/organize               {"media_file_id":1} 按模板落盘
  POST /api/media/batch/delete     {"ids":[1]} 只删索引，不动磁盘
  POST /api/media/{id}/detach      解除文件与条目的绑定

任务：任务按类型入队，调度由各业务端点负责，没有通用的 POST /api/tasks。
  GET  /api/tasks/{id}/logs        单任务叙事日志
  POST /api/tasks/batch            {"task_ids":[1],"action":"cancel|delete|retry"}
                                   cancel 只对排队中生效，delete 只对已结束生效
                                   回执 affected / skipped，skipped 即被规则挡下的条数
写入类操作只经 REST；不要直接修改 SQLite。`)); err != nil {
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
		writeError(w, http.StatusBadRequest, err.Error())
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
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	cfg, err := s.store.PatchSettings(r.Context(), patch)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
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
		writeError(w, http.StatusBadRequest, err.Error())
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
		return 0, fmt.Errorf("未知任务类型: %s", taskType)
	}
	return s.engine.Enqueue(ctx, taskType, payload, priority, model.NoID())
}

var allowedTaskTypes = map[string]bool{
	"scan_library": true, "scrape": true, "rescrape": true,
	"organize": true, "feed_fetch": true, "cleanup": true,
}
