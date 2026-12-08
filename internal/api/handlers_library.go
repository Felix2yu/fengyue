package api

import (
	"net/http"
	"path/filepath"
	"strings"

	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/store"
)

func (s *Server) handleListLibraries(w http.ResponseWriter, _ *http.Request) {
	items, err := s.store.ListLibraries()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (s *Server) handleCreateLibrary(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name           string           `json:"name"`
		RootPath       string           `json:"root_path"`
		TargetRoot     string           `json:"target_root"`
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
	cfg, err := s.store.GetSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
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
		Name: req.Name, RootPath: req.RootPath, TargetRoot: req.TargetRoot, Templates: req.Templates,
		MoveMode: req.MoveMode, Automation: req.Automation, AutoOrganize: req.AutoOrganize,
		WriteNFO: writeNFO, CopyResources: copyResources, SkipPatterns: req.SkipPatterns,
		TrailerPattern: req.TrailerPattern, MinFileSize: req.MinFileSize, SubtitleExts: req.SubtitleExts,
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
	id, err := s.store.CreateLibrary(&lib)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	lib.ID = id
	writeJSON(w, http.StatusCreated, lib)
}

func (s *Server) handleUpdateLibrary(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	lib, err := s.store.GetLibrary(id)
	if err != nil || lib == nil {
		writeError(w, http.StatusNotFound, "媒体库不存在")
		return
	}
	if err := decodeJSON(r, lib); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	lib.ID = id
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
	if err := s.store.UpdateLibrary(lib); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, lib)
}

func (s *Server) handleDeleteLibrary(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.DeleteLibrary(id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleScanLibrary(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	taskID, err := s.enqueue("scan_library", map[string]any{"library_id": id}, 5)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"task_id": taskID})
}

func (s *Server) handleListMedia(w http.ResponseWriter, r *http.Request) {
	offset, limit := pageQuery(r)
	q := r.URL.Query()
	items, total, err := s.store.ListMediaFiles(store.MediaFilter{
		LibraryID:   int64(intQuery(r, "library_id")),
		MetadataID:  int64(intQuery(r, "metadata_id")),
		Search:      q.Get("search"),
		ContentType: q.Get("content_type"),
		Definition:  q.Get("definition"),
		Uncensored:  boolQuery(r, "uncensored"),
		Offset:      offset, Limit: limit, Sort: q.Get("sort_by"), Order: q.Get("order"),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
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
	changed, err := s.store.DeleteMediaFiles(req.IDs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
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
	payload := map[string]any{
		"number": req.Number, "content_type": req.ContentType, "media_file_id": req.MediaFileID,
	}
	if req.UseCache != nil {
		payload["use_cache"] = *req.UseCache
	}
	taskID, err := s.enqueue("scrape", payload, 5)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"task_id": taskID})
}

func (s *Server) handleOrganize(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MediaFileID int64 `json:"media_file_id"`
	}
	if err := decodeJSON(r, &req); err != nil || req.MediaFileID == 0 {
		writeError(w, http.StatusBadRequest, "media_file_id 必填")
		return
	}
	taskID, err := s.enqueue("organize", map[string]any{"media_file_id": req.MediaFileID}, 5)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"task_id": taskID})
}

func (s *Server) handleCleanup(w http.ResponseWriter, _ *http.Request) {
	taskID, err := s.enqueue("cleanup", map[string]any{}, 0)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"task_id": taskID})
}
