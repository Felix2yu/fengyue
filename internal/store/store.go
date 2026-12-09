// Package store 是 SQLite 单一数据源。所有写操作经短事务，读操作使用只读连接。
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Felix2yu/fengyue/internal/config"
	_ "modernc.org/sqlite"
)

// Store 持有数据库连接与数据目录。
type Store struct {
	DB      *sql.DB
	DataDir string
	DBPath  string
	mu      sync.Mutex
}

// Open 打开（必要时创建）数据库并执行幂等迁移。
func Open(ctx context.Context, dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建数据目录失败: %w", err)
	}
	dbPath := filepath.Join(dataDir, "fengyue.db")
	dsn := "file:" + filepath.ToSlash(dbPath) + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	s := &Store{DB: db, DataDir: dataDir, DBPath: dbPath}
	if err := s.migrate(ctx); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return s, nil
}

func (s *Store) Close() error { return s.DB.Close() }

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.DB.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("数据库迁移失败: %w", err)
	}
	// CREATE TABLE IF NOT EXISTS 不会给既有库补列，按列信息幂等升级。
	libCols, err := tableColumns(ctx, s.DB, "libraries")
	if err != nil {
		return err
	}
	if !libCols["target_root"] {
		if _, err := s.DB.ExecContext(ctx, `ALTER TABLE libraries ADD COLUMN target_root TEXT NOT NULL DEFAULT ''`); err != nil {
			return fmt.Errorf("迁移整理目标位置失败: %w", err)
		}
	}
	// 库级产地：老库默认日本，新库在建档时选择。
	if !libCols["region"] {
		if _, err := s.DB.ExecContext(ctx, `ALTER TABLE libraries ADD COLUMN region TEXT NOT NULL DEFAULT 'jp'`); err != nil {
			return fmt.Errorf("迁移媒体库产地失败: %w", err)
		}
	}
	return s.migrateMetadata(ctx)
}

// migrateMetadata 给历史库补 region/title_key 并解除 number 的整列唯一约束：
// 国产与部分欧美条目没有番号，多行空 number 不能互相冲突，唯一性改为部分索引。
func (s *Store) migrateMetadata(ctx context.Context) error {
	cols, err := tableColumns(ctx, s.DB, "metadata")
	if err != nil {
		return err
	}
	if !cols["region"] || !cols["title_key"] {
		if err := s.rebuildMetadata(ctx); err != nil {
			return err
		}
	}
	if _, err := s.DB.ExecContext(ctx, `
CREATE INDEX IF NOT EXISTS idx_metadata_updated ON metadata(updated_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS idx_metadata_number ON metadata(number) WHERE number<>'';
CREATE UNIQUE INDEX IF NOT EXISTS idx_metadata_title_key ON metadata(title_key) WHERE title_key<>'';`); err != nil {
		return fmt.Errorf("创建条目索引失败: %w", err)
	}
	return nil
}

func (s *Store) rebuildMetadata(ctx context.Context) error {
	// 重建表：SQLite 无法删除列级 UNIQUE，只能新建表搬迁数据。
	statements := []string{
		`CREATE TABLE metadata_rebuild (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	number TEXT NOT NULL DEFAULT '' COLLATE NOCASE,
	title_key TEXT NOT NULL DEFAULT '',
	region TEXT NOT NULL DEFAULT 'jp',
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
)`,
		`INSERT INTO metadata_rebuild(id,number,title_key,region,content_type,title,release_date,studio,
	publisher,series,director,actors,tags,plot,poster_url,thumb_url,fanart,scores,raw,field_sources,
	locked_fields,created_at,updated_at)
	SELECT id,number,'',
	CASE content_type WHEN 'chinese' THEN 'cn' WHEN 'western' THEN 'western' ELSE 'jp' END,
	CASE content_type WHEN 'chinese' THEN 'uncensored' WHEN 'western' THEN 'uncensored' ELSE content_type END,
	title,release_date,studio,publisher,series,director,actors,tags,plot,poster_url,thumb_url,fanart,
	scores,raw,field_sources,locked_fields,created_at,updated_at
	FROM metadata`,
		`DROP TABLE metadata`,
		`ALTER TABLE metadata_rebuild RENAME TO metadata`,
	}
	// 外键在重建期间必须关闭：metadata 被 media_files / comments 等表引用。
	if _, err := s.DB.ExecContext(ctx, `PRAGMA foreign_keys=OFF`); err != nil {
		return fmt.Errorf("关闭外键检查失败: %w", err)
	}
	defer func() { _, _ = s.DB.ExecContext(ctx, `PRAGMA foreign_keys=ON`) }()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开始条目表迁移失败: %w", err)
	}
	for _, stmt := range statements {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return errors.Join(fmt.Errorf("迁移条目表失败: %w", err), tx.Rollback())
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交条目表迁移失败: %w", err)
	}
	return nil
}

func tableColumns(ctx context.Context, db *sql.DB, table string) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return nil, fmt.Errorf("检查 %s 表结构失败: %w", table, err)
	}
	defer rows.Close()
	cols := map[string]bool{}
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt any
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return nil, fmt.Errorf("读取 %s 表结构失败: %w", table, err)
		}
		cols[name] = true
	}
	return cols, rows.Err()
}

const schema = `
CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS metadata (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  number TEXT NOT NULL DEFAULT '' COLLATE NOCASE,
  title_key TEXT NOT NULL DEFAULT '',
  region TEXT NOT NULL DEFAULT 'jp',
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
CREATE TABLE IF NOT EXISTS libraries (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  root_path TEXT NOT NULL UNIQUE,
  target_root TEXT NOT NULL DEFAULT '',
  region TEXT NOT NULL DEFAULT 'jp',
  templates TEXT NOT NULL DEFAULT '{}',
  move_mode TEXT NOT NULL DEFAULT 'move',
  automation TEXT NOT NULL DEFAULT 'register',
  auto_organize INTEGER NOT NULL DEFAULT 0,
  write_nfo INTEGER NOT NULL DEFAULT 1,
  copy_resources INTEGER NOT NULL DEFAULT 1,
  skip_patterns TEXT NOT NULL DEFAULT '[]',
  trailer_pattern TEXT NOT NULL DEFAULT '',
  min_file_size INTEGER NOT NULL DEFAULT 0,
  subtitle_extensions TEXT NOT NULL DEFAULT '[]',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS media_files (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  path TEXT NOT NULL UNIQUE,
  library_id INTEGER NOT NULL REFERENCES libraries(id) ON DELETE CASCADE,
  metadata_id INTEGER REFERENCES metadata(id) ON DELETE SET NULL,
  size INTEGER NOT NULL DEFAULT 0,
  definition TEXT NOT NULL DEFAULT '',
  mosaic TEXT NOT NULL DEFAULT '',
  has_subtitle INTEGER NOT NULL DEFAULT 0,
  has_subtitle_in_name INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_media_metadata ON media_files(metadata_id);
CREATE INDEX IF NOT EXISTS idx_media_library ON media_files(library_id);
CREATE TABLE IF NOT EXISTS resources (
  url TEXT PRIMARY KEY,
  file_path TEXT NOT NULL,
  mime_type TEXT NOT NULL DEFAULT '',
  content_hash TEXT NOT NULL,
  meta TEXT NOT NULL DEFAULT '{}',
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_resource_hash ON resources(content_hash);
CREATE TABLE IF NOT EXISTS tasks (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  type TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'pending',
  priority INTEGER NOT NULL DEFAULT 0,
  attempts INTEGER NOT NULL DEFAULT 0,
  payload TEXT NOT NULL DEFAULT '{}',
  result TEXT NOT NULL DEFAULT '{}',
  error TEXT NOT NULL DEFAULT '',
  parent_id INTEGER,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  started_at TEXT NOT NULL DEFAULT '',
  finished_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_task_status ON tasks(status, priority DESC, id);
CREATE TABLE IF NOT EXISTS task_logs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
  level TEXT NOT NULL DEFAULT 'info',
  text TEXT NOT NULL,
  at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS feeds (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  url TEXT NOT NULL UNIQUE,
  interval_min INTEGER NOT NULL DEFAULT 360,
  auto_scrape INTEGER NOT NULL DEFAULT 0,
  content_type TEXT NOT NULL DEFAULT 'unknown',
  enabled INTEGER NOT NULL DEFAULT 1,
  last_fetch TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS feed_items (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  feed_id INTEGER NOT NULL REFERENCES feeds(id) ON DELETE CASCADE,
  item_key TEXT NOT NULL,
  number TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL DEFAULT '',
  url TEXT NOT NULL DEFAULT '',
  published TEXT NOT NULL DEFAULT '',
  scraped INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  UNIQUE(feed_id, item_key)
);
CREATE TABLE IF NOT EXISTS schedules (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  cron TEXT NOT NULL,
  task_type TEXT NOT NULL,
  payload TEXT NOT NULL DEFAULT '{}',
  enabled INTEGER NOT NULL DEFAULT 1,
  next_run TEXT NOT NULL DEFAULT '',
  last_run TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS comments (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  metadata_id INTEGER NOT NULL REFERENCES metadata(id) ON DELETE CASCADE,
  body TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS user_tags (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL UNIQUE
);
CREATE TABLE IF NOT EXISTS cn_keywords (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  keyword TEXT NOT NULL COLLATE NOCASE UNIQUE,
  synonyms TEXT NOT NULL DEFAULT '[]',
  enabled INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS metadata_user_tags (
  metadata_id INTEGER NOT NULL REFERENCES metadata(id) ON DELETE CASCADE,
  tag_id INTEGER NOT NULL REFERENCES user_tags(id) ON DELETE CASCADE,
  PRIMARY KEY(metadata_id, tag_id)
);
CREATE INDEX IF NOT EXISTS idx_metadata_updated ON metadata(updated_at DESC);
-- 无番号的国产/欧美条目共用空 number，唯一性只能落在非空值上。
-- 这两个索引在迁移后再建：历史库还没有 title_key 列。
CREATE TABLE IF NOT EXISTS actors (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL COLLATE NOCASE UNIQUE,
  aliases TEXT NOT NULL DEFAULT '[]',
  poster_url TEXT NOT NULL DEFAULT '',
  bio TEXT NOT NULL DEFAULT '',
  birth_date TEXT NOT NULL DEFAULT '',
  gender TEXT NOT NULL DEFAULT '',
  raw TEXT NOT NULL DEFAULT '{}',
  field_sources TEXT NOT NULL DEFAULT '{}',
  locked_fields TEXT NOT NULL DEFAULT '[]',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  scraped_at TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS metadata_actors (
  metadata_id INTEGER NOT NULL REFERENCES metadata(id) ON DELETE CASCADE,
  actor_id INTEGER NOT NULL REFERENCES actors(id) ON DELETE CASCADE,
  PRIMARY KEY(metadata_id, actor_id)
);
CREATE INDEX IF NOT EXISTS idx_metadata_actors_actor ON metadata_actors(actor_id);
CREATE TABLE IF NOT EXISTS actor_user_tags (
  actor_id INTEGER NOT NULL REFERENCES actors(id) ON DELETE CASCADE,
  tag_id INTEGER NOT NULL REFERENCES user_tags(id) ON DELETE CASCADE,
  PRIMARY KEY(actor_id, tag_id)
);
CREATE TABLE IF NOT EXISTS thumbnails (
  metadata_id INTEGER PRIMARY KEY REFERENCES metadata(id) ON DELETE CASCADE,
  source_key TEXT NOT NULL,
  file_path TEXT NOT NULL,
  mime_type TEXT NOT NULL DEFAULT 'image/webp',
  width INTEGER NOT NULL DEFAULT 0,
  height INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS library_scan_state (
  library_id INTEGER PRIMARY KEY REFERENCES libraries(id) ON DELETE CASCADE,
  signature TEXT NOT NULL DEFAULT '',
  last_activity_at TEXT NOT NULL DEFAULT '',
  last_check_at TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS app_logs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  level TEXT NOT NULL DEFAULT 'info',
  source TEXT NOT NULL DEFAULT 'api',
  message TEXT NOT NULL,
  task_id INTEGER,
  at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_app_logs_at ON app_logs(id DESC);
`

func nowNano() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

// GetSettings 读取热配置。
func (s *Store) GetSettings(ctx context.Context) (config.Settings, error) {
	var raw string
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key='hot'`).Scan(&raw)
	if err == sql.ErrNoRows {
		return config.DefaultSettings(), nil
	}
	if err != nil {
		return config.Settings{}, fmt.Errorf("读取热配置失败: %w", err)
	}
	return config.DecodeSettings([]byte(raw))
}

// SaveSettings 整体保存热配置。
func (s *Store) SaveSettings(ctx context.Context, cfg config.Settings) error {
	cfg.Normalize()
	b, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("序列化热配置失败: %w", err)
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO settings(key,value) VALUES('hot',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, string(b))
	return err
}

// PatchSettings 只合并顶层键，未知键保留。
func (s *Store) PatchSettings(ctx context.Context, patch map[string]any) (config.Settings, error) {
	cfg, err := s.GetSettings(ctx)
	if err != nil {
		return cfg, err
	}
	current, err := json.Marshal(cfg)
	if err != nil {
		return cfg, err
	}
	var merged map[string]any
	if err := json.Unmarshal(current, &merged); err != nil {
		return cfg, err
	}
	for k, v := range patch {
		merged[k] = v
	}
	b, err := json.Marshal(merged)
	if err != nil {
		return cfg, err
	}
	cfg, err = config.DecodeSettings(b)
	if err != nil {
		return cfg, err
	}
	return cfg, s.SaveSettings(ctx, cfg)
}
