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

// replaceMetadataTags 先清空再按顺序重建关联；去重与截断都在这里完成。
func replaceMetadataTags(ctx context.Context, tx *sql.Tx, metadataID int64, raw []string, region, source string) (model.StringList, error) {
	if _, err := tx.ExecContext(ctx, `DELETE FROM metadata_tags WHERE metadata_id=?`, metadataID); err != nil {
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
