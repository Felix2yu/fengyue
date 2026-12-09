package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/Felix2yu/fengyue/internal/model"
)

func TestMetadataWithoutNumberUsesTitleKey(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	first := &model.Metadata{
		Region: model.RegionCN, TitleKey: "cn:麻豆传媒", Title: "麻豆传媒", ContentType: "uncensored",
	}
	id, err := s.UpsertMetadata(ctx, first)
	if err != nil || id == 0 {
		t.Fatalf("upsert = %d, %v", id, err)
	}
	// 第二条国产条目同样没有番号，不能触发唯一约束冲突。
	second := &model.Metadata{
		Region: model.RegionCN, TitleKey: "cn:糖心", Title: "糖心", ContentType: "uncensored",
	}
	secondID, err := s.UpsertMetadata(ctx, second)
	if err != nil || secondID == id {
		t.Fatalf("第二条条目 = %d, %v", secondID, err)
	}

	got, err := s.GetMetadataByTitleKey(ctx, "cn:麻豆传媒")
	if err != nil || got == nil {
		t.Fatalf("按标题键查询 = %v, %v", got, err)
	}
	if got.Number != "" || got.Region != model.RegionCN {
		t.Fatalf("条目 = %+v", got)
	}
	if m, err := s.GetMetadataByNumber(ctx, ""); err != nil || m != nil {
		t.Fatalf("空番号应返回 nil: %v, %v", m, err)
	}

	// 同一标题键再次 upsert 是更新，不新建。
	first.Title = "麻豆传媒 新"
	if _, err := s.UpsertMetadata(ctx, first); err != nil {
		t.Fatal(err)
	}
	got, err = s.GetMetadataByTitleKey(ctx, "cn:麻豆传媒")
	if err != nil || got == nil || got.Title != "麻豆传媒 新" || got.ID != id {
		t.Fatalf("更新后 = %+v, %v", got, err)
	}

	// region 过滤只返回国产。
	items, total, err := s.ListMetadata(ctx, MetadataFilter{Region: model.RegionCN, Limit: 10})
	if err != nil || total != 2 || len(items) != 2 {
		t.Fatalf("按产地筛选 = %d / %d, %v", total, len(items), err)
	}
}

// legacyMetadataSchema 是 region/title_key 之前的表结构：number 整列唯一。
const legacyMetadataSchema = `
CREATE TABLE metadata (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  number TEXT NOT NULL COLLATE NOCASE UNIQUE,
  content_type TEXT NOT NULL DEFAULT 'unknown',
  title TEXT NOT NULL DEFAULT '',
  release_date TEXT NOT NULL DEFAULT '',
  studio TEXT NOT NULL DEFAULT '',
  publisher TEXT NOT NULL DEFAULT '',
  series TEXT NOT NULL DEFAULT '',
  director TEXT NOT NULL DEFAULT '',
  actors TEXT NOT NULL DEFAULT '[]',
  tags TEXT NOT NULL DEFAULT '[]',
  plot TEXT NOT NULL DEFAULT '',
  poster_url TEXT NOT NULL DEFAULT '',
  thumb_url TEXT NOT NULL DEFAULT '',
  fanart TEXT NOT NULL DEFAULT '[]',
  scores TEXT NOT NULL DEFAULT '{}',
  raw TEXT NOT NULL DEFAULT '{}',
  field_sources TEXT NOT NULL DEFAULT '{}',
  locked_fields TEXT NOT NULL DEFAULT '[]',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
`

func TestMigrateLegacyMetadata(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "fengyue.db")
	db, err := sql.Open("sqlite", "file:"+dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(legacyMetadataSchema); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO metadata(number,content_type,title,created_at,updated_at)
		VALUES('ABC-123','chinese','旧条目','now','now')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	s, err := Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	got, err := s.GetMetadataByNumber(context.Background(), "ABC-123")
	if err != nil || got == nil {
		t.Fatalf("迁移后查询 = %v, %v", got, err)
	}
	if got.Region != model.RegionCN || got.ContentType != "uncensored" {
		t.Fatalf("旧 chinese 行迁移 = %+v", got)
	}

	// 去掉整列唯一约束后，多条空番号可以共存。
	for _, key := range []string{"cn:甲", "cn:乙"} {
		if _, err := s.UpsertMetadata(context.Background(), &model.Metadata{
			Region: model.RegionCN, TitleKey: key, Title: key, ContentType: "uncensored",
		}); err != nil {
			t.Fatalf("插入 %s 失败: %v", key, err)
		}
	}
}
