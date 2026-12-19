package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/Felix2yu/fengyue/internal/apperr"
	"github.com/Felix2yu/fengyue/internal/model"
)

const cnKeywordCols = `id,keyword,kind,synonyms,enabled,created_at,updated_at`

func scanCNKeyword(row scanner) (*model.CNKeyword, error) {
	var k model.CNKeyword
	var enabled int
	if err := row.Scan(&k.ID, &k.Keyword, &k.Kind, &k.Synonyms, &enabled, &k.CreatedAt, &k.UpdatedAt); err != nil {
		return nil, err
	}
	k.Enabled = enabled != 0
	k.Kind = model.NormalizeKeywordKind(k.Kind)
	return &k, nil
}

// ListCNKeywords 返回全部国产关键词；enabledOnly 只取启用的条目供扫描使用。
func (s *Store) ListCNKeywords(ctx context.Context, enabledOnly bool) ([]model.CNKeyword, error) {
	query := `SELECT ` + cnKeywordCols + ` FROM cn_keywords`
	if enabledOnly {
		query += ` WHERE enabled=1`
	}
	query += ` ORDER BY keyword ASC`
	rows, err := s.DB.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.CNKeyword, 0, 16)
	for rows.Next() {
		item, err := scanCNKeyword(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *item)
	}
	return items, rows.Err()
}

// GetCNKeyword 按 id 取关键词。
func (s *Store) GetCNKeyword(ctx context.Context, id int64) (*model.CNKeyword, error) {
	item, err := scanCNKeyword(s.DB.QueryRowContext(ctx, `SELECT `+cnKeywordCols+` FROM cn_keywords WHERE id=?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return item, err
}

// SaveCNKeyword 按 id 更新，id 为 0 时按关键词创建。
func (s *Store) SaveCNKeyword(ctx context.Context, k *model.CNKeyword) (int64, error) {
	k.Keyword = strings.TrimSpace(k.Keyword)
	if k.Keyword == "" {
		return 0, apperr.Errorf("关键词不能为空")
	}
	k.Synonyms = normalizeSynonyms(k.Synonyms, k.Keyword)
	k.Kind = model.NormalizeKeywordKind(k.Kind)
	ts := now()
	if k.ID > 0 {
		_, err := s.DB.ExecContext(ctx, `UPDATE cn_keywords SET keyword=?,kind=?,synonyms=?,enabled=?,updated_at=? WHERE id=?`,
			k.Keyword, k.Kind, k.Synonyms, boolInt(k.Enabled), ts, k.ID)
		if err != nil {
			return 0, fmt.Errorf("保存关键词失败: %w", err)
		}
		k.UpdatedAt = ts
		return k.ID, nil
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT id FROM cn_keywords WHERE keyword=? COLLATE NOCASE`, k.Keyword).Scan(&k.ID); err == nil {
		return 0, apperr.Errorf("关键词「%s」已存在", k.Keyword)
	} else if err != sql.ErrNoRows {
		return 0, err
	}
	k.CreatedAt, k.UpdatedAt = ts, ts
	res, err := s.DB.ExecContext(ctx, `INSERT INTO cn_keywords(keyword,kind,synonyms,enabled,created_at,updated_at)
		VALUES(?,?,?,?,?,?)`, k.Keyword, k.Kind, k.Synonyms, boolInt(k.Enabled), ts, ts)
	if err != nil {
		return 0, fmt.Errorf("新增关键词失败: %w", err)
	}
	return res.LastInsertId()
}

// DeleteCNKeyword 删除关键词；已写进条目的标签保留。
func (s *Store) DeleteCNKeyword(ctx context.Context, id int64) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM cn_keywords WHERE id=?`, id); err != nil {
		return fmt.Errorf("删除关键词失败: %w", err)
	}
	return nil
}

// normalizeSynonyms 去空、去重，并剔除与关键词同名的同义词。
func normalizeSynonyms(synonyms model.StringList, keyword string) model.StringList {
	out := make(model.StringList, 0, len(synonyms))
	seen := map[string]bool{strings.ToLower(keyword): true}
	for _, raw := range synonyms {
		value := strings.TrimSpace(raw)
		if value == "" {
			continue
		}
		key := strings.ToLower(value)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, value)
	}
	return out
}
