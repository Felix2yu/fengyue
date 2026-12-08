package api

import (
	"net/http"
	"strings"

	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/parsing"
	"github.com/Felix2yu/fengyue/internal/store"
)

func (s *Server) handleListMetadata(w http.ResponseWriter, r *http.Request) {
	offset, limit := pageQuery(r)
	cfg, err := s.store.GetSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	q := r.URL.Query()
	favorite := boolQuery(r, "favorite")
	items, total, err := s.store.ListMetadata(store.MetadataFilter{
		Search: q.Get("search"), Number: q.Get("number"), ContentType: q.Get("content_type"),
		Actor: q.Get("actor"), Tag: q.Get("tag"), LibraryID: int64(intQuery(r, "library_id")),
		Favorite: favorite, FavoriteTag: cfg.FeatureTags.Favorite,
		Offset: offset, Limit: limit, Sort: q.Get("sort_by"), Order: q.Get("order"),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// 列表项不返回 raw / field_sources（详情才有）。
	for i := range items {
		items[i].Raw, items[i].FieldSources = nil, nil
	}
	writeJSON(w, http.StatusOK, model.Page[model.Metadata]{Items: items, Total: total, Offset: offset, Limit: limit})
}

func (s *Server) handleCreateMetadata(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Number      string `json:"number"`
		ContentType string `json:"content_type"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Number = strings.TrimSpace(req.Number)
	if req.Number == "" {
		writeError(w, http.StatusBadRequest, "number 必填")
		return
	}
	existing, err := s.store.GetMetadataByNumber(req.Number)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if existing != nil {
		writeJSON(w, http.StatusOK, existing)
		return
	}
	if req.ContentType == "" {
		req.ContentType = parsing.DetectContentType(req.Number, "")
	}
	m := &model.Metadata{Number: req.Number, ContentType: req.ContentType}
	id, err := s.store.UpsertMetadata(m)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	m.ID = id
	writeJSON(w, http.StatusCreated, m)
}

func (s *Server) handleGetMetadata(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	m, err := s.store.GetMetadata(id)
	if err != nil || m == nil {
		writeError(w, http.StatusNotFound, "条目不存在")
		return
	}
	comments, _ := s.store.Comments(id)
	tags, _ := s.store.TagsForMetadata(id)
	files, _, _ := s.store.ListMediaFiles(store.MediaFilter{MetadataID: id, Limit: 200})
	cfg, _ := s.store.GetSettings()
	writeJSON(w, http.StatusOK, map[string]any{
		"item": m, "comments": comments, "user_tags": tags, "files": files,
		"favorite_name": cfg.FeatureTags.Favorite,
	})
}

func (s *Server) handlePatchMetadata(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	m, err := s.store.GetMetadata(id)
	if err != nil || m == nil {
		writeError(w, http.StatusNotFound, "条目不存在")
		return
	}
	var fields map[string]any
	if err := decodeJSON(r, &fields); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	m.ApplyFields(fields, nil, true)
	if err := s.store.UpdateMetadata(m); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleDeleteMetadata(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.DeleteMetadata(id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMetadataLocks(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	m, err := s.store.GetMetadata(id)
	if err != nil || m == nil {
		writeError(w, http.StatusNotFound, "条目不存在")
		return
	}
	var req struct {
		Fields []string `json:"fields"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	m.SetLocks(req.Fields)
	if err := s.store.UpdateMetadata(m); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleBatchScrape(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs      []int64 `json:"ids"`
		UseCache *bool   `json:"use_cache"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	taskIDs := []int64{}
	missing := []int64{}
	for _, id := range req.IDs {
		m, err := s.store.GetMetadata(id)
		if err != nil || m == nil {
			missing = append(missing, id)
			continue
		}
		payload := map[string]any{"number": m.Number, "content_type": m.ContentType}
		if req.UseCache != nil {
			payload["use_cache"] = *req.UseCache
		}
		taskID, err := s.enqueue("rescrape", payload, 5)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		taskIDs = append(taskIDs, taskID)
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"task_ids": taskIDs, "missing": missing})
}

func (s *Server) handleMetadataBatch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs    []int64 `json:"ids"`
		Action string  `json:"action"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	cfg, err := s.store.GetSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	changed, missing, skipped := 0, []int64{}, 0
	seen := map[int64]bool{}
	for _, id := range req.IDs {
		if seen[id] {
			skipped++
			continue
		}
		seen[id] = true
		m, err := s.store.GetMetadata(id)
		if err != nil || m == nil {
			missing = append(missing, id)
			continue
		}
		switch req.Action {
		case "favorite", "unfavorite":
			if err := s.store.SetMetadataTag(id, cfg.FeatureTags.Favorite, req.Action == "favorite"); err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			changed++
		case "delete":
			if err := s.store.DeleteMetadata(id); err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			changed++
		default:
			writeError(w, http.StatusBadRequest, "未知 action")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"changed": changed, "missing": missing, "skipped": skipped, "deleted": changed,
	})
}

func (s *Server) handleMergeMetadata(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TargetID int64 `json:"target_id"`
		SourceID int64 `json:"source_id"`
		Rescrape bool  `json:"rescrape"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	target, err := s.store.GetMetadata(req.TargetID)
	source, err2 := s.store.GetMetadata(req.SourceID)
	if err != nil || err2 != nil || target == nil || source == nil || req.TargetID == req.SourceID {
		writeError(w, http.StatusBadRequest, "目标或来源条目不存在")
		return
	}
	// raw 只补目标缺失的站点，不重新聚合。
	if target.Raw == nil {
		target.Raw = model.RawMap{}
	}
	for site, data := range source.Raw {
		if _, ok := target.Raw[site]; !ok {
			target.Raw[site] = data
		}
	}
	if err := s.store.UpdateMetadata(target); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.store.MergeMetadata(req.TargetID, req.SourceID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if req.Rescrape {
		if _, err := s.enqueue("scrape", map[string]any{"number": target.Number}, 5); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, target)
}

func (s *Server) handleAddComment(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req struct {
		Body string `json:"body"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Body = strings.TrimSpace(req.Body)
	if req.Body == "" || len([]rune(req.Body)) > 10000 {
		writeError(w, http.StatusBadRequest, "评论正文长度必须在 1-10000 之间")
		return
	}
	commentID, err := s.store.AddComment(id, req.Body)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": commentID})
}

func (s *Server) handleUpdateComment(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req struct {
		Body string `json:"body"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.UpdateComment(id, strings.TrimSpace(req.Body)); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteComment(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.DeleteComment(id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMetadataTag(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req struct {
		Tag    string `json:"tag"`
		Action string `json:"action"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	attach := req.Action != "detach"
	if err := s.store.SetMetadataTag(id, strings.TrimSpace(req.Tag), attach); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	tags, _ := s.store.TagsForMetadata(id)
	writeJSON(w, http.StatusOK, map[string]any{"user_tags": tags})
}

func (s *Server) handleListTags(w http.ResponseWriter, _ *http.Request) {
	tags, err := s.store.ListUserTags()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": tags})
}
