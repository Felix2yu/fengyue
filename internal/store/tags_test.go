package store

import (
	"context"
	"testing"

	"github.com/Felix2yu/fengyue/internal/model"
)

func TestTagResolutionReuseAndExactFilter(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	first := &model.Metadata{
		Number: "W-001", Region: model.RegionWestern, ContentType: "uncensored",
		Tags: model.StringList{"Big Tits"},
	}
	id, err := s.UpsertMetadata(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetMetadata(ctx, id)
	if err != nil || got == nil {
		t.Fatal(err)
	}
	if len(got.Tags) != 1 || got.Tags[0] != "Big Tits" {
		t.Fatalf("tags = %v", got.Tags)
	}

	// 不同写法命中同一别名比较键，复用同一个规范词。
	second := &model.Metadata{
		Number: "W-002", Region: model.RegionWestern, ContentType: "uncensored",
		Tags: model.StringList{"big-tits"},
	}
	if _, err := s.UpsertMetadata(ctx, second); err != nil {
		t.Fatal(err)
	}
	var tagID int64
	var status string
	if err := s.DB.QueryRowContext(ctx, `SELECT id,status FROM tags`).Scan(&tagID, &status); err != nil {
		t.Fatal(err)
	}
	if status != "pending" {
		t.Fatalf("自动建档状态 = %q", status)
	}
	var linked int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM metadata_tags WHERE tag_id=?`, tagID).Scan(&linked); err != nil {
		t.Fatal(err)
	}
	if linked != 2 {
		t.Fatalf("关联数 = %d", linked)
	}

	// pending 不进入分类导航。
	groups, err := s.ListCategories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups["tag"]) != 0 {
		t.Fatalf("pending 不应进入导航: %v", groups["tag"])
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE tags SET status='active' WHERE id=?`, tagID); err != nil {
		t.Fatal(err)
	}
	groups, err = s.ListCategories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups["tag"]) != 1 || groups["tag"][0].ID != tagID ||
		groups["tag"][0].Value != "Big Tits" || groups["tag"][0].Count != 2 {
		t.Fatalf("tag categories = %v", groups["tag"])
	}

	// 精确筛选按规范词，不受同名词条之外的子串干扰。
	items, total, err := s.ListMetadata(ctx, MetadataFilter{TagID: tagID, Limit: 10})
	if err != nil || total != 2 || len(items) != 2 {
		t.Fatalf("按 tag_id 筛选 = %d / %d, %v", total, len(items), err)
	}
	// 输入框走别名模糊搜索。
	if _, total, err := s.ListMetadata(ctx, MetadataFilter{Tag: "big-tit", Limit: 10}); err != nil || total != 2 {
		t.Fatalf("按别名搜索 = %d, %v", total, err)
	}

	// 重复写入不新增规范词或关联行。
	if _, err := s.UpsertMetadata(ctx, first); err != nil {
		t.Fatal(err)
	}
	var tagCount int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM tags`).Scan(&tagCount); err != nil {
		t.Fatal(err)
	}
	if tagCount != 1 {
		t.Fatalf("规范词数量 = %d", tagCount)
	}
}

func TestTagScopeIsolation(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	western := &model.Metadata{
		Number: "W-001", Region: model.RegionWestern, ContentType: "uncensored",
		Tags: model.StringList{"Big Tits"},
	}
	if _, err := s.UpsertMetadata(ctx, western); err != nil {
		t.Fatal(err)
	}
	cn := &model.Metadata{
		Region: model.RegionCN, TitleKey: "cn:测试", Title: "测试", ContentType: "uncensored",
		Tags: model.StringList{"Big Tits"},
	}
	if _, err := s.UpsertMetadata(ctx, cn); err != nil {
		t.Fatal(err)
	}
	var tagCount int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM tags`).Scan(&tagCount); err != nil {
		t.Fatal(err)
	}
	// 产地专属标签不自动跨区合并，等人工确认后才归并。
	if tagCount != 2 {
		t.Fatalf("规范词数量 = %d，期望按产地隔离", tagCount)
	}
}
