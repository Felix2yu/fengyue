package api

import (
	"net/http"

	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/store"
)

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	offset, limit := pageQuery(r)
	items, total, err := s.store.ListTasks(store.TaskFilter{
		Status: r.URL.Query().Get("status"), Type: r.URL.Query().Get("type"),
		Offset: offset, Limit: limit,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for i := range items {
		items[i].Payload, items[i].Result = nil, nil
	}
	writeJSON(w, http.StatusOK, model.Page[model.Task]{Items: items, Total: total, Offset: offset, Limit: limit})
}

func (s *Server) handleGetTask(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	t, err := s.store.GetTask(id)
	if err != nil || t == nil {
		writeError(w, http.StatusNotFound, "任务不存在")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) handleTaskLogs(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	logs, err := s.store.ListTaskLogs(id, intQuery(r, "limit"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": logs})
}

func (s *Server) handleTaskBatch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TaskIDs []int64 `json:"task_ids"`
		Action  string  `json:"action"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var affected int
	var newIDs []int64
	var err error
	switch req.Action {
	case "cancel":
		affected, err = s.store.CancelTasks(req.TaskIDs)
	case "delete":
		affected, err = s.store.DeleteTasks(req.TaskIDs)
	case "retry":
		for _, id := range req.TaskIDs {
			newID, e := s.store.RetryTask(id)
			if e != nil {
				continue
			}
			newIDs = append(newIDs, newID)
		}
		affected = len(newIDs)
	default:
		writeError(w, http.StatusBadRequest, "未知 action")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"affected": affected, "task_ids": newIDs})
}

func (s *Server) handleWorkerControl(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paused *bool `json:"paused"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Paused != nil {
		s.engine.SetPaused(*req.Paused)
	}
	writeJSON(w, http.StatusOK, map[string]any{"paused": s.engine.IsPaused()})
}
