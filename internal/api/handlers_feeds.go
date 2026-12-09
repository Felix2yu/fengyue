package api

import (
	"net/http"

	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/scheduler"
)

func (s *Server) handleListFeeds(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListFeeds(r.Context())
	if err != nil {
		s.internalError(w, "handleListFeeds", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (s *Server) handleCreateFeed(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		URL         string `json:"url"`
		IntervalMin int    `json:"interval_min"`
		AutoScrape  bool   `json:"auto_scrape"`
		ContentType string `json:"content_type"`
		Enabled     *bool  `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name == "" || req.URL == "" {
		writeError(w, http.StatusBadRequest, "name 与 url 必填")
		return
	}
	if req.IntervalMin <= 0 {
		req.IntervalMin = 360
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	f := &model.Feed{
		Name: req.Name, URL: req.URL, IntervalMin: req.IntervalMin, AutoScrape: req.AutoScrape,
		ContentType: req.ContentType, Enabled: enabled,
	}
	id, err := s.store.CreateFeed(r.Context(), f)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	f.ID = id
	writeJSON(w, http.StatusCreated, f)
}

func (s *Server) handleUpdateFeed(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	f, err := s.store.GetFeed(r.Context(), id)
	if err != nil || f == nil {
		writeError(w, http.StatusNotFound, "订阅源不存在")
		return
	}
	if err := decodeJSON(r, f); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	f.ID = id
	if err := s.store.UpdateFeed(r.Context(), f); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (s *Server) handleDeleteFeed(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.DeleteFeed(r.Context(), id); err != nil {
		s.internalError(w, "handleDeleteFeed", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleFetchFeed(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	taskID, err := s.enqueue(r.Context(), "feed_fetch", map[string]any{"feed_id": id}, 5)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"task_id": taskID})
}

func (s *Server) handleFeedItems(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	items, err := s.store.ListFeedItems(r.Context(), id, intQuery(r, "limit"))
	if err != nil {
		s.internalError(w, "handleFeedItems", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (s *Server) handleListSchedules(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListSchedules(r.Context())
	if err != nil {
		s.internalError(w, "handleListSchedules", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (s *Server) handleCreateSchedule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string        `json:"name"`
		Cron     string        `json:"cron"`
		TaskType string        `json:"task_type"`
		Payload  model.JSONMap `json:"payload"`
		Enabled  *bool         `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name == "" || req.Cron == "" || req.TaskType == "" {
		writeError(w, http.StatusBadRequest, "name、cron、task_type 必填")
		return
	}
	if !allowedTaskTypes[req.TaskType] {
		writeError(w, http.StatusBadRequest, "未知任务类型")
		return
	}
	next, err := scheduler.NextRun(req.Cron)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if req.Payload == nil {
		req.Payload = model.JSONMap{}
	}
	sc := &model.Schedule{
		Name: req.Name, Cron: req.Cron, TaskType: req.TaskType, Payload: req.Payload,
		Enabled: enabled, NextRun: next,
	}
	id, err := s.store.CreateSchedule(r.Context(), sc)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	sc.ID = id
	writeJSON(w, http.StatusCreated, sc)
}

func (s *Server) handleUpdateSchedule(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	sc, err := s.store.GetSchedule(r.Context(), id)
	if err != nil || sc == nil {
		writeError(w, http.StatusNotFound, "计划任务不存在")
		return
	}
	oldCron := sc.Cron
	if err := decodeJSON(r, sc); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	sc.ID = id
	// create 时校验过 task_type，PATCH 换值也必须重验，不能绕到引擎里才报错。
	if !allowedTaskTypes[sc.TaskType] {
		writeError(w, http.StatusBadRequest, "未知任务类型")
		return
	}
	if sc.Cron != oldCron {
		next, err := scheduler.NextRun(sc.Cron)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		sc.NextRun = next
	}
	if sc.Payload == nil {
		sc.Payload = model.JSONMap{}
	}
	if err := s.store.UpdateSchedule(r.Context(), sc); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sc)
}

func (s *Server) handleDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.DeleteSchedule(r.Context(), id); err != nil {
		s.internalError(w, "handleDeleteSchedule", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleTriggerSchedule(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	sc, err := s.store.GetSchedule(r.Context(), id)
	if err != nil || sc == nil {
		writeError(w, http.StatusNotFound, "计划任务不存在")
		return
	}
	taskID, err := s.enqueue(r.Context(), sc.TaskType, sc.Payload, 5)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"task_id": taskID})
}
