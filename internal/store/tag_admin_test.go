package store

import (
	"context"
	"strings"
	"testing"

	"github.com/Felix2yu/fengyue/internal/model"
)

// 标签管理列表：状态、作用域、别名搜索与分页共用同一条查询，total 始终是命中总数。
func TestTagListFilters(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	add := func(region, number, titleKey, title string, tags ...string) {
		m := &model.Metadata{
			Number: number, TitleKey: titleKey, Title: title, Region: region,
			ContentType: "uncensored", Tags: model.StringList(tags),
		}
		if _, err := s.UpsertMetadata(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	add(model.RegionWestern, "W-001", "", "", "Big Tits", "POV")
	add(model.RegionWestern, "W-002", "", "", "Big Tits")
	add(model.RegionCN, "", "cn:甲", "甲", "巨乳")

	pending, total, err := s.ListTags(ctx, TagFilter{Status: model.TagStatusPending})
	if err != nil || total != 3 || len(pending) != 3 {
		t.Fatalf("待审核 = %d / %d, %v", total, len(pending), err)
	}
	// 挂载量最高的排最前，且列表要带出别名原文。
	if pending[0].LabelZH != "Big Tits" || pending[0].Count != 2 {
		t.Fatalf("排序 = %+v", pending[0])
	}
	if len(pending[0].Aliases) == 0 {
		t.Fatalf("列表未带出别名: %+v", pending[0])
	}
	western, total, err := s.ListTags(ctx, TagFilter{Scope: model.RegionWestern})
	if err != nil || total != 2 || len(western) != 2 {
		t.Fatalf("按作用域 = %d / %d, %v", total, len(western), err)
	}
	// 搜索命中别名比较键，而不是只看展示名。
	byAlias, total, err := s.ListTags(ctx, TagFilter{Search: "big-tit"})
	if err != nil || total != 1 || len(byAlias) != 1 || byAlias[0].LabelZH != "Big Tits" {
		t.Fatalf("按别名搜索 = %d / %+v, %v", total, byAlias, err)
	}
	// 分页只裁剪 items，total 仍是命中总数。
	page, total, err := s.ListTags(ctx, TagFilter{Limit: 2})
	if err != nil || total != 3 || len(page) != 2 {
		t.Fatalf("分页 = %d / %d, %v", total, len(page), err)
	}
	// 人工创建即 active，但排序仍把待审核放前面。
	activeID, err := s.CreateTag(ctx, &model.Tag{LabelZH: "4K", Scope: "global"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	mixed, total, err := s.ListTags(ctx, TagFilter{Limit: 10})
	if err != nil || total != 4 || len(mixed) != 4 {
		t.Fatalf("全部 = %d / %d, %v", total, len(mixed), err)
	}
	if mixed[0].Status != model.TagStatusPending || mixed[3].ID != activeID {
		t.Fatalf("待审核未排在最前: %+v", mixed)
	}
	onlyActive, total, err := s.ListTags(ctx, TagFilter{Status: model.TagStatusActive})
	if err != nil || total != 1 || len(onlyActive) != 1 || onlyActive[0].LabelZH != "4K" {
		t.Fatalf("已启用 = %d / %+v, %v", total, onlyActive, err)
	}
}

// 作用域与状态：未知作用域落全局，非法状态被拒，隐藏后退出导航但关联保留。
func TestTagScopeAndStatus(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	globalID, err := s.CreateTag(ctx, &model.Tag{LabelZH: "无码", Scope: "unknown"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	tag, err := s.GetTag(ctx, globalID)
	if err != nil || tag == nil || tag.Scope != "global" {
		t.Fatalf("缺省作用域 = %+v, %v", tag, err)
	}
	if _, err := s.CreateTag(ctx, &model.Tag{LabelZH: "非法", Status: "whatever"}, nil); err == nil {
		t.Fatal("非法状态应被拒绝")
	}
	if err := s.UpdateTag(ctx, &model.Tag{ID: globalID, LabelZH: "无码", Status: "whatever"}); err == nil {
		t.Fatal("非法状态应被拒绝")
	}
	// 全局标签对日系条目同样生效。
	m := &model.Metadata{
		Number: "JP-001", Region: model.RegionJP, ContentType: "censored",
		Tags: model.StringList{"无码"},
	}
	id, err := s.UpsertMetadata(ctx, m)
	if err != nil {
		t.Fatal(err)
	}
	groups, err := s.ListCategories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups["tag"]) != 1 || groups["tag"][0].ID != globalID {
		t.Fatalf("导航 = %+v", groups["tag"])
	}
	// 隐藏后不再导航，但条目关联与精确筛选都保留。
	hidden := *tag
	hidden.Status = model.TagStatusHidden
	if err := s.UpdateTag(ctx, &hidden); err != nil {
		t.Fatal(err)
	}
	groups, err = s.ListCategories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups["tag"]) != 0 {
		t.Fatalf("隐藏后仍进入导航: %+v", groups["tag"])
	}
	got, err := s.GetMetadata(ctx, id)
	if err != nil || got == nil || len(got.Tags) != 1 || got.Tags[0] != "无码" {
		t.Fatalf("隐藏后条目 = %+v, %v", got, err)
	}
	if _, total, err := s.ListMetadata(ctx, MetadataFilter{TagID: globalID, Limit: 10}); err != nil || total != 1 {
		t.Fatalf("隐藏标签筛选 = %d, %v", total, err)
	}
}

// 重命名与别名：冲突明确报错，旧写法保留为别名，删除别名后规范名仍能命中。
func TestTagRenameAndAliasConflicts(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	bigID, err := s.CreateTag(ctx, &model.Tag{
		LabelZH: "巨乳", LabelEN: "Big Tits", Scope: model.RegionWestern,
	}, []string{"big-tits"})
	if err != nil {
		t.Fatal(err)
	}
	otherID, err := s.CreateTag(ctx, &model.Tag{LabelZH: "大胸", Scope: model.RegionWestern}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// 改名撞上已有规范词时提示改用合并。
	err = s.UpdateTag(ctx, &model.Tag{
		ID: otherID, LabelZH: "巨乳", Scope: model.RegionWestern, Status: model.TagStatusActive,
	})
	if err == nil || !strings.Contains(err.Error(), "合并") {
		t.Fatalf("改名冲突 = %v", err)
	}
	// 新建与手动补别名都要校验占用。
	if _, err := s.CreateTag(ctx, &model.Tag{LabelZH: "丰满", Scope: model.RegionWestern},
		[]string{"Big Tits"}); err == nil {
		t.Fatal("别名冲突应被拒绝")
	}
	if err := s.AttachTagAlias(ctx, otherID, "big tit"); err == nil {
		t.Fatal("别名冲突应被拒绝")
	}
	if err := s.AttachTagAlias(ctx, otherID, "  "); err == nil {
		t.Fatal("空别名应被拒绝")
	}
	if err := s.AttachTagAlias(ctx, otherID, "巨乳2"); err != nil {
		t.Fatal(err)
	}
	tag, err := s.GetTag(ctx, otherID)
	if err != nil || tag == nil || !findAlias(tag.Aliases, "巨乳2") {
		t.Fatalf("别名 = %+v, %v", tag, err)
	}
	// 改名后旧中文名仍是别名，再次解析不会重复建档。
	renamed := *tag
	renamed.LabelZH = "大胸脯"
	renamed.LabelEN = ""
	renamed.Status = model.TagStatusActive
	if err := s.UpdateTag(ctx, &renamed); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpsertMetadata(ctx, &model.Metadata{
		Number: "W-010", Region: model.RegionWestern, ContentType: "uncensored",
		Tags: model.StringList{"大胸"},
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
	// 删掉规范名对应的别名后，按 tags.key 仍然命中同一条。
	if err := s.DetachTagAlias(ctx, bigID, "巨乳"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpsertMetadata(ctx, &model.Metadata{
		Number: "W-011", Region: model.RegionWestern, ContentType: "uncensored",
		Tags: model.StringList{"巨乳"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM tags`).Scan(&tagCount); err != nil {
		t.Fatal(err)
	}
	if tagCount != 2 {
		t.Fatalf("删除别名后规范词数量 = %d", tagCount)
	}
	tag, err = s.GetTag(ctx, bigID)
	if err != nil || tag == nil || tag.Count != 1 {
		t.Fatalf("规范名命中 = %+v, %v", tag, err)
	}
}

// 合并的边界：自身、缺失、跨产地同写法别名以及重复关联。
func TestMergeTagEdgeCases(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	if err := s.MergeTags(ctx, 1, 1); err == nil {
		t.Fatal("自身合并应被拒绝")
	}
	if err := s.MergeTags(ctx, 999, 1); err == nil {
		t.Fatal("缺失源标签应被拒绝")
	}
	if err := s.MergeTags(ctx, 1, 999); err == nil {
		t.Fatal("缺失目标标签应被拒绝")
	}

	// 同一写法在两个产地各建一条 pending，合并时别名不能互相顶掉。
	jp := &model.Metadata{
		Number: "JP-100", Region: model.RegionJP, ContentType: "censored",
		Tags: model.StringList{"Big Tits"},
	}
	jpID, err := s.UpsertMetadata(ctx, jp)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpsertMetadata(ctx, &model.Metadata{
		Number: "W-100", Region: model.RegionWestern, ContentType: "uncensored",
		Tags: model.StringList{"Big Tits"},
	}); err != nil {
		t.Fatal(err)
	}
	var jpTag, westTag int64
	rows, err := s.DB.QueryContext(ctx, `SELECT id,scope FROM tags ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int64
		var scope string
		if err := rows.Scan(&id, &scope); err != nil {
			t.Fatal(err)
		}
		if scope == model.RegionJP {
			jpTag = id
		} else {
			westTag = id
		}
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	if jpTag == 0 || westTag == 0 {
		t.Fatalf("标签 = %d / %d", jpTag, westTag)
	}
	if err := s.MergeTags(ctx, jpTag, westTag); err != nil {
		t.Fatal(err)
	}
	merged, err := s.GetTag(ctx, westTag)
	if err != nil || merged == nil {
		t.Fatal(err)
	}
	if merged.Count != 2 {
		t.Fatalf("合并后挂载数 = %d", merged.Count)
	}
	if len(merged.Aliases) != 2 {
		t.Fatalf("跨产地别名 = %v", merged.Aliases)
	}
	got, err := s.GetMetadata(ctx, jpID)
	if err != nil || got == nil || len(got.Tags) != 1 || got.Tags[0] != "Big Tits" {
		t.Fatalf("条目标签 = %+v, %v", got, err)
	}
	// 同一部作品同时关联源与目标时，合并后只留一条关联。
	extraID, err := s.CreateTag(ctx, &model.Tag{LabelZH: "POV", Scope: model.RegionWestern}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.ExecContext(ctx,
		`INSERT INTO metadata_tags(metadata_id,tag_id,source) VALUES(?,?, 'manual')`, jpID, extraID); err != nil {
		t.Fatal(err)
	}
	if err := s.MergeTags(ctx, extraID, westTag); err != nil {
		t.Fatal(err)
	}
	var linked int
	if err := s.DB.QueryRowContext(ctx,
		`SELECT count(*) FROM metadata_tags WHERE metadata_id=? AND tag_id=?`, jpID, westTag).Scan(&linked); err != nil {
		t.Fatal(err)
	}
	if linked != 1 {
		t.Fatalf("合并后关联行 = %d", linked)
	}
}

// 关键词命中的字段写回：厂牌不覆盖已有值，演员去重追加，空类型按标签处理。
func TestKeywordHitsFieldSemantics(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	m := &model.Metadata{
		Region: model.RegionCN, TitleKey: "cn:乙", Title: "乙", ContentType: "uncensored",
		Studio: "既有厂牌", Actors: model.StringList{"张三"}, Tags: model.StringList{"高清"},
	}
	id, err := s.UpsertMetadata(ctx, m)
	if err != nil {
		t.Fatal(err)
	}
	hits := []model.KeywordHit{
		{Kind: model.KeywordKindStudio, Add: "星空传媒"},
		{Kind: model.KeywordKindActor, Add: "李四"},
		{Kind: model.KeywordKindActor, Add: "张三"},
		{Kind: "", Add: "高清"},
	}
	if changed, err := s.ApplyKeywordHits(ctx, id, hits); err != nil || !changed {
		t.Fatalf("写回 = %t, %v", changed, err)
	}
	got, err := s.GetMetadata(ctx, id)
	if err != nil || got == nil {
		t.Fatal(err)
	}
	if got.Studio != "既有厂牌" {
		t.Fatalf("厂牌被覆盖: %q", got.Studio)
	}
	if len(got.Actors) != 2 || got.Actors[0] != "张三" || got.Actors[1] != "李四" {
		t.Fatalf("actors = %v", got.Actors)
	}
	if len(got.Tags) != 1 || got.Tags[0] != "高清" {
		t.Fatalf("tags = %v", got.Tags)
	}
	// 重复命中与空命中都不再产生变更。
	if changed, err := s.ApplyKeywordHits(ctx, id, hits); err != nil || changed {
		t.Fatalf("重复写回 = %t, %v", changed, err)
	}
	if changed, err := s.ApplyKeywordHits(ctx, id, nil); err != nil || changed {
		t.Fatalf("空命中 = %t, %v", changed, err)
	}
}
