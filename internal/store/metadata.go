package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/Felix2yu/fengyue/internal/model"
	tagnorm "github.com/Felix2yu/fengyue/internal/tags"
)

const metadataCols = `id,number,title_key,region,content_type,title,release_date,studio,publisher,series,director,
actors,plot,poster_url,thumb_url,fanart,scores,raw,field_sources,locked_fields,created_at,updated_at`

type scanner interface {
	Scan(dest ...any) error
}

func scanMetadata(row scanner) (*model.Metadata, error) {
	var m model.Metadata
	err := row.Scan(
		&m.ID, &m.Number, &m.TitleKey, &m.Region, &m.ContentType, &m.Title, &m.ReleaseDate, &m.Studio,
		&m.Publisher, &m.Series, &m.Director, &m.Actors, &m.Plot,
		&m.PosterURL, &m.ThumbURL, &m.Fanart, &m.Scores, &m.Raw, &m.FieldSources,
		&m.LockedFields, &m.CreatedAt, &m.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// MetadataFilter 是片库筛选条件。关联文件布尔条件为 True=至少一份具备，False=没有任何一份具备。
type MetadataFilter struct {
	Search      string
	Number      string
	Region      string
	ContentType string
	Actor       string
	Tag         string
	TagID       int64
	Studio      string
	Publisher   string
	Series      string
	Director    string
	LibraryID   int64
	Favorite    *bool
	Offset      int
	Limit       int
	Sort        string
	Order       string
	FavoriteTag string
}

// CategoryCount 是分类菜单的一项：值 + 挂载条目数。标签项额外带上规范词 id，供精确筛选。
type CategoryCount struct {
	ID    int64  `json:"id,omitempty"`
	Value string `json:"value"`
	Count int    `json:"count"`
}

// GetMetadata 按 id 取详情。
func (s *Store) GetMetadata(ctx context.Context, id int64) (*model.Metadata, error) {
	m, err := scanMetadata(s.DB.QueryRowContext(ctx, `SELECT `+metadataCols+` FROM metadata WHERE id=?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil || m == nil {
		return m, err
	}
	if m.Tags, err = s.metadataTagLabels(ctx, id); err != nil {
		return nil, err
	}
	return m, nil
}

// GetMetadataByNumber 按番号取条目（大小写不敏感）。空番号没有查询意义，直接返回 nil。
func (s *Store) GetMetadataByNumber(ctx context.Context, number string) (*model.Metadata, error) {
	number = strings.TrimSpace(number)
	if number == "" {
		return nil, nil
	}
	m, err := scanMetadata(s.DB.QueryRowContext(ctx, `SELECT `+metadataCols+` FROM metadata WHERE number=? COLLATE NOCASE`, number))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil || m == nil {
		return m, err
	}
	if m.Tags, err = s.metadataTagLabels(ctx, m.ID); err != nil {
		return nil, err
	}
	return m, nil
}

// GetMetadataByTitleKey 按标题键取条目，用于没有番号的国产/欧美片去重。
func (s *Store) GetMetadataByTitleKey(ctx context.Context, titleKey string) (*model.Metadata, error) {
	titleKey = strings.TrimSpace(titleKey)
	if titleKey == "" {
		return nil, nil
	}
	m, err := scanMetadata(s.DB.QueryRowContext(ctx, `SELECT `+metadataCols+` FROM metadata WHERE title_key=?`, titleKey))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil || m == nil {
		return m, err
	}
	if m.Tags, err = s.metadataTagLabels(ctx, m.ID); err != nil {
		return nil, err
	}
	return m, nil
}

// findExisting 按番号优先、标题键兜底查找已有条目。
func (s *Store) findExisting(ctx context.Context, m *model.Metadata) (*model.Metadata, error) {
	if m.Number != "" {
		return s.GetMetadataByNumber(ctx, m.Number)
	}
	return s.GetMetadataByTitleKey(ctx, m.TitleKey)
}

// UpsertMetadata 按番号（或标题键）创建或更新条目。仅更新可写字段，raw 始终刷新。
func (s *Store) UpsertMetadata(ctx context.Context, m *model.Metadata) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(m.Region) == "" {
		m.Region = model.RegionJP
	}
	existing, err := s.findExisting(ctx, m)
	if err != nil {
		return 0, err
	}
	if existing == nil {
		ts := now()
		m.CreatedAt, m.UpdatedAt = ts, ts
		res, err := s.DB.ExecContext(ctx, `INSERT INTO metadata(number,title_key,region,content_type,title,release_date,studio,publisher,series,
			director,actors,plot,poster_url,thumb_url,fanart,scores,raw,field_sources,locked_fields,created_at,updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			m.Number, m.TitleKey, m.Region, m.ContentType, m.Title, m.ReleaseDate, m.Studio, m.Publisher, m.Series,
			m.Director, m.Actors, m.Plot, m.PosterURL, m.ThumbURL, m.Fanart, m.Scores,
			m.Raw, m.FieldSources, m.LockedFields, m.CreatedAt, m.UpdatedAt)
		if err != nil {
			return 0, fmt.Errorf("创建条目失败: %w", err)
		}
		m.ID, err = res.LastInsertId()
		if err != nil {
			return 0, err
		}
		if m.Tags, err = s.syncMetadataTags(ctx, m.ID, m.Tags, m.Region, tagSource(m)); err != nil {
			return 0, err
		}
		if err := s.syncMetadataActors(ctx, m.ID, m.Actors); err != nil {
			return 0, fmt.Errorf("同步演员失败: %w", err)
		}
		return m.ID, nil
	}
	m.ID = existing.ID
	m.CreatedAt = existing.CreatedAt
	m.UpdatedAt = now()
	// 调用方没有加载标签（Tags 为 nil）时保留原值；显式空切片才会清空。
	if m.Tags == nil {
		m.Tags = existing.Tags
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE metadata SET title_key=?,region=?,content_type=?,title=?,release_date=?,studio=?,publisher=?,series=?,
		director=?,actors=?,plot=?,poster_url=?,thumb_url=?,fanart=?,scores=?,raw=?,field_sources=?,
		locked_fields=?,updated_at=? WHERE id=?`,
		m.TitleKey, m.Region, m.ContentType, m.Title, m.ReleaseDate, m.Studio, m.Publisher, m.Series, m.Director,
		m.Actors, m.Plot, m.PosterURL, m.ThumbURL, m.Fanart, m.Scores, m.Raw,
		m.FieldSources, m.LockedFields, m.UpdatedAt, m.ID)
	if err != nil {
		return 0, err
	}
	if m.Tags, err = s.syncMetadataTags(ctx, m.ID, m.Tags, m.Region, tagSource(m)); err != nil {
		return 0, err
	}
	if err := s.syncMetadataActors(ctx, m.ID, m.Actors); err != nil {
		return 0, fmt.Errorf("同步演员失败: %w", err)
	}
	return m.ID, nil
}

// UpdateMetadata 写回已有条目。
func (s *Store) UpdateMetadata(ctx context.Context, m *model.Metadata) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m.Tags == nil {
		tags, err := s.metadataTagLabels(ctx, m.ID)
		if err != nil {
			return err
		}
		m.Tags = tags
	}
	m.UpdatedAt = now()
	_, err := s.DB.ExecContext(ctx, `UPDATE metadata SET title_key=?,region=?,title=?,release_date=?,studio=?,publisher=?,series=?,director=?,
		actors=?,plot=?,poster_url=?,thumb_url=?,fanart=?,scores=?,raw=?,field_sources=?,
		locked_fields=?,updated_at=? WHERE id=?`,
		m.TitleKey, m.Region, m.Title, m.ReleaseDate, m.Studio, m.Publisher, m.Series, m.Director, m.Actors,
		m.Plot, m.PosterURL, m.ThumbURL, m.Fanart, m.Scores, m.Raw, m.FieldSources,
		m.LockedFields, m.UpdatedAt, m.ID)
	if err != nil {
		return err
	}
	if m.Tags, err = s.syncMetadataTags(ctx, m.ID, m.Tags, m.Region, tagSource(m)); err != nil {
		return err
	}
	return s.syncMetadataActors(ctx, m.ID, m.Actors)
}

// ApplyKeywordHits 合并关键词命中：标签走规范词关联，厂牌与演员写条目字段。
// 只改命中涉及的列，不刷新 updated_at：重复扫描不应打乱片库排序。
func (s *Store) ApplyKeywordHits(ctx context.Context, id int64, hits []model.KeywordHit) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(hits) == 0 {
		return false, nil
	}
	m, err := s.GetMetadata(ctx, id)
	if err != nil || m == nil {
		return false, err
	}
	add := make([]string, 0, len(hits))
	remove := []string{}
	studio := ""
	actors := append(model.StringList{}, m.Actors...)
	for _, hit := range hits {
		switch hit.Kind {
		case model.KeywordKindStudio:
			// 厂牌只在空值时补写：不覆盖外部来源已经抓到的值。
			if studio == "" && m.Studio == "" && hit.Add != "" {
				studio = hit.Add
			}
		case model.KeywordKindActor:
			if hit.Add != "" && !containsFold(actors, hit.Add) {
				actors = append(actors, hit.Add)
			}
		default:
			if hit.Add != "" {
				add = append(add, hit.Add)
			}
			remove = append(remove, hit.Remove...)
		}
	}
	before := strings.Join(m.Tags, "\x00")
	next := mergeTagNames(m.Tags, add, remove)
	labels, err := s.syncMetadataTags(ctx, id, next, m.Region, "keyword")
	if err != nil {
		return false, err
	}
	changed := strings.Join(labels, "\x00") != before
	if studio != "" || len(actors) != len(m.Actors) {
		newStudio := m.Studio
		if newStudio == "" {
			newStudio = studio
		}
		if _, err := s.DB.ExecContext(ctx, `UPDATE metadata SET studio=?,actors=? WHERE id=?`,
			newStudio, actors, id); err != nil {
			return false, fmt.Errorf("写回关键词字段失败: %w", err)
		}
		changed = true
	}
	return changed, nil
}

// mergeTagNames 把 add 并入现有标签、按 remove 剔掉别名，保持原有顺序并去重。
func mergeTagNames(existing, add, remove []string) model.StringList {
	drop := make(map[string]bool, len(remove))
	for _, tag := range remove {
		if key := tagnorm.Normalize(tag); key != "" {
			drop[key] = true
		}
	}
	next := make(model.StringList, 0, len(existing)+len(add))
	seen := make(map[string]bool, len(existing)+len(add))
	for _, tag := range existing {
		key := tagnorm.Normalize(tag)
		if key == "" || drop[key] || seen[key] {
			continue
		}
		seen[key] = true
		next = append(next, tag)
	}
	for _, tag := range add {
		key := tagnorm.Normalize(tag)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		next = append(next, tag)
	}
	return next
}

// containsFold 判断字符串列表是否已含某个值（大小写与空白不敏感）。
func containsFold(list []string, value string) bool {
	for _, item := range list {
		if strings.EqualFold(strings.TrimSpace(item), strings.TrimSpace(value)) {
			return true
		}
	}
	return false
}

// SetMetadataRegion 把条目对齐到所在媒体库的片区。
// 只改产地列，不刷新 updated_at：重复扫描不应把整个片库的排序打乱。
func (s *Store) SetMetadataRegion(ctx context.Context, id int64, region string) error {
	if region == "" {
		region = model.RegionJP
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE metadata SET region=? WHERE id=?`, region, id)
	return err
}

// ListMetadata 返回分页条目。
func (s *Store) ListMetadata(ctx context.Context, f MetadataFilter) ([]model.Metadata, int, error) {
	where := []string{"1=1"}
	args := []any{}
	if f.Search != "" {
		where = append(where, `(lower(number) LIKE ? OR lower(title) LIKE ? OR lower(actors) LIKE ?)`)
		like := "%" + strings.ToLower(f.Search) + "%"
		args = append(args, like, like, like)
	}
	if f.Number != "" {
		where = append(where, `number=? COLLATE NOCASE`)
		args = append(args, f.Number)
	}
	if f.Region != "" {
		where = append(where, `region=?`)
		args = append(args, f.Region)
	}
	if f.ContentType != "" {
		where = append(where, `content_type=?`)
		args = append(args, f.ContentType)
	}
	if f.Actor != "" {
		where = append(where, `instr(lower(actors), lower(?))>0`)
		args = append(args, f.Actor)
	}
	// 分类菜单点选后是精确筛选（tag_id）；输入框里的标签是跨规范名与别名的模糊搜索。
	if f.TagID > 0 {
		where = append(where, `EXISTS(SELECT 1 FROM metadata_tags mt WHERE mt.metadata_id=m.id AND mt.tag_id=?)`)
		args = append(args, f.TagID)
	}
	if f.Tag != "" {
		like := "%" + strings.ToLower(f.Tag) + "%"
		normalized := "%" + tagnorm.Normalize(f.Tag) + "%"
		where = append(where, `EXISTS(SELECT 1 FROM metadata_tags mt JOIN tags t ON t.id=mt.tag_id
			WHERE mt.metadata_id=m.id AND (lower(t.label_zh) LIKE ? OR lower(t.label_en) LIKE ?
			OR EXISTS(SELECT 1 FROM tag_aliases ta WHERE ta.tag_id=t.id AND ta.norm_alias LIKE ?)))`)
		args = append(args, like, like, normalized)
	}
	for _, pair := range []struct {
		value string
		expr  string
	}{
		{f.Studio, `lower(studio)=lower(?)`},
		{f.Publisher, `lower(publisher)=lower(?)`},
		{f.Series, `lower(series)=lower(?)`},
		{f.Director, `lower(director)=lower(?)`},
	} {
		if pair.value != "" {
			where = append(where, pair.expr)
			args = append(args, pair.value)
		}
	}
	if f.LibraryID > 0 {
		where = append(where, `EXISTS(SELECT 1 FROM media_files mf WHERE mf.metadata_id=m.id AND mf.library_id=?)`)
		args = append(args, f.LibraryID)
	}
	if f.Favorite != nil && f.FavoriteTag != "" {
		if *f.Favorite {
			where = append(where, `EXISTS(SELECT 1 FROM metadata_user_tags mut JOIN user_tags ut ON ut.id=mut.tag_id WHERE mut.metadata_id=m.id AND ut.name=?)`)
		} else {
			where = append(where, `NOT EXISTS(SELECT 1 FROM metadata_user_tags mut JOIN user_tags ut ON ut.id=mut.tag_id WHERE mut.metadata_id=m.id AND ut.name=?)`)
		}
		args = append(args, f.FavoriteTag)
	}
	cond := strings.Join(where, " AND ")
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM metadata m WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	order := map[string]string{
		"updated_at": "m.updated_at", "created_at": "m.created_at", "number": "m.number",
		"title": "m.title", "release_date": "m.release_date", "score": "m.scores",
	}
	col, ok := order[f.Sort]
	if !ok {
		col = "m.updated_at"
	}
	dir := "DESC"
	if strings.EqualFold(f.Order, "asc") {
		dir = "ASC"
	}
	limit, offset := f.Limit, f.Offset
	if limit <= 0 {
		limit = 24
	}
	if limit > 200 {
		limit = 200
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+prefixCols(metadataCols, "m")+` FROM metadata m WHERE `+cond+` ORDER BY `+col+` `+dir+`, m.id `+dir+` LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	items := make([]model.Metadata, 0, limit)
	for rows.Next() {
		m, err := scanMetadata(rows)
		if err != nil {
			return nil, 0, errors.Join(err, rows.Close())
		}
		items = append(items, *m)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, errors.Join(err, rows.Close())
	}
	// 连接池只有一条连接：必须先关闭结果集，才能再查标签。
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	if err := s.attachMetadataTags(ctx, items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ListCategories 聚合分类菜单：片商/发行商/系列/导演直接分组，
// 演员走实体表，标签走规范词关联表。空值不计入。
func (s *Store) ListCategories(ctx context.Context) (map[string][]CategoryCount, error) {
	out := map[string][]CategoryCount{
		"studio": {}, "publisher": {}, "series": {}, "director": {},
		"actor": {}, "tag": {},
	}
	for _, col := range []string{"studio", "publisher", "series", "director"} {
		rows, err := s.DB.QueryContext(ctx, `SELECT `+col+`, count(*) FROM metadata
			WHERE `+col+`<>'' GROUP BY lower(`+col+`) ORDER BY count(*) DESC, `+col+` ASC`)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var c CategoryCount
			if err := rows.Scan(&c.Value, &c.Count); err != nil {
				return nil, errors.Join(err, rows.Close())
			}
			out[col] = append(out[col], c)
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}
	// 演员走 actor 实体：合并后的作品归到同一人，别名也能作为入口。
	actorQuery := `SELECT a.name, count(DISTINCT ma.metadata_id) FROM actors a
		JOIN metadata_actors ma ON ma.actor_id=a.id GROUP BY lower(a.name)
		ORDER BY count(DISTINCT ma.metadata_id) DESC, a.name ASC`
	var actorCount int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM actors`).Scan(&actorCount); err == nil && actorCount == 0 {
		actorQuery = `SELECT j.value, count(DISTINCT m.id) FROM metadata m, json_each(m.actors) j
			WHERE trim(j.value)<>'' GROUP BY lower(j.value)
			ORDER BY count(DISTINCT m.id) DESC, j.value ASC`
	}
	rows, err := s.DB.QueryContext(ctx, actorQuery)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var c CategoryCount
		if err := rows.Scan(&c.Value, &c.Count); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		out["actor"] = append(out["actor"], c)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	// 只有审核通过的规范词进入导航；pending 仍可在详情页看到与筛选。
	rows, err = s.DB.QueryContext(ctx, `SELECT t.id,t.label_zh,count(DISTINCT mt.metadata_id)
		FROM tags t JOIN metadata_tags mt ON mt.tag_id=t.id
		WHERE t.status='active'
		GROUP BY t.id ORDER BY count(DISTINCT mt.metadata_id) DESC, t.label_zh ASC`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var c CategoryCount
		if err := rows.Scan(&c.ID, &c.Value, &c.Count); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		out["tag"] = append(out["tag"], c)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return out, nil
}

func prefixCols(cols, prefix string) string {
	parts := strings.Split(cols, ",")
	for i := range parts {
		parts[i] = prefix + "." + strings.TrimSpace(parts[i])
	}
	return strings.Join(parts, ",")
}

// DeleteMetadata 删除条目并解除文件关联；文件本身保留。
func (s *Store) DeleteMetadata(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM metadata WHERE id=?`, id)
	return err
}

// MergeMetadata 把来源条目的关系迁到目标条目并删除来源。
func (s *Store) MergeMetadata(ctx context.Context, targetID, sourceID int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE media_files SET metadata_id=? WHERE metadata_id=?`, targetID, sourceID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO comments(metadata_id,body,created_at,updated_at)
		SELECT ?,body,created_at,updated_at FROM comments WHERE metadata_id=?`, targetID, sourceID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO metadata_user_tags(metadata_id,tag_id)
		SELECT ?,tag_id FROM metadata_user_tags WHERE metadata_id=?`, targetID, sourceID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO metadata_tags(metadata_id,tag_id,source)
		SELECT ?,tag_id,source FROM metadata_tags WHERE metadata_id=?`, targetID, sourceID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM metadata_tags WHERE metadata_id=?`, sourceID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM comments WHERE metadata_id=?`, sourceID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM metadata_user_tags WHERE metadata_id=?`, sourceID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM metadata WHERE id=?`, sourceID); err != nil {
		return err
	}
	return tx.Commit()
}

// Tags 返回条目的用户标签。
func (s *Store) TagsForMetadata(ctx context.Context, id int64) ([]model.UserTag, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT ut.id,ut.name FROM user_tags ut JOIN metadata_user_tags mut ON mut.tag_id=ut.id WHERE mut.metadata_id=? ORDER BY ut.name`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.UserTag{}
	for rows.Next() {
		var t model.UserTag
		if err := rows.Scan(&t.ID, &t.Name); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SetMetadataTag 挂载或卸载用户标签。
func (s *Store) SetMetadataTag(ctx context.Context, metadataID int64, tagName string, attach bool) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO user_tags(name) VALUES(?)`, tagName); err != nil {
		return err
	}
	var tagID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM user_tags WHERE name=?`, tagName).Scan(&tagID); err != nil {
		return err
	}
	if attach {
		_, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO metadata_user_tags(metadata_id,tag_id) VALUES(?,?)`, metadataID, tagID)
	} else {
		_, err = tx.ExecContext(ctx, `DELETE FROM metadata_user_tags WHERE metadata_id=? AND tag_id=?`, metadataID, tagID)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// Comments 返回条目评论。
func (s *Store) Comments(ctx context.Context, metadataID int64) ([]model.Comment, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,metadata_id,body,created_at,updated_at FROM comments WHERE metadata_id=? ORDER BY created_at`, metadataID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Comment{}
	for rows.Next() {
		var c model.Comment
		if err := rows.Scan(&c.ID, &c.MetadataID, &c.Body, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// AddComment 新建评论。
func (s *Store) AddComment(ctx context.Context, metadataID int64, body string) (int64, error) {
	ts := now()
	res, err := s.DB.ExecContext(ctx, `INSERT INTO comments(metadata_id,body,created_at,updated_at) VALUES(?,?,?,?)`, metadataID, body, ts, ts)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateComment 修改评论（正文未变时不刷新时间）。
func (s *Store) UpdateComment(ctx context.Context, id int64, body string) error {
	var current string
	if err := s.DB.QueryRowContext(ctx, `SELECT body FROM comments WHERE id=?`, id).Scan(&current); err != nil {
		return err
	}
	if current == body {
		return nil
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE comments SET body=?,updated_at=? WHERE id=?`, body, now(), id)
	return err
}

// DeleteComment 删除评论。
func (s *Store) DeleteComment(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM comments WHERE id=?`, id)
	return err
}
