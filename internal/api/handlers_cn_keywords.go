package api

import (
	"net/http"
	"strings"

	"github.com/Felix2yu/fengyue/internal/model"
)

func (s *Server) handleListCNKeywords(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListCNKeywords(r.Context(), false)
	if err != nil {
		s.internalError(w, "handleListCNKeywords", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateCNKeyword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Keyword  string           `json:"keyword"`
		Kind     string           `json:"kind"`
		Synonyms model.StringList `json:"synonyms"`
		Enabled  *bool            `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Keyword) == "" {
		writeError(w, http.StatusBadRequest, "keyword 必填")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	keyword := &model.CNKeyword{
		Keyword: req.Keyword, Kind: model.NormalizeKeywordKind(req.Kind),
		Synonyms: req.Synonyms, Enabled: enabled,
	}
	id, err := s.store.SaveCNKeyword(r.Context(), keyword)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	keyword.ID = id
	writeJSON(w, http.StatusCreated, keyword)
}

func (s *Server) handleUpdateCNKeyword(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	keyword, err := s.store.GetCNKeyword(r.Context(), id)
	if err != nil {
		s.internalError(w, "handleUpdateCNKeyword", err)
		return
	}
	if keyword == nil {
		writeError(w, http.StatusNotFound, "关键词不存在")
		return
	}
	if err := decodeJSON(r, keyword); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	keyword.ID = id
	if _, err := s.store.SaveCNKeyword(r.Context(), keyword); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, keyword)
}

func (s *Server) handleDeleteCNKeyword(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.DeleteCNKeyword(r.Context(), id); err != nil {
		s.internalError(w, "handleDeleteCNKeyword", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
