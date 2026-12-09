package api

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/parsing"
	"github.com/Felix2yu/fengyue/internal/store"
)

func (s *Server) handleListLibraries(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListLibraries(r.Context())
	if err != nil {
		s.internalError(w, "handleListLibraries", err)
		return
	}
	// 列表也带上目录警告：库建好后根目录被删/被移走是最常见的「扫描不到文件」成因，
	// 只在建档时提示会让用户下次进页面看不到任何线索。
	out := make([]libraryResponse, 0, len(items))
	for _, lib := range items {
		out = append(out, libraryResponse{Library: lib, Warnings: s.libraryWarnings(lib.RootPath)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "total": len(out)})
}

func (s *Server) handleCreateLibrary(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name           string           `json:"name"`
		RootPath       string           `json:"root_path"`
		TargetRoot     string           `json:"target_root"`
		Region         string           `json:"region"`
		Templates      model.StringMap  `json:"templates"`
		MoveMode       string           `json:"move_mode"`
		Automation     string           `json:"automation"`
		AutoOrganize   bool             `json:"auto_organize"`
		WriteNFO       *bool            `json:"write_nfo"`
		CopyResources  *bool            `json:"copy_resources"`
		SkipPatterns   model.StringList `json:"skip_patterns"`
		TrailerPattern string           `json:"trailer_pattern"`
		MinFileSize    int64            `json:"min_file_size"`
		SubtitleExts   model.StringList `json:"subtitle_extensions"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name == "" || req.RootPath == "" {
		writeError(w, http.StatusBadRequest, "name 与 root_path 必填")
		return
	}
	if req.Region != "" && !parsing.ValidRegion(req.Region) {
		writeError(w, http.StatusBadRequest, "region 只能是 jp / cn / western")
		return
	}
	// 根目录允许暂时不存在（容器挂载可能晚于建档），但要把风险当次告知，
	// 而不是等第一次扫描才在任务日志里看到「根目录不可读」。
	warnings := s.libraryWarnings(req.RootPath)
	if req.TargetRoot != "" {
		abs, err := filepath.Abs(req.TargetRoot)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if !s.pathAllowed(abs) {
			writeError(w, http.StatusBadRequest, "整理目标位置不在安全目录内")
			return
		}
		req.TargetRoot = abs
	}
	cfg, err := s.store.GetSettings(r.Context())
	if err != nil {
		s.internalError(w, "handleCreateLibrary", err)
		return
	}
	writeNFO, copyResources := true, true
	if req.WriteNFO != nil {
		writeNFO = *req.WriteNFO
	}
	if req.CopyResources != nil {
		copyResources = *req.CopyResources
	}
	if req.SkipPatterns == nil {
		req.SkipPatterns = model.StringList{}
	}
	if req.SubtitleExts == nil {
		req.SubtitleExts = model.StringList(cfg.SubtitleExts)
	}
	lib := model.Library{
		Name: req.Name, RootPath: req.RootPath, TargetRoot: req.TargetRoot, Region: req.Region,
		Templates: req.Templates, MoveMode: req.MoveMode, Automation: req.Automation,
		AutoOrganize: req.AutoOrganize, WriteNFO: writeNFO, CopyResources: copyResources,
		SkipPatterns: req.SkipPatterns, TrailerPattern: req.TrailerPattern,
		MinFileSize: req.MinFileSize, SubtitleExts: req.SubtitleExts,
	}
	if lib.Region == "" {
		lib.Region = model.RegionJP
	}
	if len(lib.Templates) == 0 {
		lib.Templates = model.StringMap(cfg.DefaultTemplates)
	}
	if lib.MoveMode == "" {
		lib.MoveMode = "move"
	}
	if lib.MoveMode == "move" && lib.TargetRoot == "" {
		if req.MoveMode == "move" {
			writeError(w, http.StatusBadRequest, "move 模式必须指定整理目标位置 target_root")
			return
		}
		// 兼容未显式声明 move_mode 的旧调用方：沿用根目录作为整理目标。
		lib.TargetRoot = lib.RootPath
	}
	if lib.Automation == "" {
		lib.Automation = "register"
	}
	id, err := s.store.CreateLibrary(r.Context(), &lib)
	if err != nil {
		writeError(w, http.StatusBadRequest, friendlyLibraryError(err))
		return
	}
	lib.ID = id
	writeJSON(w, http.StatusCreated, libraryResponse{Library: lib, Warnings: warnings})
}

// libraryResponse 在媒体库本体之外附带建档时的提示，前端可直接提示用户。
type libraryResponse struct {
	model.Library
	Warnings []string `json:"warnings,omitempty"`
}

// libraryWarnings 检查扫描根目录的可用性与可写性，只作提示，不阻断建档。
func (s *Server) libraryWarnings(rootPath string) []string {
	warnings := []string{}
	abs, err := filepath.Abs(rootPath)
	if err != nil {
		return append(warnings, "扫描根目录无法解析为绝对路径")
	}
	stat, err := os.Stat(abs)
	if err != nil || !stat.IsDir() {
		return append(warnings, "扫描根目录当前不存在或不是目录: "+abs)
	}
	if !s.pathAllowed(abs) {
		warnings = append(warnings, "扫描根目录不在 FENGYUE_SAFE_DIRS 内，整理时可能被拒绝")
	}
	return warnings
}

// friendlyLibraryError 把 SQLite 的原始约束错误翻成可读提示。
func friendlyLibraryError(err error) string {
	if strings.Contains(err.Error(), "UNIQUE") {
		return "该扫描根目录已登记为其他媒体库，一个目录只能建一个库"
	}
	return err.Error()
}

func (s *Server) handleUpdateLibrary(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	lib, err := s.store.GetLibrary(r.Context(), id)
	if err != nil || lib == nil {
		writeError(w, http.StatusNotFound, "媒体库不存在")
		return
	}
	if err := decodeJSON(r, lib); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	lib.ID = id
	if lib.Region != "" && !parsing.ValidRegion(lib.Region) {
		writeError(w, http.StatusBadRequest, "region 只能是 jp / cn / western")
		return
	}
	if lib.Region == "" {
		lib.Region = model.RegionJP
	}
	if lib.TargetRoot != "" {
		abs, err := filepath.Abs(lib.TargetRoot)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if !s.pathAllowed(abs) {
			writeError(w, http.StatusBadRequest, "整理目标位置不在安全目录内")
			return
		}
		lib.TargetRoot = abs
	}
	if lib.MoveMode == "move" && strings.TrimSpace(lib.TargetRoot) == "" {
		writeError(w, http.StatusBadRequest, "move 模式必须指定整理目标位置 target_root")
		return
	}
	if err := s.store.UpdateLibrary(r.Context(), lib); err != nil {
		writeError(w, http.StatusBadRequest, friendlyLibraryError(err))
		return
	}
	writeJSON(w, http.StatusOK, libraryResponse{Library: *lib, Warnings: s.libraryWarnings(lib.RootPath)})
}

func (s *Server) handleDeleteLibrary(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// 删库会级联删掉该库的全部文件索引，磁盘文件与条目本身保留；
	// 删之前把数量报给前端，确认文案才说得准。
	files, err := s.store.CountLibraryMediaFiles(r.Context(), id)
	if err != nil {
		s.internalError(w, "handleDeleteLibrary", err)
		return
	}
	if err := s.store.DeleteLibrary(r.Context(), id); err != nil {
		s.internalError(w, "handleDeleteLibrary", err)
		return
	}
	orphans, err := s.store.CountOrphanMetadata(r.Context())
	if err != nil {
		orphans = 0
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted_media_files": files, "orphan_metadata": orphans,
	})
}

func (s *Server) handleScanLibrary(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.MarkLibraryActivity(r.Context(), id); err != nil {
		log.Printf("标记媒体库 %d 活动失败: %v", id, err)
	}
	taskID, err := s.enqueue(r.Context(), "scan_library", map[string]any{"library_id": id}, 5)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"task_id": taskID})
}

func (s *Server) handleLibraryActivity(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.store.GetLibrary(r.Context(), id); err != nil {
		writeError(w, http.StatusNotFound, "媒体库不存在")
		return
	}
	if err := s.store.MarkLibraryActivity(r.Context(), id); err != nil {
		s.internalError(w, "handleLibraryActivity", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleOrganizeLibrary 为该库已登记的全部文件入队整理任务。
// 单独设置 move 模式并不会移动文件，必须有人触发整理；这个文件级入口补上「整库」这一层。
func (s *Server) handleOrganizeLibrary(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	lib, err := s.store.GetLibrary(r.Context(), id)
	if err != nil || lib == nil {
		writeError(w, http.StatusNotFound, "媒体库不存在")
		return
	}
	rows, err := s.store.ListMediaPathRows(r.Context(), id)
	if err != nil {
		s.internalError(w, "handleOrganizeLibrary", err)
		return
	}
	queued, skipped := 0, 0
	for _, row := range rows {
		payload := map[string]any{"media_file_id": row.ID}
		b, err := json.Marshal(payload)
		if err != nil {
			skipped++
			continue
		}
		// 已有同参数的排队 / 运行中任务时不再重复入队，避免连点造成多次搬移。
		active, err := s.store.HasActiveTaskWithPayload(r.Context(), "organize", string(b))
		if err != nil || active {
			skipped++
			continue
		}
		if _, err := s.enqueue(r.Context(), "organize", payload, 5); err != nil {
			skipped++
			continue
		}
		queued++
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"queued": queued, "skipped": skipped})
}

func (s *Server) handleListMedia(w http.ResponseWriter, r *http.Request) {
	offset, limit := pageQuery(r)
	q := r.URL.Query()
	items, total, err := s.store.ListMediaFiles(r.Context(), store.MediaFilter{
		LibraryID:   int64(intQuery(r, "library_id")),
		MetadataID:  int64(intQuery(r, "metadata_id")),
		Search:      q.Get("search"),
		Region:      q.Get("region"),
		ContentType: q.Get("content_type"),
		Definition:  q.Get("definition"),
		Uncensored:  boolQuery(r, "uncensored"),
		Offset:      offset, Limit: limit, Sort: q.Get("sort_by"), Order: q.Get("order"),
	})
	if err != nil {
		s.internalError(w, "handleListMedia", err)
		return
	}
	writeJSON(w, http.StatusOK, model.Page[model.MediaFile]{Items: items, Total: total, Offset: offset, Limit: limit})
}

func (s *Server) handleDeleteMedia(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []int64 `json:"ids"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if batchTooLarge(w, len(req.IDs)) {
		return
	}
	changed, err := s.store.DeleteMediaFiles(r.Context(), req.IDs)
	if err != nil {
		s.internalError(w, "handleDeleteMedia", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": changed})
}

func (s *Server) handleScrape(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Number      string `json:"number"`
		ContentType string `json:"content_type"`
		UseCache    *bool  `json:"use_cache"`
		MediaFileID int64  `json:"media_file_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Number == "" && req.MediaFileID == 0 {
		writeError(w, http.StatusBadRequest, "number 或 media_file_id 必填")
		return
	}
	if req.MediaFileID > 0 {
		s.markMediaActivity(r.Context(), req.MediaFileID)
	}
	if req.Number != "" {
		number := parsing.NormalizeNumber(req.Number)
		if number == "" {
			writeError(w, http.StatusBadRequest, "番号无法识别，请检查格式（例如 ABC-123）")
			return
		}
		req.Number = number
	}
	payload := map[string]any{
		"number": req.Number, "content_type": req.ContentType, "media_file_id": req.MediaFileID,
	}
	if req.UseCache != nil {
		payload["use_cache"] = *req.UseCache
	}
	taskID, err := s.enqueue(r.Context(), "scrape", payload, 5)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"task_id": taskID})
}

// handleDetachMedia 解除文件与条目的绑定，用于纠正识别错番号的文件。
func (s *Server) handleDetachMedia(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	f, err := s.store.GetMediaFile(r.Context(), id)
	if err != nil || f == nil {
		writeError(w, http.StatusNotFound, "媒体文件不存在")
		return
	}
	if err := s.store.DetachMediaMetadata(r.Context(), id); err != nil {
		s.internalError(w, "handleDetachMedia", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"detached": id, "number": f.Number})
}

func (s *Server) handleOrganize(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MediaFileID int64 `json:"media_file_id"`
	}
	if err := decodeJSON(r, &req); err != nil || req.MediaFileID == 0 {
		writeError(w, http.StatusBadRequest, "media_file_id 必填")
		return
	}
	s.markMediaActivity(r.Context(), req.MediaFileID)
	taskID, err := s.enqueue(r.Context(), "organize", map[string]any{"media_file_id": req.MediaFileID}, 5)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"task_id": taskID})
}

func (s *Server) markMediaActivity(ctx context.Context, mediaFileID int64) {
	f, err := s.store.GetMediaFile(ctx, mediaFileID)
	if err != nil || f == nil {
		return
	}
	if err := s.store.MarkLibraryActivity(ctx, f.LibraryID); err != nil {
		log.Printf("标记媒体库 %d 活动失败: %v", f.LibraryID, err)
	}
}

func (s *Server) handleCleanup(w http.ResponseWriter, r *http.Request) {
	taskID, err := s.enqueue(r.Context(), "cleanup", map[string]any{}, 0)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"task_id": taskID})
}
