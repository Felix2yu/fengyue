package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/Felix2yu/fengyue/internal/apperr"
	"github.com/Felix2yu/fengyue/internal/model"
)

const actorCols = `id,name,aliases,poster_url,bio,birth_date,gender,raw,field_sources,locked_fields,created_at,updated_at,scraped_at`

func scanActor(row scanner) (*model.Actor, error) {
	var a model.Actor
	err := row.Scan(&a.ID, &a.Name, &a.Aliases, &a.PosterURL, &a.Bio, &a.BirthDate, &a.Gender,
		&a.Raw, &a.FieldSources, &a.LockedFields, &a.CreatedAt, &a.UpdatedAt, &a.ScrapedAt)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// SyncMetadataActors 把一条影片的演员名单落成 actor 实体 + 关联。
// 名单可被后续刮削改写：先删旧关联再建新关联，actor 行本身不删（可能别的影片还挂着）。
func (s *Store) SyncMetadataActors(ctx context.Context, metadataID int64, names []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.syncMetadataActors(ctx, metadataID, names)
}

// syncMetadataActors 供已持有 s.mu 的 metadata 写入路径调用。
func (s *Store) syncMetadataActors(ctx context.Context, metadataID int64, names []string) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM metadata_actors WHERE metadata_id=?`, metadataID); err != nil {
		return err
	}
	seenName := map[string]bool{}
	seenActor := map[int64]bool{}
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" || seenName[strings.ToLower(name)] {
			continue
		}
		seenName[strings.ToLower(name)] = true
		id, err := s.findActorByNameOrAlias(ctx, name)
		if err != nil {
			return err
		}
		if id == 0 {
			ts := now()
			res, err := s.DB.ExecContext(ctx, `INSERT INTO actors(name,created_at,updated_at) VALUES(?,?,?)`, name, ts, ts)
			if err != nil {
				return err
			}
			id, err = res.LastInsertId()
			if err != nil {
				return err
			}
		}
		if seenActor[id] {
			continue
		}
		seenActor[id] = true
		if _, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO metadata_actors(metadata_id,actor_id) VALUES(?,?)`, metadataID, id); err != nil {
			return err
		}
	}
	return nil
}

// findActorByNameOrAlias 优先按主名精确匹配，再按别名查找；别名冲突时取 id 最小的演员，
// 保证同一艺名始终归到同一个人。返回 0 表示库中还没有该演员。
func (s *Store) findActorByNameOrAlias(ctx context.Context, name string) (int64, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM actors WHERE name=? COLLATE NOCASE ORDER BY id ASC LIMIT 1`, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if err != sql.ErrNoRows {
		return 0, err
	}
	err = s.DB.QueryRowContext(ctx, `SELECT a.id FROM actors a, json_each(a.aliases) j
		WHERE trim(j.value)=? COLLATE NOCASE ORDER BY a.id ASC LIMIT 1`, name).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return id, err
}

type ActorFilter struct {
	Search string
	Tag    string
	Offset int
	Limit  int
	Sort   string
	Order  string
}

func (s *Store) ListActors(ctx context.Context, f ActorFilter) ([]model.Actor, int, error) {
	where := []string{"1=1"}
	args := []any{}
	if f.Search != "" {
		where = append(where, `(lower(a.name) LIKE ? OR instr(lower(a.aliases), lower(?))>0)`)
		like := "%" + strings.ToLower(f.Search) + "%"
		args = append(args, like, like)
	}
	if f.Tag != "" {
		where = append(where, `EXISTS(SELECT 1 FROM actor_tags at JOIN tags t ON t.id=at.tag_id
			WHERE at.actor_id=a.id AND (t.label_zh=? COLLATE NOCASE OR t.label_en=? COLLATE NOCASE))`)
		args = append(args, f.Tag, f.Tag)
	}
	cond := strings.Join(where, " AND ")
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM actors a WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	order := map[string]string{
		"name": "a.name", "updated_at": "a.updated_at", "created_at": "a.created_at",
		"work_count": `(SELECT count(*) FROM metadata_actors ma WHERE ma.actor_id=a.id)`,
	}
	col, ok := order[f.Sort]
	if !ok {
		col = "a.name"
	}
	dir := "ASC"
	if strings.EqualFold(f.Order, "desc") {
		dir = "DESC"
	}
	limit, offset := f.Limit, f.Offset
	if limit <= 0 {
		limit = 24
	}
	if limit > 200 {
		limit = 200
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+prefixCols(actorCols, "a")+`,
		(SELECT count(*) FROM metadata_actors ma WHERE ma.actor_id=a.id) AS work_count
		FROM actors a WHERE `+cond+` ORDER BY `+col+` `+dir+`, a.id ASC LIMIT ? OFFSET ?`,
		append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]model.Actor, 0, limit)
	for rows.Next() {
		var a model.Actor
		if err := rows.Scan(&a.ID, &a.Name, &a.Aliases, &a.PosterURL, &a.Bio, &a.BirthDate, &a.Gender,
			&a.Raw, &a.FieldSources, &a.LockedFields, &a.CreatedAt, &a.UpdatedAt, &a.ScrapedAt, &a.WorkCount); err != nil {
			return nil, 0, err
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := s.attachActorTags(ctx, out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func (s *Store) attachActorTags(ctx context.Context, actors []model.Actor) error {
	for i := range actors {
		tags, err := s.ActorTags(ctx, actors[i].ID)
		if err != nil {
			return err
		}
		actors[i].UserTags = tags
	}
	return nil
}

// ActorTags 返回演员挂载的规范标签；ID 是标签 id，Name 是中文规范名。
func (s *Store) ActorTags(ctx context.Context, id int64) ([]model.UserTag, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT t.id,t.label_zh FROM tags t JOIN actor_tags at ON at.tag_id=t.id
		WHERE at.actor_id=? ORDER BY t.label_zh`, id)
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

func (s *Store) GetActor(ctx context.Context, id int64) (*model.Actor, error) {
	var a model.Actor
	err := s.DB.QueryRowContext(ctx, `SELECT `+prefixCols(actorCols, "a")+`,
		(SELECT count(*) FROM metadata_actors ma WHERE ma.actor_id=a.id)
		FROM actors a WHERE a.id=?`, id).Scan(
		&a.ID, &a.Name, &a.Aliases, &a.PosterURL, &a.Bio, &a.BirthDate, &a.Gender,
		&a.Raw, &a.FieldSources, &a.LockedFields, &a.CreatedAt, &a.UpdatedAt, &a.ScrapedAt, &a.WorkCount)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	tags, err := s.ActorTags(ctx, id)
	if err != nil {
		return nil, err
	}
	a.UserTags = tags
	return &a, nil
}

// FindActor 按主名或别名定位演员，供建档查重等外部调用。
func (s *Store) FindActor(ctx context.Context, name string) (*model.Actor, error) {
	id, err := s.findActorByNameOrAlias(ctx, name)
	if err != nil || id == 0 {
		return nil, err
	}
	return s.GetActor(ctx, id)
}

func (s *Store) GetActorByName(ctx context.Context, name string) (*model.Actor, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM actors WHERE name=? COLLATE NOCASE`, strings.TrimSpace(name)).Scan(&id)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.GetActor(ctx, id)
}

// ActorWorks 返回该演员关联的影片条目，供演员详情展示作品。
func (s *Store) ActorWorks(ctx context.Context, actorID int64, limit int) ([]model.Metadata, int, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM metadata_actors WHERE actor_id=?`, actorID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+prefixCols(metadataCols, "m")+` FROM metadata m
		JOIN metadata_actors ma ON ma.metadata_id=m.id WHERE ma.actor_id=?
		ORDER BY m.updated_at DESC, m.id DESC LIMIT ?`, actorID, limit)
	if err != nil {
		return nil, 0, err
	}
	out := []model.Metadata{}
	for rows.Next() {
		m, err := scanMetadata(rows)
		if err != nil {
			return nil, 0, errors.Join(err, rows.Close())
		}
		out = append(out, *m)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, errors.Join(err, rows.Close())
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	if err := s.attachMetadataTags(ctx, out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func (s *Store) UpsertActor(ctx context.Context, a *model.Actor, fields map[string]any, sources model.StringMap) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, err := s.GetActorByName(ctx, a.Name)
	if err != nil {
		return err
	}
	ts := now()
	if existing == nil {
		a.CreatedAt, a.UpdatedAt = ts, ts
		res, err := s.DB.ExecContext(ctx, `INSERT INTO actors(name,aliases,poster_url,bio,birth_date,gender,raw,field_sources,locked_fields,created_at,updated_at,scraped_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, a.Name, a.Aliases, a.PosterURL, a.Bio, a.BirthDate, a.Gender,
			a.Raw, a.FieldSources, a.LockedFields, a.CreatedAt, a.UpdatedAt, a.ScrapedAt)
		if err != nil {
			return fmt.Errorf("创建演员失败: %w", err)
		}
		a.ID, err = res.LastInsertId()
		return err
	}
	a.ID = existing.ID
	a.CreatedAt = existing.CreatedAt
	a.UpdatedAt = ts
	_, err = s.DB.ExecContext(ctx, `UPDATE actors SET aliases=?,poster_url=?,bio=?,birth_date=?,gender=?,raw=?,field_sources=?,
		locked_fields=?,scraped_at=?,updated_at=? WHERE id=?`, a.Aliases, a.PosterURL, a.Bio, a.BirthDate,
		a.Gender, a.Raw, a.FieldSources, a.LockedFields, a.ScrapedAt, a.UpdatedAt, a.ID)
	return err
}

func (s *Store) PatchActor(ctx context.Context, a *model.Actor, fields map[string]any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, value := range fields {
		switch key {
		case "name":
			a.Name = model.String(value)
		case "aliases":
			a.Aliases = model.List(value)
		case "poster_url":
			a.PosterURL = model.String(value)
		case "bio":
			a.Bio = model.String(value)
		case "birth_date":
			a.BirthDate = model.String(value)
		case "gender":
			a.Gender = model.String(value)
		}
	}
	a.UpdatedAt = now()
	_, err := s.DB.ExecContext(ctx, `UPDATE actors SET name=?,aliases=?,poster_url=?,bio=?,birth_date=?,gender=?,updated_at=? WHERE id=?`,
		a.Name, a.Aliases, a.PosterURL, a.Bio, a.BirthDate, a.Gender, a.UpdatedAt, a.ID)
	return err
}

// MergeActor 把来源演员的作品关联、用户标签、别名与缺失资料迁到目标，再删除来源行。
// 来源主名会并入目标别名，之后刮削遇到该名字会命中目标演员。
func (s *Store) MergeActor(ctx context.Context, targetID, sourceID int64) error {
	if targetID == sourceID {
		return apperr.Errorf("目标与来源不能是同一演员")
	}
	target, err := s.GetActor(ctx, targetID)
	if err != nil || target == nil {
		return apperr.Errorf("目标演员不存在")
	}
	source, err := s.GetActor(ctx, sourceID)
	if err != nil || source == nil {
		return apperr.Errorf("来源演员不存在")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO metadata_actors(metadata_id,actor_id)
		SELECT metadata_id,? FROM metadata_actors WHERE actor_id=?`, targetID, sourceID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO actor_tags(actor_id,tag_id)
		SELECT ?,tag_id FROM actor_tags WHERE actor_id=?`, targetID, sourceID); err != nil {
		return err
	}
	aliases := append(model.StringList{}, target.Aliases...)
	for _, name := range append(model.StringList{source.Name}, source.Aliases...) {
		name = strings.TrimSpace(name)
		if name == "" || strings.EqualFold(name, target.Name) {
			continue
		}
		duplicate := false
		for _, existing := range aliases {
			if strings.EqualFold(existing, name) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			aliases = append(aliases, name)
		}
	}
	if target.PosterURL == "" {
		target.PosterURL = source.PosterURL
	}
	if target.Bio == "" {
		target.Bio = source.Bio
	}
	if target.BirthDate == "" {
		target.BirthDate = source.BirthDate
	}
	if target.Gender == "" {
		target.Gender = source.Gender
	}
	ts := now()
	if _, err := tx.ExecContext(ctx, `UPDATE actors SET aliases=?,poster_url=?,bio=?,birth_date=?,gender=?,updated_at=? WHERE id=?`,
		aliases, target.PosterURL, target.Bio, target.BirthDate, target.Gender, ts, targetID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM actors WHERE id=?`, sourceID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteActor(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM actors WHERE id=?`, id)
	return err
}

func (s *Store) ListActorNames(ctx context.Context) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT name FROM actors ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// SetActorAlias 增删演员别名；同名（忽略大小写）不重复写入。
func (s *Store) SetActorAlias(ctx context.Context, actorID int64, alias string, attach bool) error {
	a, err := s.GetActor(ctx, actorID)
	if err != nil || a == nil {
		return apperr.Errorf("演员不存在")
	}
	alias = strings.TrimSpace(alias)
	if alias == "" || strings.EqualFold(alias, a.Name) {
		return nil
	}
	out := model.StringList{}
	found := false
	for _, existing := range a.Aliases {
		if strings.EqualFold(existing, alias) {
			found = true
			if attach {
				out = append(out, existing)
			}
			continue
		}
		out = append(out, existing)
	}
	if attach && !found {
		out = append(out, alias)
	}
	a.Aliases = out
	a.UpdatedAt = now()
	_, err = s.DB.ExecContext(ctx, `UPDATE actors SET aliases=?,updated_at=? WHERE id=?`, a.Aliases, a.UpdatedAt, actorID)
	return err
}

// SetActorTag 挂载或卸载演员标签。标签走统一规范词体系，未知写法自动建档为 pending。
func (s *Store) SetActorTag(ctx context.Context, actorID int64, tagName string, attach bool) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	tagID, _, err := resolveTagID(ctx, tx, tagName, "global", "manual")
	if err != nil {
		return err
	}
	if tagID == 0 {
		return apperr.Errorf("标签不能为空")
	}
	if attach {
		_, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO actor_tags(actor_id,tag_id) VALUES(?,?)`, actorID, tagID)
	} else {
		_, err = tx.ExecContext(ctx, `DELETE FROM actor_tags WHERE actor_id=? AND tag_id=?`, actorID, tagID)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
