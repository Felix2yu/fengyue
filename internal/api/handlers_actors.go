package api

import (
	"net/http"

	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/store"
)

func (s *Server) handleListActors(w http.ResponseWriter, r *http.Request) {
	offset, limit := pageQuery(r)
	q := r.URL.Query()
	items, total, err := s.store.ListActors(r.Context(), store.ActorFilter{
		Search: q.Get("search"), Tag: q.Get("tag"),
		Offset: offset, Limit: limit, Sort: q.Get("sort_by"), Order: q.Get("order"),
	})
	if err != nil {
		s.internalError(w, "handleListActors", err)
		return
	}
	for i := range items {
		items[i].Raw, items[i].FieldSources = nil, nil
	}
	writeJSON(w, http.StatusOK, model.Page[model.Actor]{Items: items, Total: total, Offset: offset, Limit: limit})
}

func (s *Server) handleGetActor(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	a, err := s.store.GetActor(r.Context(), id)
	if err != nil || a == nil {
		writeError(w, http.StatusNotFound, "演员不存在")
		return
	}
	works, total, err := s.store.ActorWorks(r.Context(), id, intQuery(r, "work_limit"))
	if err != nil {
		s.internalError(w, "handleGetActor", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"item": a, "works": works, "work_total": total})
}

func (s *Server) handleCreateActor(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name      string   `json:"name"`
		Aliases   []string `json:"aliases"`
		PosterURL string   `json:"poster_url"`
		Bio       string   `json:"bio"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name 必填")
		return
	}
	existing, err := s.store.FindActor(r.Context(), req.Name)
	if err != nil {
		s.internalError(w, "handleCreateActor", err)
		return
	}
	if existing != nil {
		writeError(w, http.StatusConflict, "演员已存在")
		return
	}
	a := &model.Actor{
		Name: req.Name, Aliases: req.Aliases, PosterURL: req.PosterURL, Bio: req.Bio,
		Raw: model.RawMap{}, FieldSources: model.StringMap{}, LockedFields: model.StringList{},
	}
	if err := s.store.UpsertActor(r.Context(), a, nil, nil); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

func (s *Server) handlePatchActor(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	a, err := s.store.GetActor(r.Context(), id)
	if err != nil || a == nil {
		writeError(w, http.StatusNotFound, "演员不存在")
		return
	}
	var fields map[string]any
	if err := decodeJSON(r, &fields); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.PatchActor(r.Context(), a, fields); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) handleDeleteActor(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.DeleteActor(r.Context(), id); err != nil {
		s.internalError(w, "handleDeleteActor", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMergeActors(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TargetID int64 `json:"target_id"`
		SourceID int64 `json:"source_id"`
	}
	if err := decodeJSON(r, &req); err != nil || req.TargetID == 0 || req.SourceID == 0 {
		writeError(w, http.StatusBadRequest, "target_id 与 source_id 必填")
		return
	}
	if err := s.store.MergeActor(r.Context(), req.TargetID, req.SourceID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleActorTag(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req struct {
		Tag    string `json:"tag"`
		Action string `json:"action"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Tag == "" {
		writeError(w, http.StatusBadRequest, "tag 必填")
		return
	}
	if req.Action != "attach" && req.Action != "detach" {
		writeError(w, http.StatusBadRequest, "action 必须为 attach 或 detach")
		return
	}
	if err := s.store.SetActorTag(r.Context(), id, req.Tag, req.Action == "attach"); err != nil {
		s.internalError(w, "handleActorTag", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleActorAlias(w http.ResponseWriter, r *http.Request) {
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
	if err := s.store.SetActorAlias(r.Context(), id, req.Alias, req.Action == "attach"); err != nil {
		s.internalError(w, "handleActorAlias", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleScrapeActor(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	a, err := s.store.GetActor(r.Context(), id)
	if err != nil || a == nil {
		writeError(w, http.StatusNotFound, "演员不存在")
		return
	}
	taskID, err := s.enqueue(r.Context(), "actor_scrape", map[string]any{"actor_id": id}, 5)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"task_id": taskID})
}

func (s *Server) handleBatchScrapeActors(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []int64 `json:"ids"`
	}
	if err := decodeJSON(r, &req); err != nil || len(req.IDs) == 0 {
		writeError(w, http.StatusBadRequest, "ids 必填")
		return
	}
	if batchTooLarge(w, len(req.IDs)) {
		return
	}
	ids := []int64{}
	missing := []int64{}
	for _, id := range req.IDs {
		a, err := s.store.GetActor(r.Context(), id)
		if err != nil || a == nil {
			missing = append(missing, id)
			continue
		}
		taskID, err := s.enqueue(r.Context(), "actor_scrape", map[string]any{"actor_id": id}, 5)
		if err != nil {
			missing = append(missing, id)
			continue
		}
		ids = append(ids, taskID)
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"task_ids": ids, "missing": missing})
}

func (s *Server) handleListActorNames(w http.ResponseWriter, r *http.Request) {
	names, err := s.store.ListActorNames(r.Context())
	if err != nil {
		s.internalError(w, "handleListActorNames", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": names})
}
