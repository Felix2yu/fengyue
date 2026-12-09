package store

import (
	"context"
	"testing"

	"github.com/Felix2yu/fengyue/internal/model"
)

func TestCNKeywordCRUD(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	id, err := s.SaveCNKeyword(ctx, &model.CNKeyword{
		Keyword: "麻豆传媒", Synonyms: model.StringList{"麻豆", "md", "MD", " "}, Enabled: true,
	})
	if err != nil || id == 0 {
		t.Fatalf("新增关键词 = %d, %v", id, err)
	}
	// 同义词去重（大小写不敏感）且不含关键词本身。
	item, err := s.GetCNKeyword(ctx, id)
	if err != nil || item == nil {
		t.Fatalf("读取关键词 = %v, %v", item, err)
	}
	if len(item.Synonyms) != 2 || item.Synonyms[0] != "麻豆" || item.Synonyms[1] != "md" {
		t.Fatalf("同义词 = %v", item.Synonyms)
	}
	// 关键词重复要拒绝。
	if _, err := s.SaveCNKeyword(ctx, &model.CNKeyword{Keyword: "麻豆传媒"}); err == nil {
		t.Fatal("重复关键词应报错")
	}
	// 停用后不再出现在 enabledOnly 列表里。
	item.Enabled = false
	if _, err := s.SaveCNKeyword(ctx, item); err != nil {
		t.Fatal(err)
	}
	enabled, err := s.ListCNKeywords(ctx, true)
	if err != nil || len(enabled) != 0 {
		t.Fatalf("启用列表 = %v, %v", enabled, err)
	}
	if all, err := s.ListCNKeywords(ctx, false); err != nil || len(all) != 1 {
		t.Fatalf("全部列表 = %v, %v", all, err)
	}
	if err := s.DeleteCNKeyword(ctx, id); err != nil {
		t.Fatal(err)
	}
	if item, _ := s.GetCNKeyword(ctx, id); item != nil {
		t.Fatalf("删除后仍能读到 %v", item)
	}
}

func TestApplyMetadataTags(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	m := &model.Metadata{
		Region: model.RegionCN, TitleKey: "cn:测试", Title: "测试", ContentType: "uncensored",
		Tags: model.StringList{"麻豆", "高清"},
	}
	id, err := s.UpsertMetadata(ctx, m)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := s.ApplyMetadataTags(ctx, id, []string{"麻豆传媒"}, []string{"麻豆"})
	if err != nil || !changed {
		t.Fatalf("归一 = %t, %v", changed, err)
	}
	got, err := s.GetMetadata(ctx, id)
	if err != nil || got == nil {
		t.Fatal(err)
	}
	want := []string{"高清", "麻豆传媒"}
	if len(got.Tags) != len(want) || got.Tags[0] != want[0] || got.Tags[1] != want[1] {
		t.Fatalf("tags = %v", got.Tags)
	}
	// 幂等：同样的归一不再写库。
	if changed, err := s.ApplyMetadataTags(ctx, id, []string{"麻豆传媒"}, []string{"麻豆"}); err != nil || changed {
		t.Fatalf("重复归一 = %t, %v", changed, err)
	}
}
