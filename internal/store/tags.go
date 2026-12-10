package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/Felix2yu/fengyue/internal/model"
	tagnorm "github.com/Felix2yu/fengyue/internal/tags"
)

// maxMetadataTags 限制单个条目的标签数量，避免欧美长尾标签把详情页变成标签墙。
const maxMetadataTags = 30

// syncMetadataTags 用给定标签整体替换条目的关联，返回落库后的规范展示名。
func (s *Store) syncMetadataTags(ctx context.Context, metadataID int64, raw []string, region, source string) (model.StringList, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	labels, err := replaceMetadataTags(ctx, tx, metadataID, raw, region, source)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("保存标签失败: %w", err)
	}
	return labels, nil
}

// favoriteTagKey 是收藏标签的稳定键：改配置只换展示名，身份与关联都不变。
const favoriteTagKey = "system:favorite"

// replaceMetadataTags 先清空再按顺序重建关联；去重与截断都在这里完成。
func replaceMetadataTags(ctx context.Context, tx *sql.Tx, metadataID int64, raw []string, region, source string) (model.StringList, error) {
	// 系统标签由专用入口维护：刮削重写标签时不能把收藏一起抹掉。
	del := `DELETE FROM metadata_tags WHERE metadata_id=?`
	if source != "manual" {
		del += ` AND tag_id NOT IN (SELECT id FROM tags WHERE key LIKE 'system:%')`
	}
	if _, err := tx.ExecContext(ctx, del, metadataID); err != nil {
		return nil, fmt.Errorf("清理标签关联失败: %w", err)
	}
	scope := regionScope(region)
	seen := map[int64]bool{}
	labels := make(model.StringList, 0, len(raw))
	for _, name := range raw {
		if len(labels) >= maxMetadataTags {
			break
		}
		if strings.TrimSpace(name) == "" {
			continue
		}
		tagID, label, err := resolveTagID(ctx, tx, name, scope, source)
		if err != nil {
			return nil, err
		}
		if tagID == 0 || seen[tagID] {
			continue
		}
		seen[tagID] = true
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO metadata_tags(metadata_id,tag_id,source) VALUES(?,?,?)`,
			metadataID, tagID, source); err != nil {
			return nil, fmt.Errorf("关联标签失败: %w", err)
		}
		labels = append(labels, label)
	}
	return labels, nil
}

// resolveTagID 按「产地别名 → 全局别名 → 规范键 → 自动建档」的顺序解析标签。
func resolveTagID(ctx context.Context, tx *sql.Tx, raw, scope, source string) (int64, string, error) {
	normalized := tagnorm.Normalize(raw)
	if normalized == "" {
		return 0, "", nil
	}
	for _, sc := range scopes(scope) {
		var id int64
		var label string
		err := tx.QueryRowContext(ctx, `SELECT t.id,t.label_zh FROM tag_aliases a JOIN tags t ON t.id=a.tag_id
			WHERE a.norm_alias=? AND a.scope=?`, normalized, sc).Scan(&id, &label)
		if err == nil {
			return id, label, nil
		}
		if err != sql.ErrNoRows {
			return 0, "", fmt.Errorf("查询标签别名失败: %w", err)
		}
	}
	for _, sc := range scopes(scope) {
		var id int64
		var label string
		err := tx.QueryRowContext(ctx, `SELECT id,label_zh FROM tags WHERE key=?`, sc+":"+normalized).Scan(&id, &label)
		if err == nil {
			if err := insertTagAlias(ctx, tx, normalized, raw, scope, source, id); err != nil {
				return 0, "", err
			}
			return id, label, nil
		}
		if err != sql.ErrNoRows {
			return 0, "", fmt.Errorf("查询标签失败: %w", err)
		}
	}
	// 未命中：自动建档为 pending，原文先落到中文名，审核时再补规范译名。
	label := tagnorm.Display(raw)
	ts := now()
	res, err := tx.ExecContext(ctx, `INSERT INTO tags(key,label_zh,label_en,scope,status,created_at,updated_at)
		VALUES(?,?,'',?,'pending',?,?)`, scope+":"+normalized, label, scope, ts, ts)
	if err != nil {
		return 0, "", fmt.Errorf("创建标签失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, "", err
	}
	if err := insertTagAlias(ctx, tx, normalized, raw, scope, source, id); err != nil {
		return 0, "", err
	}
	return id, label, nil
}

func insertTagAlias(ctx context.Context, tx *sql.Tx, normalized, raw, scope, source string, tagID int64) error {
	_, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO tag_aliases(norm_alias,raw_alias,lang,scope,source,tag_id)
		VALUES(?,?,?,?,?,?)`, normalized, tagnorm.Display(raw), tagnorm.Lang(raw), scope, source, tagID)
	if err != nil {
		return fmt.Errorf("记录标签别名失败: %w", err)
	}
	return nil
}

// scopes 返回别名查找顺序：产地优先，global 兜底。
func scopes(scope string) []string {
	if scope == "" || scope == "global" {
		return []string{"global"}
	}
	return []string{scope, "global"}
}

// regionScope 把媒体库产地映射成标签作用域。
func regionScope(region string) string {
	switch region {
	case model.RegionJP, model.RegionCN, model.RegionWestern:
		return region
	default:
		return model.RegionJP
	}
}

// metadataTagLabels 读取条目的规范展示名，按标签创建顺序稳定输出。
func (s *Store) metadataTagLabels(ctx context.Context, metadataID int64) (model.StringList, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT t.label_zh FROM metadata_tags mt JOIN tags t ON t.id=mt.tag_id
		WHERE mt.metadata_id=? ORDER BY t.id`, metadataID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	labels := model.StringList{}
	for rows.Next() {
		var label string
		if err := rows.Scan(&label); err != nil {
			return nil, err
		}
		labels = append(labels, label)
	}
	return labels, rows.Err()
}

// attachMetadataTags 批量填充列表条目的标签，避免按行 N+1 查询。
func (s *Store) attachMetadataTags(ctx context.Context, items []model.Metadata) error {
	if len(items) == 0 {
		return nil
	}
	holders := make([]string, len(items))
	args := make([]any, len(items))
	for i := range items {
		holders[i] = "?"
		args[i] = items[i].ID
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT mt.metadata_id,t.label_zh FROM metadata_tags mt
		JOIN tags t ON t.id=mt.tag_id WHERE mt.metadata_id IN (`+strings.Join(holders, ",")+`) ORDER BY t.id`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	byID := map[int64]model.StringList{}
	for rows.Next() {
		var id int64
		var label string
		if err := rows.Scan(&id, &label); err != nil {
			return err
		}
		byID[id] = append(byID[id], label)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range items {
		if labels, ok := byID[items[i].ID]; ok {
			items[i].Tags = labels
		} else {
			items[i].Tags = model.StringList{}
		}
	}
	return nil
}

// tagSource 记录标签首次进入的来源；人工编辑优先标记为 manual。
func tagSource(m *model.Metadata) string {
	if m.FieldSources != nil {
		if source := m.FieldSources["tags"]; source != "" {
			return source
		}
	}
	return "auto"
}

// EnsureFavoriteTag 确保收藏标签存在且展示名与热配置一致，返回其 id。
// 收藏只是键固定的系统标签：改配置只换名字，条目关联不会丢。
func (s *Store) EnsureFavoriteTag(ctx context.Context, label string) (int64, error) {
	label = tagnorm.Display(label)
	if label == "" {
		label = "收藏"
	}
	var id int64
	var current string
	err := s.DB.QueryRowContext(ctx, `SELECT id,label_zh FROM tags WHERE key=?`, favoriteTagKey).Scan(&id, &current)
	if err != nil && err != sql.ErrNoRows {
		return 0, fmt.Errorf("查询收藏标签失败: %w", err)
	}
	if err == nil && current == label {
		return id, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if id == 0 {
		ts := now()
		res, err := tx.ExecContext(ctx, `INSERT INTO tags(key,label_zh,label_en,scope,status,created_at,updated_at)
			VALUES(?,?,'','global','active',?,?)`, favoriteTagKey, label, ts, ts)
		if err != nil {
			return 0, fmt.Errorf("创建收藏标签失败: %w", err)
		}
		if id, err = res.LastInsertId(); err != nil {
			return 0, err
		}
	} else if _, err := tx.ExecContext(ctx, `UPDATE tags SET label_zh=?,status='active',updated_at=? WHERE id=?`,
		label, now(), id); err != nil {
		return 0, fmt.Errorf("更新收藏标签失败: %w", err)
	}
	// 配置里的名字同时作为全局别名：手动写上这个名字也会落到收藏标签。
	if err := bindAliases(ctx, tx, id, "global", []string{label}, "favorite", false); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("保存收藏标签失败: %w", err)
	}
	return id, nil
}

// SetFavorite 挂载或卸载收藏标签。
func (s *Store) SetFavorite(ctx context.Context, metadataID int64, label string, on bool) error {
	tagID, err := s.EnsureFavoriteTag(ctx, label)
	if err != nil {
		return err
	}
	if on {
		_, err = s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO metadata_tags(metadata_id,tag_id,source) VALUES(?,?,'favorite')`,
			metadataID, tagID)
	} else {
		_, err = s.DB.ExecContext(ctx, `DELETE FROM metadata_tags WHERE metadata_id=? AND tag_id=?`, metadataID, tagID)
	}
	return err
}

// IsFavorite 判断条目是否挂了收藏标签。
func (s *Store) IsFavorite(ctx context.Context, metadataID int64) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM metadata_tags mt JOIN tags t ON t.id=mt.tag_id
		WHERE mt.metadata_id=? AND t.key=?`, metadataID, favoriteTagKey).Scan(&n)
	return n > 0, err
}
