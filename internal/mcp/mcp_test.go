package mcp

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Felix2yu/fengyue/internal/config"
	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/store"
	"github.com/Felix2yu/fengyue/internal/task"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// 走真实 MCP 协议栈（内存传输），验证工具清单、元数据读写约束、标签合并确认与资源/提示词。

var wantTools = []string{
	"metadata_list", "metadata_search", "metadata_get", "metadata_scrape",
	"metadata_update", "metadata_adopt_source", "metadata_set_locks",
	"tags_list", "tag_merge", "actors_list", "actor_scrape",
	"libraries_list", "library_scan", "library_organize",
	"tasks_list", "task_logs", "tasks_batch", "feeds_list", "feed_fetch", "stats_get",
}

func newTestDeps(t *testing.T) *Deps {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(dir, "data"))
	if err != nil {
		t.Fatalf("打开临时库失败: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	eng := task.New(config.Config{DataDir: filepath.Join(dir, "data")}, st)
	return &Deps{Store: st, Engine: eng}
}

func connect(t *testing.T, d *Deps) *sdkmcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	clientT, serverT := sdkmcp.NewInMemoryTransports()
	ss, err := New(d).Connect(ctx, serverT, nil)
	if err != nil {
		t.Fatalf("服务端连接失败: %v", err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	c := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "fengyue-test", Version: "0.0.1"}, nil)
	cs, err := c.Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("客户端连接失败: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func callTool(t *testing.T, cs *sdkmcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &sdkmcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("调用 %s 失败: %v", name, err)
	}
	var text string
	if len(res.Content) > 0 {
		if tc, ok := res.Content[0].(*sdkmcp.TextContent); ok {
			text = tc.Text
		}
	}
	return text, res.IsError
}

func seedMetadata(t *testing.T, st *store.Store, m *model.Metadata) int64 {
	t.Helper()
	id, err := st.UpsertMetadata(context.Background(), m)
	if err != nil {
		t.Fatalf("写入测试条目失败: %v", err)
	}
	return id
}

func TestToolList(t *testing.T) {
	cs := connect(t, newTestDeps(t))
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("tools/list 失败: %v", err)
	}
	got := map[string]bool{}
	for _, tool := range res.Tools {
		got[tool.Name] = true
	}
	if len(got) != len(wantTools) {
		t.Errorf("工具数量 = %d，期望 %d", len(got), len(wantTools))
	}
	for _, name := range wantTools {
		if !got[name] {
			t.Errorf("缺少工具 %s", name)
		}
	}
}

func TestMetadataReadUpdateAdoptLocks(t *testing.T) {
	d := newTestDeps(t)
	ctx := context.Background()
	id := seedMetadata(t, d.Store, &model.Metadata{
		Number: "ABC-123", Title: "原标题", Region: model.RegionJP, ContentType: "censored",
		Actors: model.StringList{"演员甲"}, Tags: model.StringList{"标签甲"},
		Raw: model.RawMap{"javdb": {"title": "来源标题", "plot": "来源简介"}},
	})
	cs := connect(t, d)

	text, isErr := callTool(t, cs, "metadata_search", map[string]any{"query": "ABC-123"})
	if isErr || !strings.Contains(text, "原标题") {
		t.Fatalf("metadata_search 异常: isErr=%v %s", isErr, text)
	}
	text, isErr = callTool(t, cs, "metadata_get", map[string]any{"id": id})
	if isErr {
		t.Fatalf("metadata_get 报错: %s", text)
	}
	if !strings.Contains(text, `"favorite": false`) || !strings.Contains(text, "javdb") {
		t.Errorf("metadata_get 应含 favorite 与 raw 来源: %s", text)
	}

	// 更新字段：手动编辑应锁定该字段并标记 manual 来源。
	text, isErr = callTool(t, cs, "metadata_update", map[string]any{
		"id": id, "title": "改后标题", "actors": []string{"演员乙"},
	})
	if isErr {
		t.Fatalf("metadata_update 报错: %s", text)
	}
	m, err := d.Store.GetMetadata(ctx, id)
	if err != nil || m == nil {
		t.Fatalf("回读条目失败: %v", err)
	}
	if m.Title != "改后标题" || !m.IsLocked("title") || m.FieldSources["title"] != "manual" {
		t.Errorf("更新结果不符: title=%q locks=%v sources=%v", m.Title, m.LockedFields, m.FieldSources)
	}
	if len(m.Actors) != 1 || m.Actors[0] != "演员乙" {
		t.Errorf("演员应整体替换: %v", m.Actors)
	}

	// 采用来源默认只预览，不写库。
	text, isErr = callTool(t, cs, "metadata_adopt_source", map[string]any{
		"id": id, "field": "plot", "site": "javdb",
	})
	if isErr || !strings.Contains(text, `"dryRun": true`) || !strings.Contains(text, "来源简介") {
		t.Fatalf("metadata_adopt_source 预览异常: isErr=%v %s", isErr, text)
	}
	m, _ = d.Store.GetMetadata(ctx, id)
	if m.Plot != "" || m.IsLocked("plot") {
		t.Errorf("预览阶段不应写库: plot=%q locks=%v", m.Plot, m.LockedFields)
	}
	// 带 confirm 才写入并锁定。
	text, isErr = callTool(t, cs, "metadata_adopt_source", map[string]any{
		"id": id, "field": "plot", "site": "javdb", "confirm": true,
	})
	if isErr {
		t.Fatalf("metadata_adopt_source 执行报错: %s", text)
	}
	m, _ = d.Store.GetMetadata(ctx, id)
	if m.Plot != "来源简介" || !m.IsLocked("plot") || m.FieldSources["plot"] != "javdb" {
		t.Errorf("采用来源结果不符: plot=%q locks=%v sources=%v", m.Plot, m.LockedFields, m.FieldSources)
	}

	// 非法字段名被拒绝；合法字段整体替换锁定集合。
	text, isErr = callTool(t, cs, "metadata_set_locks", map[string]any{
		"id": id, "fields": []string{"not_a_field"},
	})
	if !isErr {
		t.Errorf("不支持的锁定字段应报错: %s", text)
	}
	text, isErr = callTool(t, cs, "metadata_set_locks", map[string]any{
		"id": id, "fields": []string{},
	})
	if isErr {
		t.Fatalf("metadata_set_locks 报错: %s", text)
	}
	m, _ = d.Store.GetMetadata(ctx, id)
	if len(m.LockedFields) != 0 {
		t.Errorf("空数组应解锁全部: %v", m.LockedFields)
	}
}

func TestMetadataScrapeEnqueues(t *testing.T) {
	d := newTestDeps(t)
	ctx := context.Background()
	jpID := seedMetadata(t, d.Store, &model.Metadata{Number: "XYZ-999", Title: "日系", Region: model.RegionJP, ContentType: "censored"})
	cnID := seedMetadata(t, d.Store, &model.Metadata{Number: "CN-001", Title: "国产", Region: model.RegionCN})
	cs := connect(t, d)

	text, isErr := callTool(t, cs, "metadata_scrape", map[string]any{"ids": []int64{jpID, cnID, 99999}})
	if isErr {
		t.Fatalf("metadata_scrape 报错: %s", text)
	}
	var out struct {
		TaskIDs []int64 `json:"task_ids"`
		Missing []int64 `json:"missing"`
		Skipped []int64 `json:"skipped"`
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("metadata_scrape 输出解析失败: %v", err)
	}
	if len(out.TaskIDs) != 1 || len(out.Missing) != 1 || out.Missing[0] != 99999 || len(out.Skipped) != 1 || out.Skipped[0] != cnID {
		t.Errorf("分类回执不符: %+v", out)
	}
	task, err := d.Store.GetTask(ctx, out.TaskIDs[0])
	if err != nil || task == nil || task.Type != "rescrape" {
		t.Fatalf("应入队 rescrape 任务: %+v err=%v", task, err)
	}
	if task.Payload["number"] != "XYZ-999" {
		t.Errorf("任务 payload 缺番号: %+v", task.Payload)
	}

	// 空 ids 应报错。
	if _, isErr := callTool(t, cs, "metadata_scrape", map[string]any{"ids": []int64{}}); !isErr {
		t.Error("空 ids 应报错")
	}
}

func TestTagsMergeAndTasks(t *testing.T) {
	d := newTestDeps(t)
	ctx := context.Background()
	srcID, err := d.Store.CreateTag(ctx, &model.Tag{LabelZH: "巨乳", LabelEN: "Big Tits", Status: model.TagStatusActive}, []string{"big-tits"})
	if err != nil {
		t.Fatalf("创建源标签失败: %v", err)
	}
	dstID, err := d.Store.CreateTag(ctx, &model.Tag{LabelZH: "丰满", LabelEN: "Voluptuous", Status: model.TagStatusActive}, nil)
	if err != nil {
		t.Fatalf("创建目标标签失败: %v", err)
	}
	cs := connect(t, d)

	text, isErr := callTool(t, cs, "tags_list", nil)
	if isErr || !strings.Contains(text, "巨乳") || !strings.Contains(text, "丰满") {
		t.Fatalf("tags_list 异常: isErr=%v %s", isErr, text)
	}

	// 合并默认预览，不写库。
	text, isErr = callTool(t, cs, "tag_merge", map[string]any{"source_id": srcID, "target_id": dstID})
	if isErr || !strings.Contains(text, `"dryRun": true`) {
		t.Fatalf("tag_merge 预览异常: isErr=%v %s", isErr, text)
	}
	if src, _ := d.Store.GetTag(ctx, srcID); src == nil {
		t.Fatalf("预览阶段不应删除源标签")
	}
	// 带 confirm 真正合并，源标签消失。
	text, isErr = callTool(t, cs, "tag_merge", map[string]any{"source_id": srcID, "target_id": dstID, "confirm": true})
	if isErr {
		t.Fatalf("tag_merge 执行报错: %s", text)
	}
	if src, _ := d.Store.GetTag(ctx, srcID); src != nil {
		t.Errorf("合并后源标签应不存在: %+v", src)
	}

	// 任务批处理：未确认的 delete 只预览；确认后按规则跳过排队中任务。
	taskID, err := d.Engine.Enqueue(ctx, "scan_library", map[string]any{"library_id": 1}, 5, model.NoID())
	if err != nil {
		t.Fatalf("入队测试任务失败: %v", err)
	}
	text, isErr = callTool(t, cs, "tasks_batch", map[string]any{"task_ids": []int64{taskID}, "action": "delete"})
	if isErr || !strings.Contains(text, `"dryRun": true`) {
		t.Fatalf("tasks_batch 删除预览异常: isErr=%v %s", isErr, text)
	}
	text, isErr = callTool(t, cs, "tasks_batch", map[string]any{"task_ids": []int64{taskID}, "action": "delete", "confirm": true})
	if isErr {
		t.Fatalf("tasks_batch 删除报错: %s", text)
	}
	if !strings.Contains(text, `"affected": 0`) || !strings.Contains(text, `"skipped": 1`) {
		t.Errorf("排队中任务不应被删除，应计入 skipped: %s", text)
	}
	text, isErr = callTool(t, cs, "tasks_list", map[string]any{"status": "pending"})
	if isErr || !strings.Contains(text, "scan_library") {
		t.Errorf("tasks_list 应能看到任务: isErr=%v %s", isErr, text)
	}
	text, isErr = callTool(t, cs, "task_logs", map[string]any{"id": taskID})
	if isErr {
		t.Errorf("task_logs 报错: %s", text)
	}
	text, isErr = callTool(t, cs, "stats_get", nil)
	if isErr || !strings.Contains(text, `"metadata"`) {
		t.Errorf("stats_get 异常: isErr=%v %s", isErr, text)
	}
}

func TestResourcesAndPrompts(t *testing.T) {
	d := newTestDeps(t)
	cs := connect(t, d)
	ctx := context.Background()

	rr, err := cs.ListResources(ctx, nil)
	if err != nil {
		t.Fatalf("resources/list 失败: %v", err)
	}
	uris := map[string]bool{}
	for _, r := range rr.Resources {
		uris[r.URI] = true
	}
	for _, want := range []string{"fengyue://agent-guide", "fengyue://stats", "fengyue://tasks/failed"} {
		if !uris[want] {
			t.Errorf("缺少资源 %s", want)
		}
	}
	res, err := cs.ReadResource(ctx, &sdkmcp.ReadResourceParams{URI: "fengyue://agent-guide"})
	if err != nil {
		t.Fatalf("读取 agent-guide 失败: %v", err)
	}
	if len(res.Contents) != 1 || !strings.Contains(res.Contents[0].Text, "风月 API 接入说明") {
		t.Errorf("agent-guide 内容不符: %+v", res.Contents)
	}
	for _, uri := range []string{"fengyue://stats", "fengyue://tasks/failed"} {
		res, err := cs.ReadResource(ctx, &sdkmcp.ReadResourceParams{URI: uri})
		if err != nil {
			t.Errorf("读取资源 %s 失败: %v", uri, err)
			continue
		}
		if len(res.Contents) != 1 || res.Contents[0].Text == "" {
			t.Errorf("资源 %s 内容为空", uri)
		}
	}

	pr, err := cs.ListPrompts(ctx, nil)
	if err != nil {
		t.Fatalf("prompts/list 失败: %v", err)
	}
	names := map[string]bool{}
	for _, p := range pr.Prompts {
		names[p.Name] = true
	}
	for _, want := range []string{"scrape_missing", "tag_normalize", "organize_library"} {
		if !names[want] {
			t.Errorf("缺少提示词 %s", want)
		}
		res, err := cs.GetPrompt(ctx, &sdkmcp.GetPromptParams{Name: want})
		if err != nil || len(res.Messages) == 0 {
			t.Errorf("获取提示词 %s 失败: %v", want, err)
		}
	}
}
