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

func TestApplyKeywordHits(t *testing.T) {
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
	tagHits := []model.KeywordHit{{Kind: model.KeywordKindTag, Add: "麻豆传媒", Remove: []string{"麻豆"}}}
	changed, err := s.ApplyKeywordHits(ctx, id, tagHits)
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
	if changed, err := s.ApplyKeywordHits(ctx, id, tagHits); err != nil || changed {
		t.Fatalf("重复归一 = %t, %v", changed, err)
	}
	// 厂牌与演员走字段，不进标签体系。
	fieldHits := []model.KeywordHit{
		{Kind: model.KeywordKindStudio, Add: "星空传媒"},
		{Kind: model.KeywordKindActor, Add: "张三"},
	}
	if changed, err := s.ApplyKeywordHits(ctx, id, fieldHits); err != nil || !changed {
		t.Fatalf("字段写回 = %t, %v", changed, err)
	}
	got, err = s.GetMetadata(ctx, id)
	if err != nil || got == nil {
		t.Fatal(err)
	}
	if got.Studio != "星空传媒" {
		t.Fatalf("studio = %q", got.Studio)
	}
	if len(got.Actors) != 1 || got.Actors[0] != "张三" {
		t.Fatalf("actors = %v", got.Actors)
	}
	// 重复命中不重复追加演员。
	if changed, err := s.ApplyKeywordHits(ctx, id, fieldHits); err != nil || changed {
		t.Fatalf("重复字段写回 = %t, %v", changed, err)
	}
}

func TestTagAdminLifecycle(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	first := &model.Metadata{
		Number: "W-001", Region: model.RegionWestern, ContentType: "uncensored",
		Tags: model.StringList{"Big Tits", "POV"},
	}
	if _, err := s.UpsertMetadata(ctx, first); err != nil {
		t.Fatal(err)
	}
	second := &model.Metadata{
		Number: "W-002", Region: model.RegionWestern, ContentType: "uncensored",
		Tags: model.StringList{"big-tit"},
	}
	secondID, err := s.UpsertMetadata(ctx, second)
	if err != nil {
		t.Fatal(err)
	}
	items, total, err := s.ListTags(ctx, TagFilter{Status: model.TagStatusPending})
	if err != nil || total != 2 {
		t.Fatalf("待审核标签 = %d, %v", total, err)
	}
	var bigID, povID int64
	for _, item := range items {
		switch item.LabelZH {
		case "Big Tits":
			bigID = item.ID
		case "POV":
			povID = item.ID
		}
	}
	if bigID == 0 || povID == 0 {
		t.Fatalf("tags = %+v", items)
	}
	// 人工审核：改名并按英文名收纳别名。
	if err := s.UpdateTag(ctx, &model.Tag{ID: bigID, LabelZH: "巨乳", LabelEN: "Big Tits",
		Scope: model.RegionWestern, Status: model.TagStatusActive}); err != nil {
		t.Fatal(err)
	}
	tag, err := s.GetTag(ctx, bigID)
	if err != nil || tag == nil {
		t.Fatal(err)
	}
	if tag.LabelZH != "巨乳" || tag.Status != model.TagStatusActive || tag.Count != 2 {
		t.Fatalf("tag = %+v", tag)
	}
	// 旧写法仍在别名里，重名不会重复建档。
	if _, err := s.UpsertMetadata(ctx, &model.Metadata{
		Number: "W-003", Region: model.RegionWestern, ContentType: "uncensored",
		Tags: model.StringList{"Big Tits"},
	}); err != nil {
		t.Fatal(err)
	}
	var tagCount int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM tags`).Scan(&tagCount); err != nil {
		t.Fatal(err)
	}
	if tagCount != 2 {
		t.Fatalf("规范词数量 = %d", tagCount)
	}
	// 合并：POV 并入「巨乳」后源标签消失，关联全部落到目标。
	if err := s.MergeTags(ctx, povID, bigID); err != nil {
		t.Fatal(err)
	}
	if gone, err := s.GetTag(ctx, povID); err != nil || gone != nil {
		t.Fatalf("合并后源标签仍存在: %+v, %v", gone, err)
	}
	merged, err := s.GetTag(ctx, bigID)
	if err != nil || merged == nil {
		t.Fatal(err)
	}
	if merged.Count != 3 {
		t.Fatalf("合并后挂载数 = %d", merged.Count)
	}
	if found := findAlias(merged.Aliases, "POV"); !found {
		t.Fatalf("源标签名未成为别名: %v", merged.Aliases)
	}
	// 合并后再次解析源写法，仍然落到目标标签。
	if _, err := s.UpsertMetadata(ctx, &model.Metadata{
		Number: "W-004", Region: model.RegionWestern, ContentType: "uncensored",
		Tags: model.StringList{"POV"},
	}); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetMetadata(ctx, secondID)
	if err != nil || got == nil || len(got.Tags) != 1 || got.Tags[0] != "巨乳" {
		t.Fatalf("second tags = %+v, %v", got, err)
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM tags`).Scan(&tagCount); err != nil {
		t.Fatal(err)
	}
	if tagCount != 1 {
		t.Fatalf("合并后规范词数量 = %d", tagCount)
	}
	// 别名增删。
	if err := s.AttachTagAlias(ctx, bigID, "大胸"); err != nil {
		t.Fatal(err)
	}
	tag, err = s.GetTag(ctx, bigID)
	if err != nil || tag == nil || !findAlias(tag.Aliases, "大胸") {
		t.Fatalf("别名 = %+v, %v", tag, err)
	}
	if err := s.DetachTagAlias(ctx, bigID, "大胸"); err != nil {
		t.Fatal(err)
	}
	tag, err = s.GetTag(ctx, bigID)
	if err != nil || tag == nil || findAlias(tag.Aliases, "大胸") {
		t.Fatalf("删除别名后 = %+v, %v", tag, err)
	}
	// 人工新建规范词后，同写法解析直接命中，不再建 pending。
	if _, err := s.CreateTag(ctx, &model.Tag{LabelZH: "巨乳", Scope: model.RegionWestern},
		[]string{"huge breasts"}); err == nil {
		t.Fatalf("重复规范词应当拒绝")
	}
	newID, err := s.CreateTag(ctx, &model.Tag{LabelZH: "单体作品", Scope: model.RegionWestern}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpsertMetadata(ctx, &model.Metadata{
		Number: "W-005", Region: model.RegionWestern, ContentType: "uncensored",
		Tags: model.StringList{"单体作品"},
	}); err != nil {
		t.Fatal(err)
	}
	created, err := s.GetTag(ctx, newID)
	if err != nil || created == nil || created.Status != model.TagStatusActive || created.Count != 1 {
		t.Fatalf("新建标签 = %+v, %v", created, err)
	}
}

func findAlias(aliases model.StringList, want string) bool {
	for _, alias := range aliases {
		if alias == want {
			return true
		}
	}
	return false
}
