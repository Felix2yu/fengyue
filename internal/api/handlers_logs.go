package api

import (
	"net/http"

	"github.com/Felix2yu/fengyue/internal/store"
)

func (s *Server) handleListAppLogs(w http.ResponseWriter, r *http.Request) {
	offset, limit := pageQuery(r)
	q := r.URL.Query()
	items, total, err := s.store.ListAppLogs(r.Context(), store.AppLogFilter{
		Level: q.Get("level"), Search: q.Get("q"), Offset: offset, Limit: limit,
	})
	if err != nil {
		s.internalError(w, "handleListAppLogs", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "total": total, "offset": offset, "limit": limit,
	})
}

func (s *Server) handleClearAppLogs(w http.ResponseWriter, r *http.Request) {
	if err := s.store.ClearAppLogs(r.Context()); err != nil {
		s.internalError(w, "handleClearAppLogs", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
