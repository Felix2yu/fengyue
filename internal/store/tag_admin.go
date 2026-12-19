package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/Felix2yu/fengyue/internal/apperr"
	"github.com/Felix2yu/fengyue/internal/model"
	tagnorm "github.com/Felix2yu/fengyue/internal/tags"
)

// TagFilter 是标签管理列表的筛选条件。
type TagFilter struct {
	Status string
	Scope  string
	Search string
	Limit  int
	Offset int
}

const tagCols = `t.id,t.key,t.label_zh,t.label_en,t.scope,t.status,t.created_at,t.updated_at`

// ListTags 返回标签管理列表：待审核排在前面，同组按挂载量从多到少。
func (s *Store) ListTags(ctx context.Context, f TagFilter) ([]model.Tag, int, error) {
	where := []string{"1=1"}
	args := []any{}
	if f.Status != "" {
		where = append(where, "t.status=?")
		args = append(args, f.Status)
	}
	if f.Scope != "" {
		where = append(where, "t.scope=?")
		args = append(args, f.Scope)
	}
	if q := strings.TrimSpace(f.Search); q != "" {
		like := "%" + strings.ToLower(q) + "%"
		normalized := "%" + tagnorm.Normalize(q) + "%"
		where = append(where, `(lower(t.label_zh) LIKE ? OR lower(t.label_en) LIKE ?
			OR EXISTS(SELECT 1 FROM tag_aliases ta WHERE ta.tag_id=t.id AND ta.norm_alias LIKE ?))`)
		args = append(args, like, like, normalized)
	}
	cond := strings.Join(where, " AND ")
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM tags t WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit, offset := f.Limit, f.Offset
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+tagCols+`,count(mt.metadata_id) FROM tags t
		LEFT JOIN metadata_tags mt ON mt.tag_id=t.id WHERE `+cond+`
		GROUP BY t.id
		ORDER BY CASE t.status WHEN 'pending' THEN 0 ELSE 1 END, count(mt.metadata_id) DESC, t.label_zh ASC
		LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	items := make([]model.Tag, 0, limit)
	for rows.Next() {
		var t model.Tag
		if err := rows.Scan(&t.ID, &t.Key, &t.LabelZH, &t.LabelEN, &t.Scope, &t.Status,
			&t.CreatedAt, &t.UpdatedAt, &t.Count); err != nil {
			return nil, 0, errors.Join(err, rows.Close())
		}
		items = append(items, t)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, errors.Join(err, rows.Close())
	}
	// 连接池只有一条连接：先关闭结果集再补别名。
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	if err := s.attachTagAliases(ctx, items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// GetTag 按 id 取标签及全部别名。
func (s *Store) GetTag(ctx context.Context, id int64) (*model.Tag, error) {
	var t model.Tag
	err := s.DB.QueryRowContext(ctx, `SELECT `+tagCols+`,
		(SELECT count(*) FROM metadata_tags mt WHERE mt.tag_id=t.id) FROM tags t WHERE t.id=?`, id).
		Scan(&t.ID, &t.Key, &t.LabelZH, &t.LabelEN, &t.Scope, &t.Status, &t.CreatedAt, &t.UpdatedAt, &t.Count)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if t.Aliases, err = s.tagAliasList(ctx, id); err != nil {
		return nil, err
	}
	return &t, nil
}

// CreateTag 新建规范词并绑定别名。人工建档即为已审核，不需要再过 pending。
func (s *Store) CreateTag(ctx context.Context, t *model.Tag, aliases []string) (int64, error) {
	label := tagnorm.Display(t.LabelZH)
	if label == "" {
		return 0, apperr.Errorf("中文名不能为空")
	}
	scope := normalizeTagScope(t.Scope)
	status := t.Status
	if status == "" {
		status = model.TagStatusActive
	}
	if !validTagStatus(status) {
		return 0, apperr.Errorf("未知的标签状态: %s", status)
	}
	labelEN := tagnorm.Display(t.LabelEN)
	names := append([]string{}, aliases...)
	names = append(names, label)
	if labelEN != "" {
		names = append(names, labelEN)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	id, err := insertTag(ctx, tx, scope, label, labelEN, status)
	if err != nil {
		return 0, err
	}
	if err := bindAliases(ctx, tx, id, scope, names, "manual", true); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("创建标签失败: %w", err)
	}
	return id, nil
}

// UpdateTag 改规范名、英文名与状态。改名时旧中文名保留为别名，
// 之后再次解析旧写法仍命中同一条，不会重复建档。
func (s *Store) UpdateTag(ctx context.Context, t *model.Tag) error {
	label := tagnorm.Display(t.LabelZH)
	if label == "" {
		return apperr.Errorf("中文名不能为空")
	}
	scope := normalizeTagScope(t.Scope)
	status := t.Status
	if status == "" {
		status = model.TagStatusActive
	}
	if !validTagStatus(status) {
		return apperr.Errorf("未知的标签状态: %s", status)
	}
	labelEN := tagnorm.Display(t.LabelEN)
	key := scope + ":" + tagnorm.Normalize(label)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var oldLabel string
	if err := tx.QueryRowContext(ctx, `SELECT label_zh FROM tags WHERE id=?`, t.ID).Scan(&oldLabel); err != nil {
		if err == sql.ErrNoRows {
			return apperr.Errorf("标签不存在")
		}
		return err
	}
	var other int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM tags WHERE key=? AND id<>?`, key, t.ID).Scan(&other); err == nil {
		return apperr.Errorf("标签「%s」已存在，请改用合并", label)
	} else if err != sql.ErrNoRows {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tags SET key=?,label_zh=?,label_en=?,scope=?,status=?,updated_at=? WHERE id=?`,
		key, label, labelEN, scope, status, now(), t.ID); err != nil {
		return fmt.Errorf("更新标签失败: %w", err)
	}
	names := []string{label}
	if labelEN != "" {
		names = append(names, labelEN)
	}
	if err := bindAliases(ctx, tx, t.ID, scope, names, "manual", true); err != nil {
		return err
	}
	if oldLabel != "" && oldLabel != label {
		// 旧名与其他标签的别名撞车时保留既有归属，不阻断本次改名。
		if err := bindAliases(ctx, tx, t.ID, scope, []string{oldLabel}, "rename", false); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// MergeTags 把 source 并入 target：改写条目关联、吸收别名、删除源规范词。
// 不做重定向表：关联合并之后源标签已经不存在，解析会直接落到目标标签上。
func (s *Store) MergeTags(ctx context.Context, sourceID, targetID int64) error {
	if sourceID == targetID {
		return apperr.Errorf("不能把标签合并到自己")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var sourceLabel, targetScope string
	if err := tx.QueryRowContext(ctx, `SELECT label_zh FROM tags WHERE id=?`, sourceID).
		Scan(&sourceLabel); err != nil {
		if err == sql.ErrNoRows {
			return apperr.Errorf("源标签不存在")
		}
		return err
	}
	if err := tx.QueryRowContext(ctx, `SELECT scope FROM tags WHERE id=?`, targetID).Scan(&targetScope); err != nil {
		if err == sql.ErrNoRows {
			return apperr.Errorf("目标标签不存在")
		}
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO metadata_tags(metadata_id,tag_id,source)
		SELECT metadata_id,?,source FROM metadata_tags WHERE tag_id=?`, targetID, sourceID); err != nil {
		return fmt.Errorf("改写标签关联失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM metadata_tags WHERE tag_id=?`, sourceID); err != nil {
		return fmt.Errorf("清理源标签关联失败: %w", err)
	}
	// 别名整体迁移；目标已占用同一比较键的行留在源标签上，随后一并删除。
	if _, err := tx.ExecContext(ctx, `UPDATE OR IGNORE tag_aliases SET tag_id=? WHERE tag_id=?`, targetID, sourceID); err != nil {
		return fmt.Errorf("迁移标签别名失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM tag_aliases WHERE tag_id=?`, sourceID); err != nil {
		return fmt.Errorf("清理源标签别名失败: %w", err)
	}
	// 源规范名落到目标别名，之后再次解析不会再建一条。
	if err := bindAliases(ctx, tx, targetID, targetScope, []string{sourceLabel}, "merge", false); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM tags WHERE id=?`, sourceID); err != nil {
		return fmt.Errorf("删除源标签失败: %w", err)
	}
	return tx.Commit()
}

// AttachTagAlias 给标签追加别名；比较键已被其他标签占用时明确报错。
func (s *Store) AttachTagAlias(ctx context.Context, id int64, alias string) error {
	raw := tagnorm.Display(alias)
	if raw == "" {
		return apperr.Errorf("别名不能为空")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var scope string
	if err := tx.QueryRowContext(ctx, `SELECT scope FROM tags WHERE id=?`, id).Scan(&scope); err != nil {
		if err == sql.ErrNoRows {
			return apperr.Errorf("标签不存在")
		}
		return err
	}
	if err := bindAliases(ctx, tx, id, scope, []string{raw}, "manual", true); err != nil {
		return err
	}
	return tx.Commit()
}

// DetachTagAlias 解除别名。规范名本身仍能通过 tags.key 命中，删掉不会丢标签。
func (s *Store) DetachTagAlias(ctx context.Context, id int64, alias string) error {
	normalized := tagnorm.Normalize(alias)
	if normalized == "" {
		return apperr.Errorf("别名不能为空")
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM tag_aliases WHERE tag_id=? AND norm_alias=?`, id, normalized); err != nil {
		return fmt.Errorf("删除别名失败: %w", err)
	}
	return nil
}

// SplitTag 从源标签拆出新的规范词：迁移指定别名与指定条目的关联，源标签其余部分保持不动。
// 典型场景是自动建档把两个语义揉进了一条，人工把它们分开。
func (s *Store) SplitTag(ctx context.Context, sourceID int64, t *model.Tag, aliases []string, metadataIDs []int64) (int64, error) {
	label := tagnorm.Display(t.LabelZH)
	if label == "" {
		return 0, apperr.Errorf("中文名不能为空")
	}
	labelEN := tagnorm.Display(t.LabelEN)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var sourceScope string
	if err := tx.QueryRowContext(ctx, `SELECT scope FROM tags WHERE id=?`, sourceID).Scan(&sourceScope); err != nil {
		if err == sql.ErrNoRows {
			return 0, apperr.Errorf("源标签不存在")
		}
		return 0, err
	}
	scope := normalizeTagScope(t.Scope)
	if strings.TrimSpace(t.Scope) == "" {
		scope = sourceScope
	}
	newID, err := insertTag(ctx, tx, scope, label, labelEN, model.TagStatusActive)
	if err != nil {
		return 0, err
	}
	names := append([]string{}, aliases...)
	names = append(names, label)
	if labelEN != "" {
		names = append(names, labelEN)
	}
	// 先把要迁走的写法从源标签上解除，再绑到新标签，避免同一比较键仍被源占用。
	for _, name := range names {
		normalized := tagnorm.Normalize(name)
		if normalized == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM tag_aliases WHERE tag_id=? AND norm_alias=?`,
			sourceID, normalized); err != nil {
			return 0, fmt.Errorf("迁移标签别名失败: %w", err)
		}
	}
	if err := bindAliases(ctx, tx, newID, scope, names, "split", false); err != nil {
		return 0, err
	}
	for _, metadataID := range metadataIDs {
		if metadataID <= 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO metadata_tags(metadata_id,tag_id,source)
			SELECT metadata_id,?,source FROM metadata_tags WHERE metadata_id=? AND tag_id=?`,
			newID, metadataID, sourceID); err != nil {
			return 0, fmt.Errorf("迁移条目关联失败: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM metadata_tags WHERE metadata_id=? AND tag_id=?`,
			metadataID, sourceID); err != nil {
			return 0, fmt.Errorf("清理源标签关联失败: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("拆分标签失败: %w", err)
	}
	return newID, nil
}

// CountTagsByStatus 统计指定状态的标签数量，分类页据此提示待审核数量。
func (s *Store) CountTagsByStatus(ctx context.Context, status string) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM tags WHERE status=?`, status).Scan(&n)
	return n, err
}

// insertTag 校验 key 唯一后写入一条规范词。
func insertTag(ctx context.Context, tx *sql.Tx, scope, labelZH, labelEN, status string) (int64, error) {
	key := scope + ":" + tagnorm.Normalize(labelZH)
	var existing int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM tags WHERE key=?`, key).Scan(&existing)
	if err == nil {
		return 0, apperr.Errorf("标签「%s」已存在", labelZH)
	}
	if err != sql.ErrNoRows {
		return 0, err
	}
	ts := now()
	res, err := tx.ExecContext(ctx, `INSERT INTO tags(key,label_zh,label_en,scope,status,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?)`, key, labelZH, labelEN, scope, status, ts, ts)
	if err != nil {
		return 0, fmt.Errorf("创建标签失败: %w", err)
	}
	return res.LastInsertId()
}

// bindAliases 把一批写法绑定到标签。strict 时撞车即报错，否则静默跳过。
func bindAliases(ctx context.Context, tx *sql.Tx, tagID int64, scope string, aliases []string, source string, strict bool) error {
	for _, raw := range aliases {
		display := tagnorm.Display(raw)
		normalized := tagnorm.Normalize(display)
		if normalized == "" {
			continue
		}
		var owner int64
		err := tx.QueryRowContext(ctx, `SELECT tag_id FROM tag_aliases WHERE norm_alias=? AND scope=?`,
			normalized, scope).Scan(&owner)
		switch {
		case err == nil:
			if owner != tagID && strict {
				return apperr.Errorf("别名「%s」已被其他标签占用", display)
			}
			continue
		case err != sql.ErrNoRows:
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO tag_aliases(norm_alias,raw_alias,lang,scope,source,tag_id)
			VALUES(?,?,?,?,?,?)`, normalized, display, tagnorm.Lang(display), scope, source, tagID); err != nil {
			return fmt.Errorf("绑定别名失败: %w", err)
		}
	}
	return nil
}

// attachTagAliases 批量填充列表条目的别名，避免逐行查询。
func (s *Store) attachTagAliases(ctx context.Context, items []model.Tag) error {
	if len(items) == 0 {
		return nil
	}
	holders := make([]string, len(items))
	args := make([]any, len(items))
	index := make(map[int64]int, len(items))
	for i := range items {
		holders[i] = "?"
		args[i] = items[i].ID
		index[items[i].ID] = i
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT tag_id,raw_alias FROM tag_aliases
		WHERE tag_id IN (`+strings.Join(holders, ",")+`) ORDER BY tag_id, id`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var alias string
		if err := rows.Scan(&id, &alias); err != nil {
			return err
		}
		if i, ok := index[id]; ok {
			items[i].Aliases = append(items[i].Aliases, alias)
		}
	}
	return rows.Err()
}

// tagAliasList 按标签取别名原文，按写入顺序稳定输出。
func (s *Store) tagAliasList(ctx context.Context, id int64) (model.StringList, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT raw_alias FROM tag_aliases WHERE tag_id=? ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := model.StringList{}
	for rows.Next() {
		var alias string
		if err := rows.Scan(&alias); err != nil {
			return nil, err
		}
		out = append(out, alias)
	}
	return out, rows.Err()
}

// normalizeTagScope 把入参收敛到已知作用域，缺省为全局。
func normalizeTagScope(scope string) string {
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case model.RegionJP, model.RegionCN, model.RegionWestern:
		return strings.ToLower(strings.TrimSpace(scope))
	default:
		return "global"
	}
}

func validTagStatus(status string) bool {
	switch status {
	case model.TagStatusPending, model.TagStatusActive, model.TagStatusHidden:
		return true
	default:
		return false
	}
}
