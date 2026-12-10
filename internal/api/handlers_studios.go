package api

import (
	"net/http"

	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/store"
)

func (s *Server) handleListStudios(w http.ResponseWriter, r *http.Request) {
	offset, limit := pageQuery(r)
	q := r.URL.Query()
	items, total, err := s.store.ListStudios(r.Context(), store.StudioFilter{
		Search: q.Get("q"), Limit: limit, Offset: offset,
	})
	if err != nil {
		s.internalError(w, "handleListStudios", err)
		return
	}
	writeJSON(w, http.StatusOK, model.Page[model.Studio]{Items: items, Total: total, Offset: offset, Limit: limit})
}

// handleMergeStudios 把 source_id 并入 target_id，条目上的规范名随之改写。
func (s *Server) handleMergeStudios(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TargetID int64 `json:"target_id"`
		SourceID int64 `json:"source_id"`
	}
	if err := decodeJSON(r, &req); err != nil || req.TargetID == 0 || req.SourceID == 0 {
		writeError(w, http.StatusBadRequest, "target_id 与 source_id 必填")
		return
	}
	if err := s.store.MergeStudios(r.Context(), req.TargetID, req.SourceID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	target, err := s.store.GetStudio(r.Context(), req.TargetID)
	if err != nil {
		s.internalError(w, "handleMergeStudios", err)
		return
	}
	writeJSON(w, http.StatusOK, target)
}

func (s *Server) handleStudioAlias(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req struct {
		Alias  string `json:"alias"`
		Action string `json:"action"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Alias == "" {
		writeError(w, http.StatusBadRequest, "alias 必填")
		return
	}
	if req.Action != "attach" && req.Action != "detach" {
		writeError(w, http.StatusBadRequest, "action 必须为 attach 或 detach")
		return
	}
	if err := s.store.SetStudioAlias(r.Context(), id, req.Alias, req.Action == "attach"); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	studio, err := s.store.GetStudio(r.Context(), id)
	if err != nil {
		s.internalError(w, "handleStudioAlias", err)
		return
	}
	writeJSON(w, http.StatusOK, studio)
}
