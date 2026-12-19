package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/Felix2yu/fengyue/internal/apperr"
	"github.com/Felix2yu/fengyue/internal/model"
)

// StudioFilter 是厂牌列表的筛选条件。
type StudioFilter struct {
	Search string
	Limit  int
	Offset int
}

// resolveStudioName 把厂牌写法归一到已登记规范名；未登记则登记为新厂牌。
// 条目上的 studio 列始终是规范名，分类导航与合并才有稳定身份。
func (s *Store) resolveStudioName(ctx context.Context, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", nil
	}
	var canonical string
	err := s.DB.QueryRowContext(ctx, `SELECT name FROM studios WHERE name=? COLLATE NOCASE`, name).Scan(&canonical)
	if err == nil {
		return canonical, nil
	}
	if err != sql.ErrNoRows {
		return "", err
	}
	err = s.DB.QueryRowContext(ctx, `SELECT s.name FROM studios s, json_each(s.aliases) j
		WHERE trim(j.value)=? COLLATE NOCASE ORDER BY s.id ASC LIMIT 1`, name).Scan(&canonical)
	if err == nil {
		return canonical, nil
	}
	if err != sql.ErrNoRows {
		return "", err
	}
	ts := now()
	if _, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO studios(name,aliases,created_at,updated_at)
		VALUES(?,'[]',?,?)`, name, ts, ts); err != nil {
		return "", fmt.Errorf("登记厂牌失败: %w", err)
	}
	return name, nil
}

// ListStudios 返回厂牌规范名与挂载条目数，按挂载量降序。
func (s *Store) ListStudios(ctx context.Context, f StudioFilter) ([]model.Studio, int, error) {
	where := []string{"1=1"}
	args := []any{}
	if q := strings.TrimSpace(f.Search); q != "" {
		like := "%" + strings.ToLower(q) + "%"
		where = append(where, `(lower(s.name) LIKE ? OR lower(s.aliases) LIKE ?)`)
		args = append(args, like, like)
	}
	cond := strings.Join(where, " AND ")
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM studios s WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit, offset := f.Limit, f.Offset
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT s.id,s.name,s.aliases,s.created_at,s.updated_at,
		(SELECT count(*) FROM metadata m WHERE lower(m.studio)=lower(s.name))
		FROM studios s WHERE `+cond+`
		ORDER BY (SELECT count(*) FROM metadata m WHERE lower(m.studio)=lower(s.name)) DESC, s.name ASC
		LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]model.Studio, 0, limit)
	for rows.Next() {
		var st model.Studio
		if err := rows.Scan(&st.ID, &st.Name, &st.Aliases, &st.CreatedAt, &st.UpdatedAt, &st.Count); err != nil {
			return nil, 0, err
		}
		items = append(items, st)
	}
	return items, total, rows.Err()
}

// GetStudio 按 id 取厂牌。
func (s *Store) GetStudio(ctx context.Context, id int64) (*model.Studio, error) {
	var st model.Studio
	err := s.DB.QueryRowContext(ctx, `SELECT s.id,s.name,s.aliases,s.created_at,s.updated_at,
		(SELECT count(*) FROM metadata m WHERE lower(m.studio)=lower(s.name)) FROM studios s WHERE s.id=?`, id).
		Scan(&st.ID, &st.Name, &st.Aliases, &st.CreatedAt, &st.UpdatedAt, &st.Count)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &st, nil
}

// MergeStudios 把来源厂牌并入目标：条目上的规范名改写、别名吸收、来源行删除。
// 合并不可撤销，前端需要二次确认。
func (s *Store) MergeStudios(ctx context.Context, targetID, sourceID int64) error {
	if targetID == sourceID {
		return apperr.Errorf("目标与来源不能是同一厂牌")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var targetName, sourceName string
	var targetAliases, sourceAliases model.StringList
	if err := tx.QueryRowContext(ctx, `SELECT name,aliases FROM studios WHERE id=?`, targetID).
		Scan(&targetName, &targetAliases); err != nil {
		if err == sql.ErrNoRows {
			return apperr.Errorf("目标厂牌不存在")
		}
		return err
	}
	if err := tx.QueryRowContext(ctx, `SELECT name,aliases FROM studios WHERE id=?`, sourceID).
		Scan(&sourceName, &sourceAliases); err != nil {
		if err == sql.ErrNoRows {
			return apperr.Errorf("来源厂牌不存在")
		}
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE metadata SET studio=? WHERE lower(studio)=lower(?)`,
		targetName, sourceName); err != nil {
		return fmt.Errorf("改写条目厂牌失败: %w", err)
	}
	merged := append(model.StringList{}, targetAliases...)
	for _, name := range append(model.StringList{sourceName}, sourceAliases...) {
		merged = appendAliasUnique(merged, name)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE studios SET aliases=?,updated_at=? WHERE id=?`,
		merged, now(), targetID); err != nil {
		return fmt.Errorf("吸收来源厂牌别名失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM studios WHERE id=?`, sourceID); err != nil {
		return fmt.Errorf("删除来源厂牌失败: %w", err)
	}
	return tx.Commit()
}

// SetStudioAlias 增删厂牌别名；比较键已在别的厂牌名下时明确报错。
func (s *Store) SetStudioAlias(ctx context.Context, id int64, alias string, attach bool) error {
	alias = strings.TrimSpace(alias)
	if alias == "" {
		return apperr.Errorf("别名不能为空")
	}
	st, err := s.GetStudio(ctx, id)
	if err != nil || st == nil {
		return apperr.Errorf("厂牌不存在")
	}
	names := model.StringList{}
	for _, existing := range st.Aliases {
		if strings.EqualFold(existing, alias) {
			if attach {
				names = append(names, existing)
			}
			continue
		}
		names = append(names, existing)
	}
	if attach && !containsFold(names, alias) {
		var owner int64
		err := s.DB.QueryRowContext(ctx, `SELECT s.id FROM studios s, json_each(s.aliases) j
			WHERE trim(j.value)=? COLLATE NOCASE AND s.id<>? LIMIT 1`, alias, id).Scan(&owner)
		if err == nil {
			return apperr.Errorf("别名「%s」已被其他厂牌占用", alias)
		}
		if err != sql.ErrNoRows {
			return err
		}
		names = append(names, alias)
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE studios SET aliases=?,updated_at=? WHERE id=?`, names, now(), id)
	return err
}

// appendAliasUnique 大小写不敏感地追加别名，保持原有顺序。
func appendAliasUnique(list model.StringList, alias string) model.StringList {
	alias = strings.TrimSpace(alias)
	if alias == "" || containsFold(list, alias) {
		return list
	}
	return append(list, alias)
}
