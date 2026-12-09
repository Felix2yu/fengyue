package store

import (
	"context"
	"testing"

	"github.com/Felix2yu/fengyue/internal/model"
)

func TestListTasksActiveFirstAndStatusCounts(t *testing.T) {
	s := newTestStore(t)
	first, err := s.EnqueueTask(context.Background(), "scrape", map[string]any{"n": 1}, 0, model.NoID(), "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.EnqueueTask(context.Background(), "scrape", map[string]any{"n": 2}, 0, model.NoID(), "")
	if err != nil {
		t.Fatal(err)
	}
	active, err := s.ClaimTask(context.Background())
	if err != nil || active == nil || active.ID != first {
		t.Fatalf("claim = %v, %v", active, err)
	}
	if err := s.FinishTask(context.Background(), second, "success", map[string]any{}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.EnqueueTask(context.Background(), "scrape", map[string]any{"n": 3}, 0, model.NoID(), ""); err != nil {
		t.Fatal(err)
	}

	items, total, err := s.ListTasks(context.Background(), TaskFilter{})
	if err != nil || total != 3 || len(items) != 3 {
		t.Fatalf("list = %d/%d, %v", len(items), total, err)
	}
	// worker 按 id ASC 认领；列表若按 id DESC 会把正在跑的任务压到最后一页。
	if items[0].ID != first || items[0].Status != "running" {
		t.Fatalf("running 任务应排在首位，实际首项 = #%d %s", items[0].ID, items[0].Status)
	}

	counts, err := s.TaskStatusCounts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if counts["running"] != 1 || counts["pending"] != 1 || counts["success"] != 1 {
		t.Fatalf("counts = %v", counts)
	}
}
