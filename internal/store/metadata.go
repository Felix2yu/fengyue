package store

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/Felix2yu/fengyue/internal/model"
)

const metadataCols = `id,number,content_type,title,release_date,studio,publisher,series,director,
actors,tags,plot,poster_url,thumb_url,fanart,scores,raw,field_sources,locked_fields,created_at,updated_at`

type scanner interface {
	Scan(dest ...any) error
}

func scanMetadata(row scanner) (*model.Metadata, error) {
	var m model.Metadata
	err := row.Scan(
		&m.ID, &m.Number, &m.ContentType, &m.Title, &m.ReleaseDate, &m.Studio,
		&m.Publisher, &m.Series, &m.Director, &m.Actors, &m.Tags, &m.Plot,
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
	ContentType string
	Actor       string
	Tag         string
	LibraryID   int64
	Favorite    *bool
	Offset      int
	Limit       int
	Sort        string
	Order       string
	FavoriteTag string
}

// GetMetadata 按 id 取详情。
func (s *Store) GetMetadata(id int64) (*model.Metadata, error) {
	m, err := scanMetadata(s.DB.QueryRow(`SELECT `+metadataCols+` FROM metadata WHERE id=?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return m, err
}

// GetMetadataByNumber 按番号取条目（大小写不敏感）。
func (s *Store) GetMetadataByNumber(number string) (*model.Metadata, error) {
	m, err := scanMetadata(s.DB.QueryRow(`SELECT `+metadataCols+` FROM metadata WHERE number=? COLLATE NOCASE`, number))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return m, err
}

// UpsertMetadata 按番号创建或更新条目。仅更新可写字段，raw 始终刷新。
func (s *Store) UpsertMetadata(m *model.Metadata) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, err := s.GetMetadataByNumber(m.Number)
	if err != nil {
		return 0, err
	}
	if existing == nil {
		ts := now()
		m.CreatedAt, m.UpdatedAt = ts, ts
		res, err := s.DB.Exec(`INSERT INTO metadata(number,content_type,title,release_date,studio,publisher,series,
			director,actors,tags,plot,poster_url,thumb_url,fanart,scores,raw,field_sources,locked_fields,created_at,updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			m.Number, m.ContentType, m.Title, m.ReleaseDate, m.Studio, m.Publisher, m.Series,
			m.Director, m.Actors, m.Tags, m.Plot, m.PosterURL, m.ThumbURL, m.Fanart, m.Scores,
			m.Raw, m.FieldSources, m.LockedFields, m.CreatedAt, m.UpdatedAt)
		if err != nil {
			return 0, fmt.Errorf("创建条目失败: %w", err)
		}
		m.ID, err = res.LastInsertId()
		return m.ID, err
	}
	m.ID = existing.ID
	m.CreatedAt = existing.CreatedAt
	m.UpdatedAt = now()
	_, err = s.DB.Exec(`UPDATE metadata SET content_type=?,title=?,release_date=?,studio=?,publisher=?,series=?,
		director=?,actors=?,tags=?,plot=?,poster_url=?,thumb_url=?,fanart=?,scores=?,raw=?,field_sources=?,
		locked_fields=?,updated_at=? WHERE id=?`,
		m.ContentType, m.Title, m.ReleaseDate, m.Studio, m.Publisher, m.Series, m.Director,
		m.Actors, m.Tags, m.Plot, m.PosterURL, m.ThumbURL, m.Fanart, m.Scores, m.Raw,
		m.FieldSources, m.LockedFields, m.UpdatedAt, m.ID)
	return m.ID, err
}

// UpdateMetadata 写回已有条目。
func (s *Store) UpdateMetadata(m *model.Metadata) error {
	m.UpdatedAt = now()
	_, err := s.DB.Exec(`UPDATE metadata SET title=?,release_date=?,studio=?,publisher=?,series=?,director=?,
		actors=?,tags=?,plot=?,poster_url=?,thumb_url=?,fanart=?,scores=?,raw=?,field_sources=?,
		locked_fields=?,updated_at=? WHERE id=?`,
		m.Title, m.ReleaseDate, m.Studio, m.Publisher, m.Series, m.Director, m.Actors, m.Tags,
		m.Plot, m.PosterURL, m.ThumbURL, m.Fanart, m.Scores, m.Raw, m.FieldSources,
		m.LockedFields, m.UpdatedAt, m.ID)
	return err
}

// ListMetadata 返回分页条目。
func (s *Store) ListMetadata(f MetadataFilter) ([]model.Metadata, int, error) {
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
	if f.ContentType != "" {
		where = append(where, `content_type=?`)
		args = append(args, f.ContentType)
	}
	if f.Actor != "" {
		where = append(where, `instr(lower(actors), lower(?))>0`)
		args = append(args, f.Actor)
	}
	if f.Tag != "" {
		where = append(where, `instr(lower(tags), lower(?))>0`)
		args = append(args, f.Tag)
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
	if err := s.DB.QueryRow(`SELECT count(*) FROM metadata m WHERE `+cond, args...).Scan(&total); err != nil {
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
	rows, err := s.DB.Query(`SELECT `+prefixCols(metadataCols, "m")+` FROM metadata m WHERE `+cond+` ORDER BY `+col+` `+dir+`, m.id `+dir+` LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]model.Metadata, 0, limit)
	for rows.Next() {
		m, err := scanMetadata(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, *m)
	}
	return items, total, rows.Err()
}

func prefixCols(cols, prefix string) string {
	parts := strings.Split(cols, ",")
	for i := range parts {
		parts[i] = prefix + "." + strings.TrimSpace(parts[i])
	}
	return strings.Join(parts, ",")
}

// DeleteMetadata 删除条目并解除文件关联；文件本身保留。
func (s *Store) DeleteMetadata(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM metadata WHERE id=?`, id)
	return err
}

// MergeMetadata 把来源条目的关系迁到目标条目并删除来源。
func (s *Store) MergeMetadata(targetID, sourceID int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE media_files SET metadata_id=? WHERE metadata_id=?`, targetID, sourceID); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT OR IGNORE INTO comments(metadata_id,body,created_at,updated_at)
		SELECT ?,body,created_at,updated_at FROM comments WHERE metadata_id=?`, targetID, sourceID); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT OR IGNORE INTO metadata_user_tags(metadata_id,tag_id)
		SELECT ?,tag_id FROM metadata_user_tags WHERE metadata_id=?`, targetID, sourceID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM comments WHERE metadata_id=?`, sourceID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM metadata_user_tags WHERE metadata_id=?`, sourceID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM metadata WHERE id=?`, sourceID); err != nil {
		return err
	}
	return tx.Commit()
}

// Tags 返回条目的用户标签。
func (s *Store) TagsForMetadata(id int64) ([]model.UserTag, error) {
	rows, err := s.DB.Query(`SELECT ut.id,ut.name FROM user_tags ut JOIN metadata_user_tags mut ON mut.tag_id=ut.id WHERE mut.metadata_id=? ORDER BY ut.name`, id)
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
func (s *Store) SetMetadataTag(metadataID int64, tagName string, attach bool) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT OR IGNORE INTO user_tags(name) VALUES(?)`, tagName); err != nil {
		return err
	}
	var tagID int64
	if err := tx.QueryRow(`SELECT id FROM user_tags WHERE name=?`, tagName).Scan(&tagID); err != nil {
		return err
	}
	if attach {
		_, err = tx.Exec(`INSERT OR IGNORE INTO metadata_user_tags(metadata_id,tag_id) VALUES(?,?)`, metadataID, tagID)
	} else {
		_, err = tx.Exec(`DELETE FROM metadata_user_tags WHERE metadata_id=? AND tag_id=?`, metadataID, tagID)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// ListUserTags 返回全部用户标签及挂载数。
func (s *Store) ListUserTags() ([]map[string]any, error) {
	rows, err := s.DB.Query(`SELECT ut.id,ut.name,count(mut.metadata_id) FROM user_tags ut
		LEFT JOIN metadata_user_tags mut ON mut.tag_id=ut.id GROUP BY ut.id ORDER BY ut.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, count int64
		var name string
		if err := rows.Scan(&id, &name, &count); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "name": name, "count": count})
	}
	return out, rows.Err()
}

// Comments 返回条目评论。
func (s *Store) Comments(metadataID int64) ([]model.Comment, error) {
	rows, err := s.DB.Query(`SELECT id,metadata_id,body,created_at,updated_at FROM comments WHERE metadata_id=? ORDER BY created_at`, metadataID)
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
func (s *Store) AddComment(metadataID int64, body string) (int64, error) {
	ts := now()
	res, err := s.DB.Exec(`INSERT INTO comments(metadata_id,body,created_at,updated_at) VALUES(?,?,?,?)`, metadataID, body, ts, ts)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateComment 修改评论（正文未变时不刷新时间）。
func (s *Store) UpdateComment(id int64, body string) error {
	var current string
	if err := s.DB.QueryRow(`SELECT body FROM comments WHERE id=?`, id).Scan(&current); err != nil {
		return err
	}
	if current == body {
		return nil
	}
	_, err := s.DB.Exec(`UPDATE comments SET body=?,updated_at=? WHERE id=?`, body, now(), id)
	return err
}

// DeleteComment 删除评论。
func (s *Store) DeleteComment(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM comments WHERE id=?`, id)
	return err
}
