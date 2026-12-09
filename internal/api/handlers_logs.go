package api

import (
	"net/http"

	"github.com/Felix2yu/fengyue/internal/store"
)

func (s *Server) handleListAppLogs(w http.ResponseWriter, r *http.Request) {
	offset, limit := pageQuery(r)
	q := r.URL.Query()
	items, total, err := s.store.ListAppLogs(store.AppLogFilter{
		Level: q.Get("level"), Search: q.Get("q"), Offset: offset, Limit: limit,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "total": total, "offset": offset, "limit": limit,
	})
}

func (s *Server) handleClearAppLogs(w http.ResponseWriter, _ *http.Request) {
	if err := s.store.ClearAppLogs(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
