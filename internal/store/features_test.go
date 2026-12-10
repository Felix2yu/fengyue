package store

import (
	"context"
	"testing"

	"github.com/Felix2yu/fengyue/internal/model"
)

func TestCategoriesAndActorSync(t *testing.T) {
	s := newTestStore(t)
	m := &model.Metadata{
		Number: "ABC-123", Title: "test", Studio: "Prestige", Publisher: "Prestige",
		Series: "Series-A", Director: "Director-X", Actors: model.StringList{"演员A", "演员B", "演员A"},
		Tags: model.StringList{"中字", "4K"},
	}
	if _, err := s.UpsertMetadata(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	groups, err := s.ListCategories(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(groups["studio"]) != 1 || groups["studio"][0].Value != "Prestige" || groups["studio"][0].Count != 1 {
		t.Fatalf("studio categories = %v", groups["studio"])
	}
	if len(groups["actor"]) != 2 {
		t.Fatalf("actor categories = %v", groups["actor"])
	}
	// 自动建档的标签是 pending：先进详情、不进导航，审核通过后才出现在分类菜单。
	if len(groups["tag"]) != 0 {
		t.Fatalf("pending 标签不应进入导航: %v", groups["tag"])
	}
	if _, err := s.DB.ExecContext(context.Background(), `UPDATE tags SET status='active'`); err != nil {
		t.Fatal(err)
	}
	if groups, err = s.ListCategories(context.Background()); err != nil || len(groups["tag"]) != 2 {
		t.Fatalf("tag categories = %v, %v", groups["tag"], err)
	}

	actors, total, err := s.ListActors(context.Background(), ActorFilter{})
	if err != nil || total != 2 {
		t.Fatalf("actors = %d, %v", total, err)
	}
	found := false
	for _, a := range actors {
		if a.Name == "演员A" && a.WorkCount == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("演员A 未关联作品: %+v", actors)
	}

	// 改写演员名单后旧关联应被替换，actor 行保留。
	m.Actors = model.StringList{"演员B"}
	if _, err := s.UpsertMetadata(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	a, err := s.GetActorByName(context.Background(), "演员A")
	if err != nil || a == nil {
		t.Fatalf("演员A 应保留: %v, %v", a, err)
	}
	if a.WorkCount != 0 || a.UpdatedAt == "" {
		t.Fatalf("演员A work_count = %d", a.WorkCount)
	}
	works, total, err := s.ActorWorks(context.Background(), a.ID, 10)
	if err != nil || total != 0 || len(works) != 0 {
		t.Fatalf("works = %d/%d, %v", len(works), total, err)
	}
}

func TestAppLogAppendListAndClear(t *testing.T) {
	s := newTestStore(t)
	s.AppendAppLog(context.Background(), "info", "api", "GET /api/health 200 1ms", 0)
	s.AppendAppLog(context.Background(), "error", "worker", "任务 #1 失败", 1)
	items, total, err := s.ListAppLogs(context.Background(), AppLogFilter{})
	if err != nil || total != 2 {
		t.Fatalf("logs = %d, %v", total, err)
	}
	if items[0].Level != "error" || items[0].TaskID != 1 {
		t.Fatalf("最新日志 = %+v", items[0])
	}
	filtered, total, err := s.ListAppLogs(context.Background(), AppLogFilter{Level: "info", Search: "health"})
	if err != nil || total != 1 || filtered[0].Source != "api" {
		t.Fatalf("filtered = %+v, %d, %v", filtered, total, err)
	}
	if err := s.ClearAppLogs(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, total, err = s.ListAppLogs(context.Background(), AppLogFilter{})
	if err != nil || total != 0 {
		t.Fatalf("clear 后 total = %d, %v", total, err)
	}
}

func TestFavoriteUsesCanonicalTag(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	id, err := s.UpsertMetadata(ctx, &model.Metadata{
		Number: "FAV-001", Tags: model.StringList{"中字"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetFavorite(ctx, id, "收藏", true); err != nil {
		t.Fatal(err)
	}
	favorite, err := s.IsFavorite(ctx, id)
	if err != nil || !favorite {
		t.Fatalf("收藏状态 = %v, %v", favorite, err)
	}
	// 收藏进入统一标签体系：详情里就是一条普通标签。
	got, err := s.GetMetadata(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !hasLabel(got.Tags, "收藏") {
		t.Fatalf("详情标签应包含收藏: %v", got.Tags)
	}
	yes := true
	items, total, err := s.ListMetadata(ctx, MetadataFilter{Favorite: &yes})
	if err != nil || total != 1 || len(items) != 1 || items[0].ID != id {
		t.Fatalf("收藏筛选 = %d / %+v, %v", total, items, err)
	}
	stats, err := s.GetStats(ctx)
	if err != nil || stats.Favorites != 1 {
		t.Fatalf("收藏统计 = %d, %v", stats.Favorites, err)
	}

	// 改配置里的收藏名：只换展示名，关联不丢。
	if err := s.SetFavorite(ctx, id, "喜欢", true); err != nil {
		t.Fatal(err)
	}
	got, err = s.GetMetadata(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !hasLabel(got.Tags, "喜欢") || hasLabel(got.Tags, "收藏") {
		t.Fatalf("收藏名未同步: %v", got.Tags)
	}

	// 刮削重写标签不应带走系统标签。
	m, err := s.GetMetadata(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	m.Tags = model.StringList{"4K"}
	if _, err := s.UpsertMetadata(ctx, m); err != nil {
		t.Fatal(err)
	}
	if favorite, err = s.IsFavorite(ctx, id); err != nil || !favorite {
		t.Fatalf("刮削后收藏丢失: %v, %v", favorite, err)
	}

	if err := s.SetFavorite(ctx, id, "喜欢", false); err != nil {
		t.Fatal(err)
	}
	if favorite, err = s.IsFavorite(ctx, id); err != nil || favorite {
		t.Fatalf("取消收藏失败: %v, %v", favorite, err)
	}
}

func TestSplitTagMovesAliasesAndMetadata(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	first, err := s.UpsertMetadata(ctx, &model.Metadata{
		Number: "SPL-001", Tags: model.StringList{"Big Tits", "POV"},
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.UpsertMetadata(ctx, &model.Metadata{
		Number: "SPL-002", Tags: model.StringList{"Big Tits"},
	})
	if err != nil {
		t.Fatal(err)
	}
	all, _, err := s.ListTags(ctx, TagFilter{})
	if err != nil {
		t.Fatal(err)
	}
	var sourceID int64
	for _, tag := range all {
		if tag.LabelZH == "Big Tits" {
			sourceID = tag.ID
		}
	}
	if sourceID == 0 {
		t.Fatalf("未找到源标签: %+v", all)
	}
	newID, err := s.SplitTag(ctx, sourceID, &model.Tag{
		LabelZH: "巨乳", LabelEN: "Big Boobs", Scope: model.RegionWestern,
	}, []string{"big-tits"}, []int64{first})
	if err != nil {
		t.Fatal(err)
	}
	created, err := s.GetTag(ctx, newID)
	if err != nil || created == nil || created.Status != model.TagStatusActive || created.Count != 1 {
		t.Fatalf("新标签 = %+v, %v", created, err)
	}
	if len(created.Aliases) == 0 {
		t.Fatalf("迁移的别名丢失: %+v", created)
	}
	source, err := s.GetTag(ctx, sourceID)
	if err != nil || source == nil || source.Count != 1 {
		t.Fatalf("源标签剩余关联 = %+v, %v", source, err)
	}
	got, err := s.GetMetadata(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	if !hasLabel(got.Tags, "巨乳") || hasLabel(got.Tags, "Big Tits") || !hasLabel(got.Tags, "POV") {
		t.Fatalf("拆分后首个条目标签 = %v", got.Tags)
	}
	other, err := s.GetMetadata(ctx, second)
	if err != nil {
		t.Fatal(err)
	}
	if !hasLabel(other.Tags, "Big Tits") {
		t.Fatalf("未指定的条目不应被迁移: %v", other.Tags)
	}
}

func TestStudioNormalizationAndMerge(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	if _, err := s.UpsertMetadata(ctx, &model.Metadata{Number: "ST-001", Studio: "Prestige"}); err != nil {
		t.Fatal(err)
	}
	second, err := s.UpsertMetadata(ctx, &model.Metadata{Number: "ST-002", Studio: "prestige"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetMetadata(ctx, second)
	if err != nil {
		t.Fatal(err)
	}
	if got.Studio != "Prestige" {
		t.Fatalf("大小写写法未归一到规范名: %q", got.Studio)
	}
	studios, total, err := s.ListStudios(ctx, StudioFilter{})
	if err != nil || total != 1 || studios[0].Count != 2 {
		t.Fatalf("厂牌列表 = %+v / %d, %v", studios, total, err)
	}
	if err := s.SetStudioAlias(ctx, studios[0].ID, "Prestige Studio", true); err != nil {
		t.Fatal(err)
	}
	third, err := s.UpsertMetadata(ctx, &model.Metadata{Number: "ST-003", Studio: "Prestige Studio"})
	if err != nil {
		t.Fatal(err)
	}
	got, err = s.GetMetadata(ctx, third)
	if err != nil || got.Studio != "Prestige" {
		t.Fatalf("别名未归一到规范名: %q, %v", got.Studio, err)
	}

	// 合并后条目上的厂牌改写为目标规范名，来源别名并入目标。
	if _, err := s.UpsertMetadata(ctx, &model.Metadata{Number: "ST-010", Studio: "Alpha"}); err != nil {
		t.Fatal(err)
	}
	beta, err := s.UpsertMetadata(ctx, &model.Metadata{Number: "ST-011", Studio: "Beta"})
	if err != nil {
		t.Fatal(err)
	}
	var alphaID, betaID int64
	studios, _, err = s.ListStudios(ctx, StudioFilter{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	for _, studio := range studios {
		switch studio.Name {
		case "Alpha":
			alphaID = studio.ID
		case "Beta":
			betaID = studio.ID
		}
	}
	if alphaID == 0 || betaID == 0 {
		t.Fatalf("未找到厂牌: %+v", studios)
	}
	if err := s.MergeStudios(ctx, alphaID, betaID); err != nil {
		t.Fatal(err)
	}
	got, err = s.GetMetadata(ctx, beta)
	if err != nil || got.Studio != "Alpha" {
		t.Fatalf("合并后厂牌 = %q, %v", got.Studio, err)
	}
	target, err := s.GetStudio(ctx, alphaID)
	if err != nil || target == nil || !hasLabel(target.Aliases, "Beta") {
		t.Fatalf("来源别名未吸收: %+v, %v", target, err)
	}
	if gone, err := s.GetStudio(ctx, betaID); err != nil || gone != nil {
		t.Fatalf("来源厂牌应被删除: %+v, %v", gone, err)
	}
}

// hasLabel 判断展示名列表里是否包含某个规范名。
func hasLabel(labels model.StringList, want string) bool {
	for _, label := range labels {
		if label == want {
			return true
		}
	}
	return false
}

func TestActorAliasSyncAndMerge(t *testing.T) {
	s := newTestStore(t)
	first := &model.Metadata{Number: "ABC-001", Actors: model.StringList{"本名"}}
	second := &model.Metadata{Number: "ABC-002", Actors: model.StringList{"艺名"}}
	if _, err := s.UpsertMetadata(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpsertMetadata(context.Background(), second); err != nil {
		t.Fatal(err)
	}
	actors, total, err := s.ListActors(context.Background(), ActorFilter{})
	if err != nil || total != 2 {
		t.Fatalf("建立两个演员失败: %d, %v", total, err)
	}
	var canonical, alias int64
	for _, a := range actors {
		if a.Name == "本名" {
			canonical = a.ID
		}
		if a.Name == "艺名" {
			alias = a.ID
		}
	}
	if canonical == 0 || alias == 0 {
		t.Fatalf("未找到演员: %+v", actors)
	}

	// 存在同名演员行时，精确匹配优先；用户通过合并把艺名归到本名。
	if err := s.SetActorTag(context.Background(), alias, "常客", true); err != nil {
		t.Fatal(err)
	}
	if err := s.MergeActor(context.Background(), canonical, alias); err != nil {
		t.Fatal(err)
	}
	target, err := s.GetActor(context.Background(), canonical)
	if err != nil || target.WorkCount != 2 {
		t.Fatalf("合并后作品数 = %d, %v", target.WorkCount, err)
	}
	gone, err := s.GetActor(context.Background(), alias)
	if err != nil || gone != nil {
		t.Fatalf("来源演员应被删除: %+v, %v", gone, err)
	}
	hasAlias := false
	for _, name := range target.Aliases {
		if name == "艺名" {
			hasAlias = true
		}
	}
	if !hasAlias {
		t.Fatalf("来源主名未并入别名: %v", target.Aliases)
	}
	found := false
	for _, tag := range target.UserTags {
		if tag.Name == "常客" {
			found = true
		}
	}
	if !found {
		t.Fatalf("用户标签未迁移: %v", target.UserTags)
	}
	// 合并后新影片用来源主名，应命中目标而不是新建演员。
	third := &model.Metadata{Number: "ABC-003", Actors: model.StringList{"艺名"}}
	if _, err := s.UpsertMetadata(context.Background(), third); err != nil {
		t.Fatal(err)
	}
	target, err = s.GetActor(context.Background(), canonical)
	if err != nil || target.WorkCount != 3 {
		t.Fatalf("合并后别名未生效: %d, %v", target.WorkCount, err)
	}
	_, total, err = s.ListActors(context.Background(), ActorFilter{})
	if err != nil || total != 1 {
		t.Fatalf("不应新建演员: %d, %v", total, err)
	}
	if err := s.SetActorAlias(context.Background(), canonical, "艺名", false); err != nil {
		t.Fatal(err)
	}
	target, err = s.GetActor(context.Background(), canonical)
	if err != nil || len(target.Aliases) != 0 {
		t.Fatalf("移除别名失败: %v, %v", target.Aliases, err)
	}
}
