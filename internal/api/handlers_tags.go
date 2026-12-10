package api

import (
	"net/http"
	"strings"

	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/store"
)

// handleListCanonicalTags 列出标签体系的规范词，供审核与合并。
func (s *Server) handleListCanonicalTags(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	offset, limit := pageQuery(r)
	items, total, err := s.store.ListTags(r.Context(), store.TagFilter{
		Status: q.Get("status"), Scope: q.Get("scope"), Search: q.Get("q"),
		Limit: limit, Offset: offset,
	})
	if err != nil {
		s.internalError(w, "handleListCanonicalTags", err)
		return
	}
	writeJSON(w, http.StatusOK, model.Page[model.Tag]{Items: items, Total: total, Offset: offset, Limit: limit})
}

func (s *Server) handleCreateTag(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LabelZH string           `json:"label_zh"`
		LabelEN string           `json:"label_en"`
		Scope   string           `json:"scope"`
		Status  string           `json:"status"`
		Aliases model.StringList `json:"aliases"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	id, err := s.store.CreateTag(r.Context(), &model.Tag{
		LabelZH: req.LabelZH, LabelEN: req.LabelEN, Scope: req.Scope, Status: req.Status,
	}, req.Aliases)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tag, err := s.store.GetTag(r.Context(), id)
	if err != nil {
		s.internalError(w, "handleCreateTag", err)
		return
	}
	writeJSON(w, http.StatusCreated, tag)
}

func (s *Server) handleGetTag(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tag, err := s.store.GetTag(r.Context(), id)
	if err != nil {
		s.internalError(w, "handleGetTag", err)
		return
	}
	if tag == nil {
		writeError(w, http.StatusNotFound, "标签不存在")
		return
	}
	writeJSON(w, http.StatusOK, tag)
}

// handleUpdateTag 支持改中文名、英文名、作用域与状态（审核通过 / 隐藏）。
func (s *Server) handleUpdateTag(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tag, err := s.store.GetTag(r.Context(), id)
	if err != nil {
		s.internalError(w, "handleUpdateTag", err)
		return
	}
	if tag == nil {
		writeError(w, http.StatusNotFound, "标签不存在")
		return
	}
	var req struct {
		LabelZH *string `json:"label_zh"`
		LabelEN *string `json:"label_en"`
		Scope   *string `json:"scope"`
		Status  *string `json:"status"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.LabelZH != nil {
		tag.LabelZH = *req.LabelZH
	}
	if req.LabelEN != nil {
		tag.LabelEN = *req.LabelEN
	}
	if req.Scope != nil {
		tag.Scope = *req.Scope
	}
	if req.Status != nil {
		tag.Status = *req.Status
	}
	if err := s.store.UpdateTag(r.Context(), tag); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := s.store.GetTag(r.Context(), id)
	if err != nil {
		s.internalError(w, "handleUpdateTag", err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

// handleMergeTag 把路径上的标签合并进 target_id。合并不可撤销，前端需二次确认。
func (s *Server) handleMergeTag(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req struct {
		TargetID int64 `json:"target_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.TargetID <= 0 {
		writeError(w, http.StatusBadRequest, "target_id 必填")
		return
	}
	if err := s.store.MergeTags(r.Context(), id, req.TargetID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	target, err := s.store.GetTag(r.Context(), req.TargetID)
	if err != nil {
		s.internalError(w, "handleMergeTag", err)
		return
	}
	writeJSON(w, http.StatusOK, target)
}

// handleSplitTag 把源标签的一部分拆成新规范词：指定别名与指定条目的关联迁过去。
func (s *Server) handleSplitTag(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req struct {
		LabelZH     string           `json:"label_zh"`
		LabelEN     string           `json:"label_en"`
		Scope       string           `json:"scope"`
		Aliases     model.StringList `json:"aliases"`
		MetadataIDs []int64          `json:"metadata_ids"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if batchTooLarge(w, len(req.MetadataIDs)) {
		return
	}
	newID, err := s.store.SplitTag(r.Context(), id, &model.Tag{
		LabelZH: req.LabelZH, LabelEN: req.LabelEN, Scope: req.Scope,
	}, req.Aliases, req.MetadataIDs)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tag, err := s.store.GetTag(r.Context(), newID)
	if err != nil {
		s.internalError(w, "handleSplitTag", err)
		return
	}
	writeJSON(w, http.StatusCreated, tag)
}

// handleTagAlias 增删别名。别名只是解析入口，不改变以规范名为准的展示。
func (s *Server) handleTagAlias(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req struct {
		Alias  string `json:"alias"`
		Action string `json:"action"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Alias) == "" {
		writeError(w, http.StatusBadRequest, "alias 必填")
		return
	}
	if req.Action == "detach" {
		err = s.store.DetachTagAlias(r.Context(), id, req.Alias)
	} else {
		err = s.store.AttachTagAlias(r.Context(), id, req.Alias)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tag, err := s.store.GetTag(r.Context(), id)
	if err != nil {
		s.internalError(w, "handleTagAlias", err)
		return
	}
	writeJSON(w, http.StatusOK, tag)
}
