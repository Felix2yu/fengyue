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
	cfg, err := s.store.GetSettings(r.Context())
	if err != nil {
		s.internalError(w, "handleListMetadata", err)
		return
	}
	q := r.URL.Query()
	favorite := boolQuery(r, "favorite")
	items, total, err := s.store.ListMetadata(r.Context(), store.MetadataFilter{
		Search: q.Get("search"), Number: q.Get("number"), Region: q.Get("region"),
		ContentType: q.Get("content_type"),
		Actor:       q.Get("actor"), Tag: q.Get("tag"), LibraryID: int64(intQuery(r, "library_id")),
		Studio: q.Get("studio"), Publisher: q.Get("publisher"),
		Series: q.Get("series"), Director: q.Get("director"),
		Favorite: favorite, FavoriteTag: cfg.FeatureTags.Favorite,
		Offset: offset, Limit: limit, Sort: q.Get("sort_by"), Order: q.Get("order"),
	})
	if err != nil {
		s.internalError(w, "handleListMetadata", err)
		return
	}
	// 列表项不返回 raw / field_sources（详情才有）。
	for i := range items {
		items[i].Raw, items[i].FieldSources = nil, nil
	}
	writeJSON(w, http.StatusOK, model.Page[model.Metadata]{Items: items, Total: total, Offset: offset, Limit: limit})
}

func (s *Server) handleListCategories(w http.ResponseWriter, r *http.Request) {
	groups, err := s.store.ListCategories(r.Context())
	if err != nil {
		s.internalError(w, "handleListCategories", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": groups})
}

func (s *Server) handleCreateMetadata(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Number      string `json:"number"`
		Title       string `json:"title"`
		Region      string `json:"region"`
		ContentType string `json:"content_type"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	number := parsing.NormalizeNumber(req.Number)
	region := strings.TrimSpace(req.Region)
	title := strings.TrimSpace(req.Title)
	var titleKey string
	if number == "" {
		// 国产条目没有番号：标题即身份，用标题键去重。
		if region == "" {
			region = model.RegionCN
		}
		if region != model.RegionCN {
			writeError(w, http.StatusBadRequest, "番号无法识别，请检查格式（例如 ABC-123）")
			return
		}
		if title == "" {
			writeError(w, http.StatusBadRequest, "国产条目需要填写标题")
			return
		}
		titleKey = "cn:" + parsing.NormalizeKey(title)
	} else if region == "" {
		// 产地由媒体库决定；手动建档没有库上下文时按日本处理。
		region = model.RegionJP
	}
	var (
		existing *model.Metadata
		err      error
	)
	if number != "" {
		existing, err = s.store.GetMetadataByNumber(r.Context(), number)
	} else {
		existing, err = s.store.GetMetadataByTitleKey(r.Context(), titleKey)
	}
	if err != nil {
		s.internalError(w, "handleCreateMetadata", err)
		return
	}
	if existing != nil {
		// 创建语义下的重复不是成功：409 + 已存在 id，方便客户端转为打开既有条目。
		detail := "番号已存在"
		if number == "" {
			detail = "标题已存在"
		}
		writeJSON(w, http.StatusConflict, map[string]any{
			"detail": detail, "created": false, "id": existing.ID,
		})
		return
	}
	if req.ContentType == "" || req.ContentType == "unknown" {
		req.ContentType = parsing.DetectContentType(number, "")
	}
	if req.ContentType == "unknown" && region != model.RegionJP {
		req.ContentType = "uncensored"
	}
	m := &model.Metadata{
		Number: number, TitleKey: titleKey, Region: region,
		ContentType: req.ContentType, Title: title,
	}
	id, err := s.store.UpsertMetadata(r.Context(), m)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	m.ID = id
	writeJSON(w, http.StatusCreated, m)
}

// handleImportMetadata 批量建档：多行文本或数组输入，逐行回执。
// 没有它，一次补 30 个番号就得点 30 次单条刮削，且用户看不到入库结果。
func (s *Server) handleImportMetadata(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text        string   `json:"text"`
		Numbers     []string `json:"numbers"`
		Scrape      *bool    `json:"scrape"`
		ContentType string   `json:"content_type"`
		Region      string   `json:"region"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	lines := append([]string{}, req.Numbers...)
	if strings.TrimSpace(req.Text) != "" {
		for _, line := range strings.Split(req.Text, "\n") {
			lines = append(lines, line)
		}
	}
	if batchTooLarge(w, len(lines)) {
		return
	}
	scrape := true
	if req.Scrape != nil {
		scrape = *req.Scrape
	}
	created := []map[string]any{}
	existed := []map[string]any{}
	invalid := []map[string]any{}
	queued := 0
	seen := map[string]bool{}
	// 上限保护：单次导入不超过 500 行，超出部分明确回报而不是静默丢弃。
	const maxLines = 500
	processed := 0
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if processed >= maxLines {
			invalid = append(invalid, map[string]any{"line": line, "reason": "超过单次 500 行上限"})
			continue
		}
		number := parsing.NormalizeNumber(line)
		if number == "" {
			invalid = append(invalid, map[string]any{"line": line, "reason": "无法识别番号"})
			continue
		}
		if seen[number] {
			continue
		}
		seen[number] = true
		processed++
		m, err := s.store.GetMetadataByNumber(r.Context(), number)
		if err != nil {
			s.internalError(w, "handleImportMetadata", err)
			return
		}
		if m != nil {
			existed = append(existed, map[string]any{"number": number, "id": m.ID})
			if scrape && len(m.Raw) == 0 {
				if _, err := s.enqueue(r.Context(), "scrape", map[string]any{
					"number": number, "region": m.Region, "content_type": m.ContentType,
				}, 5); err == nil {
					queued++
				} else {
					invalid = append(invalid, map[string]any{"line": line, "reason": "入队刮削失败: " + err.Error()})
				}
			}
			continue
		}
		contentType := req.ContentType
		if contentType == "" || contentType == "unknown" {
			contentType = parsing.DetectContentType(number, "")
		}
		region := strings.TrimSpace(req.Region)
		if region == "" {
			region = model.RegionJP
		}
		if contentType == "unknown" && region != model.RegionJP {
			contentType = "uncensored"
		}
		item := &model.Metadata{Number: number, Region: region, ContentType: contentType}
		id, err := s.store.UpsertMetadata(r.Context(), item)
		if err != nil {
			invalid = append(invalid, map[string]any{"line": line, "reason": err.Error()})
			continue
		}
		created = append(created, map[string]any{"number": number, "id": id})
		if scrape {
			if _, err := s.enqueue(r.Context(), "scrape", map[string]any{
				"number": number, "region": region, "content_type": contentType,
			}, 5); err == nil {
				queued++
			} else {
				invalid = append(invalid, map[string]any{"line": line, "reason": "入队刮削失败: " + err.Error()})
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"created": created, "existed": existed, "invalid": invalid, "queued": queued,
		"total": processed,
	})
}

func (s *Server) handleGetMetadata(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	m, err := s.store.GetMetadata(r.Context(), id)
	if err != nil {
		s.internalError(w, "handleGetMetadata", err)
		return
	}
	if m == nil {
		writeError(w, http.StatusNotFound, "条目不存在")
		return
	}
	comments, err := s.store.Comments(r.Context(), id)
	if err != nil {
		s.internalError(w, "handleGetMetadata", err)
		return
	}
	tags, err := s.store.TagsForMetadata(r.Context(), id)
	if err != nil {
		s.internalError(w, "handleGetMetadata", err)
		return
	}
	files, _, err := s.store.ListMediaFiles(r.Context(), store.MediaFilter{MetadataID: id, Limit: 200})
	if err != nil {
		s.internalError(w, "handleGetMetadata", err)
		return
	}
	cfg, err := s.store.GetSettings(r.Context())
	if err != nil {
		s.internalError(w, "handleGetMetadata", err)
		return
	}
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
	m, err := s.store.GetMetadata(r.Context(), id)
	if err != nil || m == nil {
		writeError(w, http.StatusNotFound, "条目不存在")
		return
	}
	var fields map[string]any
	if err := decodeJSON(r, &fields); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	changed := m.ApplyFields(fields, nil, true)
	if len(changed) > 0 {
		if m.FieldSources == nil {
			m.FieldSources = model.StringMap{}
		}
		for _, field := range changed {
			m.FieldSources[field] = "manual"
		}
	}
	if err := s.store.UpdateMetadata(r.Context(), m); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, m)
}

// handleAdoptSource 把某个来源快照里的字段值写入条目，并锁定该字段。
// 锁定是必要的：否则下次刮削会按全局优先级重新覆盖，用户的选择留不住。
func (s *Server) handleAdoptSource(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req struct {
		Field string `json:"field"`
		Site  string `json:"site"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	allowed := false
	for _, field := range model.EditableFields {
		if field == req.Field {
			allowed = true
			break
		}
	}
	if !allowed {
		writeError(w, http.StatusBadRequest, "不支持按来源采用的字段")
		return
	}
	m, err := s.store.GetMetadata(r.Context(), id)
	if err != nil || m == nil {
		writeError(w, http.StatusNotFound, "条目不存在")
		return
	}
	siteData, ok := m.Raw[req.Site]
	if !ok {
		writeError(w, http.StatusNotFound, "该条目没有此来源的快照")
		return
	}
	value, ok := siteData[req.Field]
	if !ok || model.Empty(value) {
		writeError(w, http.StatusBadRequest, "该来源没有这个字段的值")
		return
	}
	changed := m.ApplyFields(map[string]any{req.Field: value}, model.StringMap{req.Field: req.Site}, true)
	if len(changed) == 0 {
		writeError(w, http.StatusBadRequest, "字段值无效")
		return
	}
	if err := s.store.UpdateMetadata(r.Context(), m); err != nil {
		s.internalError(w, "handleAdoptSource", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"item": m, "field": req.Field, "site": req.Site,
	})
}

func (s *Server) handleDeleteMetadata(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.DeleteMetadata(r.Context(), id); err != nil {
		s.internalError(w, "handleDeleteMetadata", err)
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
	m, err := s.store.GetMetadata(r.Context(), id)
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
	if err := s.store.UpdateMetadata(r.Context(), m); err != nil {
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
	if batchTooLarge(w, len(req.IDs)) {
		return
	}
	taskIDs := []int64{}
	missing := []int64{}
	skipped := []int64{}
	for _, id := range req.IDs {
		m, err := s.store.GetMetadata(r.Context(), id)
		if err != nil || m == nil {
			missing = append(missing, id)
			continue
		}
		// 国产条目没有外部来源，入队只会产生空转任务。
		if m.Region == model.RegionCN {
			skipped = append(skipped, id)
			continue
		}
		payload := map[string]any{
			"number": m.Number, "title_key": m.TitleKey, "region": m.Region, "content_type": m.ContentType,
		}
		if req.UseCache != nil {
			payload["use_cache"] = *req.UseCache
		}
		taskID, err := s.enqueue(r.Context(), "rescrape", payload, 5)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		taskIDs = append(taskIDs, taskID)
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"task_ids": taskIDs, "missing": missing, "skipped": skipped})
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
	cfg, err := s.store.GetSettings(r.Context())
	if err != nil {
		s.internalError(w, "handleMetadataBatch", err)
		return
	}
	if batchTooLarge(w, len(req.IDs)) {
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
		m, err := s.store.GetMetadata(r.Context(), id)
		if err != nil || m == nil {
			missing = append(missing, id)
			continue
		}
		switch req.Action {
		case "favorite", "unfavorite":
			if err := s.store.SetMetadataTag(r.Context(), id, cfg.FeatureTags.Favorite, req.Action == "favorite"); err != nil {
				s.internalError(w, "handleMetadataBatch", err)
				return
			}
			changed++
		case "delete":
			if err := s.store.DeleteMetadata(r.Context(), id); err != nil {
				s.internalError(w, "handleMetadataBatch", err)
				return
			}
			changed++
		default:
			writeError(w, http.StatusBadRequest, "未知 action")
			return
		}
	}
	// 不再恒返回 deleted：收藏操作也返回 deleted 会让调用方误以为删了数据。
	resp := map[string]any{"changed": changed, "missing": missing, "skipped": skipped, "action": req.Action}
	if req.Action == "delete" {
		resp["deleted"] = changed
	}
	writeJSON(w, http.StatusOK, resp)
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
	target, err := s.store.GetMetadata(r.Context(), req.TargetID)
	source, err2 := s.store.GetMetadata(r.Context(), req.SourceID)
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
	if err := s.store.UpdateMetadata(r.Context(), target); err != nil {
		s.internalError(w, "handleMergeMetadata", err)
		return
	}
	if err := s.store.MergeMetadata(r.Context(), req.TargetID, req.SourceID); err != nil {
		s.internalError(w, "handleMergeMetadata", err)
		return
	}
	if req.Rescrape {
		if _, err := s.enqueue(r.Context(), "scrape", map[string]any{
			"number": target.Number, "title_key": target.TitleKey, "region": target.Region,
		}, 5); err != nil {
			s.internalError(w, "handleMergeMetadata", err)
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
	commentID, err := s.store.AddComment(r.Context(), id, req.Body)
	if err != nil {
		s.internalError(w, "handleAddComment", err)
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
	req.Body = strings.TrimSpace(req.Body)
	if req.Body == "" || len([]rune(req.Body)) > 10000 {
		writeError(w, http.StatusBadRequest, "评论正文长度必须在 1-10000 之间")
		return
	}
	if err := s.store.UpdateComment(r.Context(), id, req.Body); err != nil {
		writeError(w, http.StatusNotFound, "评论不存在")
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
	if err := s.store.DeleteComment(r.Context(), id); err != nil {
		s.internalError(w, "handleDeleteComment", err)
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
	if err := s.store.SetMetadataTag(r.Context(), id, strings.TrimSpace(req.Tag), attach); err != nil {
		s.internalError(w, "handleMetadataTag", err)
		return
	}
	tags, err := s.store.TagsForMetadata(r.Context(), id)
	if err != nil {
		s.internalError(w, "handleMetadataTag", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user_tags": tags})
}

func (s *Server) handleListTags(w http.ResponseWriter, r *http.Request) {
	tags, err := s.store.ListUserTags(r.Context())
	if err != nil {
		s.internalError(w, "handleListTags", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": tags})
}
