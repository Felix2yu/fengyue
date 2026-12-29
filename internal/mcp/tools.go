package mcp

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/Felix2yu/fengyue/internal/apperr"
	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/store"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

func (d *Deps) registerTools(s *sdkmcp.Server) {
	sdkmcp.AddTool(s, &sdkmcp.Tool{
		Name: "metadata_list",
		Description: "分页浏览与筛选番号条目。可按关键词、番号、片区、演员、标签、厂牌、系列、导演、片库、收藏筛选；" +
			"列表项不含 raw 与字段来源，详情用 metadata_get",
		Annotations: &sdkmcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in metadataListIn) (*sdkmcp.CallToolResult, Result, error) {
		return d.metadataList(ctx, in)
	})

	sdkmcp.AddTool(s, &sdkmcp.Tool{
		Name:        "metadata_search",
		Description: "按关键词快速搜索番号条目（匹配番号/标题/演员等），返回总数与条目列表",
		Annotations: &sdkmcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in struct {
		Query string `json:"query" jsonschema:"搜索关键词（番号、标题或演员名）"`
		Limit int    `json:"limit,omitempty" jsonschema:"返回条数，默认 20，上限 100"`
	}) (*sdkmcp.CallToolResult, Result, error) {
		limit := clampLimit(in.Limit, 20, 100)
		items, total, err := d.Store.ListMetadata(ctx, store.MetadataFilter{Search: strings.TrimSpace(in.Query), Limit: limit})
		if err != nil {
			return d.result(nil, err)
		}
		stripListFields(items)
		return d.result(map[string]any{"total": total, "count": len(items), "items": items}, nil)
	})

	sdkmcp.AddTool(s, &sdkmcp.Tool{
		Name:        "metadata_get",
		Description: "读取条目详情：字段、来源快照（raw）、字段锁定、收藏状态与评论",
		Annotations: &sdkmcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in struct {
		ID int64 `json:"id" jsonschema:"条目 ID"`
	}) (*sdkmcp.CallToolResult, Result, error) {
		m, err := d.Store.GetMetadata(ctx, in.ID)
		if err != nil {
			return d.result(nil, err)
		}
		if m == nil {
			return d.result(nil, apperr.Errorf("条目不存在"))
		}
		fav, err := d.Store.IsFavorite(ctx, in.ID)
		if err != nil {
			return d.result(nil, err)
		}
		comments, err := d.Store.Comments(ctx, in.ID)
		if err != nil {
			return d.result(nil, err)
		}
		return d.result(map[string]any{
			"item": m, "favorite": fav, "comments": comments,
		}, nil)
	})

	sdkmcp.AddTool(s, &sdkmcp.Tool{
		Name:        "metadata_scrape",
		Description: "把条目加入重新刮削队列。国产条目（region=cn）没有外部来源会被跳过并单独列出；单次最多 500 条",
		Annotations: &sdkmcp.ToolAnnotations{DestructiveHint: boolPtr(false)},
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in metadataScrapeIn) (*sdkmcp.CallToolResult, Result, error) {
		if len(in.IDs) == 0 {
			return d.result(nil, apperr.Errorf("ids 必填"))
		}
		if len(in.IDs) > maxBatch {
			return d.result(nil, apperr.Errorf("单次最多 %d 条", maxBatch))
		}
		taskIDs, missing, skipped := []int64{}, []int64{}, []int64{}
		for _, id := range in.IDs {
			m, err := d.Store.GetMetadata(ctx, id)
			if err != nil || m == nil {
				missing = append(missing, id)
				continue
			}
			if m.Region == model.RegionCN {
				skipped = append(skipped, id)
				continue
			}
			payload := map[string]any{
				"number": m.Number, "title_key": m.TitleKey, "region": m.Region, "content_type": m.ContentType,
			}
			if in.UseCache != nil {
				payload["use_cache"] = *in.UseCache
			}
			taskID, err := d.enqueue(ctx, "rescrape", payload, 5)
			if err != nil {
				return d.result(nil, err)
			}
			taskIDs = append(taskIDs, taskID)
		}
		return d.result(map[string]any{
			"task_ids": taskIDs, "missing": missing, "skipped": skipped,
		}, nil)
	})

	sdkmcp.AddTool(s, &sdkmcp.Tool{
		Name: "metadata_update",
		Description: "手动修改条目字段（整体替换传入的字段并自动锁定，避免后续刮削覆盖）；" +
			"可选字段：title、release_date、studio、publisher、series、director、actors、tags、plot、poster_url、thumb_url、fanart、score。未传的字段保持不变",
		Annotations: &sdkmcp.ToolAnnotations{DestructiveHint: boolPtr(false)},
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in metadataUpdateIn) (*sdkmcp.CallToolResult, Result, error) {
		m, err := d.Store.GetMetadata(ctx, in.ID)
		if err != nil {
			return d.result(nil, err)
		}
		if m == nil {
			return d.result(nil, apperr.Errorf("条目不存在"))
		}
		fields := map[string]any{}
		if in.Title != nil {
			fields[model.FieldTitle] = *in.Title
		}
		if in.ReleaseDate != nil {
			fields[model.FieldReleaseDate] = *in.ReleaseDate
		}
		if in.Studio != nil {
			fields[model.FieldStudio] = *in.Studio
		}
		if in.Publisher != nil {
			fields[model.FieldPublisher] = *in.Publisher
		}
		if in.Series != nil {
			fields[model.FieldSeries] = *in.Series
		}
		if in.Director != nil {
			fields[model.FieldDirector] = *in.Director
		}
		if in.Actors != nil {
			fields[model.FieldActors] = model.StringList(*in.Actors)
		}
		if in.Tags != nil {
			fields[model.FieldTags] = model.StringList(*in.Tags)
		}
		if in.Plot != nil {
			fields[model.FieldPlot] = *in.Plot
		}
		if in.PosterURL != nil {
			fields[model.FieldPoster] = *in.PosterURL
		}
		if in.ThumbURL != nil {
			fields[model.FieldThumb] = *in.ThumbURL
		}
		if in.Fanart != nil {
			fields[model.FieldFanart] = model.StringList(*in.Fanart)
		}
		if in.Score != nil {
			fields[model.FieldScore] = *in.Score
		}
		if len(fields) == 0 {
			return d.result(nil, apperr.Errorf("没有要修改的字段"))
		}
		changed := m.ApplyFields(fields, nil, true)
		if len(changed) == 0 {
			return d.result(nil, apperr.Errorf("字段值无效"))
		}
		if m.FieldSources == nil {
			m.FieldSources = model.StringMap{}
		}
		for _, field := range changed {
			m.FieldSources[field] = "manual"
		}
		if err := d.Store.UpdateMetadata(ctx, m); err != nil {
			return d.result(nil, err)
		}
		return d.result(map[string]any{"changed": changed, "item": m}, nil)
	})

	sdkmcp.AddTool(s, &sdkmcp.Tool{
		Name:        "metadata_adopt_source",
		Description: "采用某个来源快照里的字段值并锁定该字段。默认只预览当前值与来源值；必须显式传 confirm=true 才写入",
		Annotations: &sdkmcp.ToolAnnotations{DestructiveHint: boolPtr(true)},
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in metadataAdoptIn) (*sdkmcp.CallToolResult, Result, error) {
		allowed := false
		for _, field := range model.EditableFields {
			if field == in.Field {
				allowed = true
				break
			}
		}
		if !allowed {
			return d.result(nil, apperr.Errorf("不支持按来源采用的字段: %s", in.Field))
		}
		m, err := d.Store.GetMetadata(ctx, in.ID)
		if err != nil {
			return d.result(nil, err)
		}
		if m == nil {
			return d.result(nil, apperr.Errorf("条目不存在"))
		}
		siteData, ok := m.Raw[in.Site]
		if !ok {
			return d.result(nil, apperr.Errorf("该条目没有此来源的快照: %s", in.Site))
		}
		value, ok := siteData[in.Field]
		if !ok || model.Empty(value) {
			return d.result(nil, apperr.Errorf("该来源没有这个字段的值"))
		}
		if !in.Confirm {
			return d.result(map[string]any{
				"dryRun":  true,
				"field":   in.Field,
				"site":    in.Site,
				"current": fieldValue(m, in.Field),
				"next":    value,
				"message": "确认后带 confirm=true 重新调用；写入会同时锁定该字段，后续刮削不再覆盖",
			}, nil)
		}
		changed := m.ApplyFields(map[string]any{in.Field: value}, model.StringMap{in.Field: in.Site}, true)
		if len(changed) == 0 {
			return d.result(nil, apperr.Errorf("字段值无效"))
		}
		if err := d.Store.UpdateMetadata(ctx, m); err != nil {
			return d.result(nil, err)
		}
		return d.result(map[string]any{"item": m, "field": in.Field, "site": in.Site}, nil)
	})

	sdkmcp.AddTool(s, &sdkmcp.Tool{
		Name:        "metadata_set_locks",
		Description: "整体替换条目的锁定字段集合（传空数组即全部解锁）。锁定字段不会被后续自动刮削覆盖",
		Annotations: &sdkmcp.ToolAnnotations{DestructiveHint: boolPtr(false)},
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in struct {
		ID     int64    `json:"id" jsonschema:"条目 ID"`
		Fields []string `json:"fields" jsonschema:"要锁定的字段名列表；空数组表示解锁全部"`
	}) (*sdkmcp.CallToolResult, Result, error) {
		m, err := d.Store.GetMetadata(ctx, in.ID)
		if err != nil {
			return d.result(nil, err)
		}
		if m == nil {
			return d.result(nil, apperr.Errorf("条目不存在"))
		}
		for _, f := range in.Fields {
			valid := false
			for _, field := range model.EditableFields {
				if field == f {
					valid = true
					break
				}
			}
			if !valid {
				return d.result(nil, apperr.Errorf("不支持的锁定字段: %s", f))
			}
		}
		m.SetLocks(in.Fields)
		if err := d.Store.UpdateMetadata(ctx, m); err != nil {
			return d.result(nil, err)
		}
		return d.result(m, nil)
	})

	sdkmcp.AddTool(s, &sdkmcp.Tool{
		Name:        "tags_list",
		Description: "列出标签规范词（含别名与挂载条目数），可按状态、作用域与关键词筛选",
		Annotations: &sdkmcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in struct {
		Status string `json:"status,omitempty" jsonschema:"状态：pending|active|hidden"`
		Scope  string `json:"scope,omitempty" jsonschema:"作用域（如 general）"`
		Query  string `json:"query,omitempty" jsonschema:"关键词"`
		Limit  int    `json:"limit,omitempty" jsonschema:"返回条数，默认 50，上限 500"`
		Offset int    `json:"offset,omitempty" jsonschema:"偏移量"`
	}) (*sdkmcp.CallToolResult, Result, error) {
		limit := clampLimit(in.Limit, 50, 500)
		offset := max(in.Offset, 0)
		items, total, err := d.Store.ListTags(ctx, store.TagFilter{
			Status: strings.TrimSpace(in.Status), Scope: strings.TrimSpace(in.Scope),
			Search: strings.TrimSpace(in.Query), Limit: limit, Offset: offset,
		})
		if err != nil {
			return d.result(nil, err)
		}
		return d.result(model.Page[model.Tag]{Items: items, Total: total, Offset: offset, Limit: limit}, nil)
	})

	sdkmcp.AddTool(s, &sdkmcp.Tool{
		Name: "tag_merge",
		Description: "把源标签合并进目标标签（条目关联与别名迁到目标）。合并不可撤销：" +
			"默认只返回预览，必须显式传 confirm=true 才执行",
		Annotations: &sdkmcp.ToolAnnotations{DestructiveHint: boolPtr(true)},
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in struct {
		SourceID int64 `json:"source_id" jsonschema:"被合并的源标签 ID"`
		TargetID int64 `json:"target_id" jsonschema:"保留的目标标签 ID"`
		Confirm  bool  `json:"confirm,omitempty" jsonschema:"确认执行合并；缺省只预览"`
	}) (*sdkmcp.CallToolResult, Result, error) {
		src, err := d.Store.GetTag(ctx, in.SourceID)
		if err != nil {
			return d.result(nil, err)
		}
		if src == nil {
			return d.result(nil, apperr.Errorf("源标签不存在"))
		}
		dst, err := d.Store.GetTag(ctx, in.TargetID)
		if err != nil {
			return d.result(nil, err)
		}
		if dst == nil {
			return d.result(nil, apperr.Errorf("目标标签不存在"))
		}
		if in.SourceID == in.TargetID {
			return d.result(nil, apperr.Errorf("源标签与目标标签不能相同"))
		}
		if !in.Confirm {
			return d.result(map[string]any{
				"dryRun":  true,
				"source":  src,
				"target":  dst,
				"message": "合并不可撤销：源标签的条目关联与别名会迁入目标标签；确认后带 confirm=true 重新调用",
			}, nil)
		}
		if err := d.Store.MergeTags(ctx, in.SourceID, in.TargetID); err != nil {
			return d.result(nil, err)
		}
		target, err := d.Store.GetTag(ctx, in.TargetID)
		return d.result(target, err)
	})

	sdkmcp.AddTool(s, &sdkmcp.Tool{
		Name:        "actors_list",
		Description: "列出演员（含别名、标签、出演数），可按关键词与标签筛选",
		Annotations: &sdkmcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in struct {
		Query  string `json:"query,omitempty" jsonschema:"搜索关键词"`
		Tag    string `json:"tag,omitempty" jsonschema:"标签过滤"`
		SortBy string `json:"sort_by,omitempty" jsonschema:"排序字段"`
		Order  string `json:"order,omitempty" jsonschema:"排序方向：asc|desc"`
		Limit  int    `json:"limit,omitempty" jsonschema:"返回条数，默认 24，上限 100"`
		Offset int    `json:"offset,omitempty" jsonschema:"偏移量"`
	}) (*sdkmcp.CallToolResult, Result, error) {
		limit := clampLimit(in.Limit, 24, 100)
		offset := max(in.Offset, 0)
		items, total, err := d.Store.ListActors(ctx, store.ActorFilter{
			Search: strings.TrimSpace(in.Query), Tag: strings.TrimSpace(in.Tag),
			Sort: strings.TrimSpace(in.SortBy), Order: strings.TrimSpace(in.Order),
			Offset: offset, Limit: limit,
		})
		if err != nil {
			return d.result(nil, err)
		}
		for i := range items {
			items[i].Raw, items[i].FieldSources = nil, nil
		}
		return d.result(model.Page[model.Actor]{Items: items, Total: total, Offset: offset, Limit: limit}, nil)
	})

	sdkmcp.AddTool(s, &sdkmcp.Tool{
		Name:        "actor_scrape",
		Description: "把演员加入刮削队列，批量最多 500 个",
		Annotations: &sdkmcp.ToolAnnotations{DestructiveHint: boolPtr(false)},
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in struct {
		IDs []int64 `json:"ids" jsonschema:"演员 ID 列表"`
	}) (*sdkmcp.CallToolResult, Result, error) {
		if len(in.IDs) == 0 {
			return d.result(nil, apperr.Errorf("ids 必填"))
		}
		if len(in.IDs) > maxBatch {
			return d.result(nil, apperr.Errorf("单次最多 %d 个", maxBatch))
		}
		taskIDs, missing := []int64{}, []int64{}
		for _, id := range in.IDs {
			a, err := d.Store.GetActor(ctx, id)
			if err != nil || a == nil {
				missing = append(missing, id)
				continue
			}
			taskID, err := d.enqueue(ctx, "actor_scrape", map[string]any{"actor_id": id}, 5)
			if err != nil {
				missing = append(missing, id)
				continue
			}
			taskIDs = append(taskIDs, taskID)
		}
		return d.result(map[string]any{"task_ids": taskIDs, "missing": missing}, nil)
	})

	sdkmcp.AddTool(s, &sdkmcp.Tool{
		Name:        "libraries_list",
		Description: "列出媒体库（名称、根目录、目标目录、片区、自动化模式等）",
		Annotations: &sdkmcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, _ struct{}) (*sdkmcp.CallToolResult, Result, error) {
		items, err := d.Store.ListLibraries(ctx)
		if err != nil {
			return d.result(nil, err)
		}
		return d.result(map[string]any{"items": items, "total": len(items)}, nil)
	})

	sdkmcp.AddTool(s, &sdkmcp.Tool{
		Name:        "library_scan",
		Description: "把媒体库加入扫描队列（重新扫描磁盘并回收已消失文件的索引），返回任务 ID",
		Annotations: &sdkmcp.ToolAnnotations{DestructiveHint: boolPtr(false)},
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in struct {
		ID int64 `json:"id" jsonschema:"媒体库 ID"`
	}) (*sdkmcp.CallToolResult, Result, error) {
		lib, err := d.Store.GetLibrary(ctx, in.ID)
		if err != nil {
			return d.result(nil, err)
		}
		if lib == nil {
			return d.result(nil, apperr.Errorf("媒体库不存在"))
		}
		_ = d.Store.MarkLibraryActivity(ctx, in.ID)
		taskID, err := d.enqueue(ctx, "scan_library", map[string]any{"library_id": in.ID}, 5)
		if err != nil {
			return d.result(nil, err)
		}
		return d.result(map[string]any{"task_id": taskID}, nil)
	})

	sdkmcp.AddTool(s, &sdkmcp.Tool{
		Name:        "library_organize",
		Description: "把媒体库里尚未整理的媒体文件按模板加入整理队列（已有同参数任务则跳过），返回入队与跳过数量",
		Annotations: &sdkmcp.ToolAnnotations{DestructiveHint: boolPtr(false)},
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in struct {
		ID int64 `json:"id" jsonschema:"媒体库 ID"`
	}) (*sdkmcp.CallToolResult, Result, error) {
		lib, err := d.Store.GetLibrary(ctx, in.ID)
		if err != nil {
			return d.result(nil, err)
		}
		if lib == nil {
			return d.result(nil, apperr.Errorf("媒体库不存在"))
		}
		rows, err := d.Store.ListMediaPathRows(ctx, in.ID)
		if err != nil {
			return d.result(nil, err)
		}
		queued, skipped := 0, 0
		for _, row := range rows {
			payload := map[string]any{"media_file_id": row.ID}
			b, err := json.Marshal(payload)
			if err != nil {
				skipped++
				continue
			}
			active, err := d.Store.HasActiveTaskWithPayload(ctx, "organize", string(b))
			if err != nil || active {
				skipped++
				continue
			}
			if _, err := d.enqueue(ctx, "organize", payload, 5); err != nil {
				skipped++
				continue
			}
			queued++
		}
		return d.result(map[string]any{"queued": queued, "skipped": skipped}, nil)
	})

	sdkmcp.AddTool(s, &sdkmcp.Tool{
		Name:        "tasks_list",
		Description: "按状态与类型查询任务队列，并返回各状态计数",
		Annotations: &sdkmcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in struct {
		Status string `json:"status,omitempty" jsonschema:"任务状态：pending|running|done|failed|partial|canceled"`
		Type   string `json:"type,omitempty" jsonschema:"任务类型：scan_library|scrape|rescrape|organize|actor_scrape|feed_fetch|cleanup"`
		Limit  int    `json:"limit,omitempty" jsonschema:"返回条数，默认 50，上限 500"`
		Offset int    `json:"offset,omitempty" jsonschema:"偏移量"`
	}) (*sdkmcp.CallToolResult, Result, error) {
		limit := clampLimit(in.Limit, 50, 500)
		offset := max(in.Offset, 0)
		items, total, err := d.Store.ListTasks(ctx, store.TaskFilter{
			Status: strings.TrimSpace(in.Status), Type: strings.TrimSpace(in.Type),
			Offset: offset, Limit: limit,
		})
		if err != nil {
			return d.result(nil, err)
		}
		for i := range items {
			items[i].Result = nil
		}
		counts, err := d.Store.TaskStatusCounts(ctx)
		if err != nil {
			return d.result(nil, err)
		}
		return d.result(map[string]any{
			"items": items, "total": total, "offset": offset, "limit": limit, "counts": counts,
		}, nil)
	})

	sdkmcp.AddTool(s, &sdkmcp.Tool{
		Name:        "task_logs",
		Description: "读取单个任务的叙事日志（按时间顺序）",
		Annotations: &sdkmcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in struct {
		ID    int64 `json:"id" jsonschema:"任务 ID"`
		Limit int   `json:"limit,omitempty" jsonschema:"最多返回条数，默认 100"`
	}) (*sdkmcp.CallToolResult, Result, error) {
		limit := in.Limit
		if limit <= 0 {
			limit = 100
		}
		logs, err := d.Store.ListTaskLogs(ctx, in.ID, limit)
		if err != nil {
			return d.result(nil, err)
		}
		return d.result(map[string]any{"items": logs}, nil)
	})

	sdkmcp.AddTool(s, &sdkmcp.Tool{
		Name: "tasks_batch",
		Description: "批量操作任务：cancel 只对排队中生效；retry 只对已结束任务重排；delete 只对已结束生效且必须先传 confirm=true，" +
			"否则只返回将被删除的任务预览",
		Annotations: &sdkmcp.ToolAnnotations{DestructiveHint: boolPtr(true)},
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in struct {
		TaskIDs []int64 `json:"task_ids" jsonschema:"任务 ID 列表"`
		Action  string  `json:"action" jsonschema:"cancel|retry|delete"`
		Confirm bool    `json:"confirm,omitempty" jsonschema:"delete 必须显式传 true 才执行"`
	}) (*sdkmcp.CallToolResult, Result, error) {
		if len(in.TaskIDs) == 0 {
			return d.result(nil, apperr.Errorf("task_ids 必填"))
		}
		if len(in.TaskIDs) > maxBatch {
			return d.result(nil, apperr.Errorf("单次最多 %d 条", maxBatch))
		}
		switch in.Action {
		case "cancel":
			affected, err := d.Store.CancelTasks(ctx, in.TaskIDs)
			if err != nil {
				return d.result(nil, err)
			}
			return d.result(map[string]any{"affected": affected, "skipped": len(in.TaskIDs) - affected}, nil)
		case "retry":
			newIDs := []int64{}
			failed := []map[string]any{}
			for _, id := range in.TaskIDs {
				newID, e := d.Store.RetryTask(ctx, id)
				if e != nil {
					failed = append(failed, map[string]any{"id": id, "reason": e.Error()})
					continue
				}
				newIDs = append(newIDs, newID)
			}
			return d.result(map[string]any{
				"affected": len(newIDs), "skipped": len(in.TaskIDs) - len(newIDs),
				"task_ids": newIDs, "failed": failed,
			}, nil)
		case "delete":
			if !in.Confirm {
				preview := []map[string]any{}
				for _, id := range in.TaskIDs {
					t, err := d.Store.GetTask(ctx, id)
					if err != nil || t == nil {
						continue
					}
					preview = append(preview, map[string]any{
						"id": t.ID, "type": t.Type, "status": t.Status, "error": t.Error,
					})
				}
				return d.result(map[string]any{
					"dryRun": true, "action": "delete", "preview": preview,
					"message": "确认后带 confirm=true 重新调用",
				}, nil)
			}
			affected, err := d.Store.DeleteTasks(ctx, in.TaskIDs)
			if err != nil {
				return d.result(nil, err)
			}
			return d.result(map[string]any{"affected": affected, "skipped": len(in.TaskIDs) - affected}, nil)
		default:
			return d.result(nil, apperr.Errorf("未知 action: %s", in.Action))
		}
	})

	sdkmcp.AddTool(s, &sdkmcp.Tool{
		Name:        "feeds_list",
		Description: "列出 RSS/Atom 订阅（名称、地址、间隔、是否自动刮削、上次拉取信息）",
		Annotations: &sdkmcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, _ struct{}) (*sdkmcp.CallToolResult, Result, error) {
		items, err := d.Store.ListFeeds(ctx)
		if err != nil {
			return d.result(nil, err)
		}
		return d.result(map[string]any{"items": items, "total": len(items)}, nil)
	})

	sdkmcp.AddTool(s, &sdkmcp.Tool{
		Name:        "feed_fetch",
		Description: "立即把某个订阅加入拉取队列，返回任务 ID",
		Annotations: &sdkmcp.ToolAnnotations{DestructiveHint: boolPtr(false)},
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in struct {
		ID int64 `json:"id" jsonschema:"订阅 ID"`
	}) (*sdkmcp.CallToolResult, Result, error) {
		feed, err := d.Store.GetFeed(ctx, in.ID)
		if err != nil {
			return d.result(nil, err)
		}
		if feed == nil {
			return d.result(nil, apperr.Errorf("订阅不存在"))
		}
		taskID, err := d.enqueue(ctx, "feed_fetch", map[string]any{"feed_id": in.ID}, 5)
		if err != nil {
			return d.result(nil, err)
		}
		return d.result(map[string]any{"task_id": taskID}, nil)
	})

	sdkmcp.AddTool(s, &sdkmcp.Tool{
		Name:        "stats_get",
		Description: "全局计数：片库条目、收藏、媒体文件、媒体库、订阅、排程与各状态任务数",
		Annotations: &sdkmcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, _ struct{}) (*sdkmcp.CallToolResult, Result, error) {
		st, err := d.Store.GetStats(ctx)
		return d.result(st, err)
	})
}

func (d *Deps) metadataList(ctx context.Context, in metadataListIn) (*sdkmcp.CallToolResult, Result, error) {
	limit := clampLimit(in.Limit, 24, 100)
	offset := max(in.Offset, 0)
	items, total, err := d.Store.ListMetadata(ctx, store.MetadataFilter{
		Search:      strings.TrimSpace(in.Search),
		Number:      strings.TrimSpace(in.Number),
		Region:      strings.TrimSpace(in.Region),
		ContentType: strings.TrimSpace(in.ContentType),
		Actor:       strings.TrimSpace(in.Actor),
		Tag:         strings.TrimSpace(in.Tag),
		TagID:       derefInt64(in.TagID),
		Studio:      strings.TrimSpace(in.Studio),
		Publisher:   strings.TrimSpace(in.Publisher),
		Series:      strings.TrimSpace(in.Series),
		Director:    strings.TrimSpace(in.Director),
		LibraryID:   derefInt64(in.LibraryID),
		Favorite:    in.Favorite,
		Offset:      offset,
		Limit:       limit,
		Sort:        strings.TrimSpace(in.SortBy),
		Order:       strings.TrimSpace(in.Order),
	})
	if err != nil {
		return d.result(nil, err)
	}
	stripListFields(items)
	return d.result(model.Page[model.Metadata]{Items: items, Total: total, Offset: offset, Limit: limit}, nil)
}

func fieldValue(m *model.Metadata, field string) any {
	switch field {
	case model.FieldTitle:
		return m.Title
	case model.FieldReleaseDate:
		return m.ReleaseDate
	case model.FieldStudio:
		return m.Studio
	case model.FieldPublisher:
		return m.Publisher
	case model.FieldSeries:
		return m.Series
	case model.FieldDirector:
		return m.Director
	case model.FieldActors:
		return m.Actors
	case model.FieldTags:
		return m.Tags
	case model.FieldPlot:
		return m.Plot
	case model.FieldPoster:
		return m.PosterURL
	case model.FieldThumb:
		return m.ThumbURL
	case model.FieldFanart:
		return m.Fanart
	case model.FieldScore:
		return m.Scores["primary"]
	}
	return nil
}

func clampLimit(v, def, maxV int) int {
	if v <= 0 {
		return def
	}
	if v > maxV {
		return maxV
	}
	return v
}

func derefInt64(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

type metadataListIn struct {
	Search      string `json:"search,omitempty" jsonschema:"关键词（匹配番号/标题/演员等）"`
	Number      string `json:"number,omitempty" jsonschema:"番号"`
	Region      string `json:"region,omitempty" jsonschema:"片区：jp|cn|us 等"`
	ContentType string `json:"content_type,omitempty" jsonschema:"内容类型"`
	Actor       string `json:"actor,omitempty" jsonschema:"演员名"`
	Tag         string `json:"tag,omitempty" jsonschema:"标签名"`
	TagID       *int64 `json:"tag_id,omitempty" jsonschema:"规范标签 ID"`
	Studio      string `json:"studio,omitempty" jsonschema:"厂牌"`
	Publisher   string `json:"publisher,omitempty" jsonschema:"发行商"`
	Series      string `json:"series,omitempty" jsonschema:"系列"`
	Director    string `json:"director,omitempty" jsonschema:"导演"`
	LibraryID   *int64 `json:"library_id,omitempty" jsonschema:"媒体库 ID"`
	Favorite    *bool  `json:"favorite,omitempty" jsonschema:"仅看收藏"`
	SortBy      string `json:"sort_by,omitempty" jsonschema:"排序字段"`
	Order       string `json:"order,omitempty" jsonschema:"排序方向：asc|desc"`
	Offset      int    `json:"offset,omitempty" jsonschema:"偏移量"`
	Limit       int    `json:"limit,omitempty" jsonschema:"返回条数，默认 24，上限 100"`
}

type metadataScrapeIn struct {
	IDs      []int64 `json:"ids" jsonschema:"条目 ID 列表"`
	UseCache *bool   `json:"use_cache,omitempty" jsonschema:"是否复用刮削缓存"`
}

type metadataUpdateIn struct {
	ID          int64     `json:"id" jsonschema:"条目 ID"`
	Title       *string   `json:"title,omitempty" jsonschema:"标题"`
	ReleaseDate *string   `json:"release_date,omitempty" jsonschema:"发行日期 YYYY-MM-DD"`
	Studio      *string   `json:"studio,omitempty" jsonschema:"厂牌"`
	Publisher   *string   `json:"publisher,omitempty" jsonschema:"发行商"`
	Series      *string   `json:"series,omitempty" jsonschema:"系列"`
	Director    *string   `json:"director,omitempty" jsonschema:"导演"`
	Actors      *[]string `json:"actors,omitempty" jsonschema:"演员列表（整体替换）"`
	Tags        *[]string `json:"tags,omitempty" jsonschema:"标签列表（整体替换）"`
	Plot        *string   `json:"plot,omitempty" jsonschema:"简介"`
	PosterURL   *string   `json:"poster_url,omitempty" jsonschema:"封面图 URL"`
	ThumbURL    *string   `json:"thumb_url,omitempty" jsonschema:"缩略图 URL"`
	Fanart      *[]string `json:"fanart,omitempty" jsonschema:"剧照 URL 列表"`
	Score       *float64  `json:"score,omitempty" jsonschema:"主评分"`
}

type metadataAdoptIn struct {
	ID      int64  `json:"id" jsonschema:"条目 ID"`
	Field   string `json:"field" jsonschema:"字段名（如 title/plot/actors）"`
	Site    string `json:"site" jsonschema:"来源站点 ID（raw 快照的键）"`
	Confirm bool   `json:"confirm,omitempty" jsonschema:"确认写入并锁定字段；缺省只预览"`
}
