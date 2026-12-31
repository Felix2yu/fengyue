package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/Felix2yu/fengyue/internal/model"
)

const libraryCols = `id,name,root_path,target_root,region,templates,move_mode,automation,auto_organize,write_nfo,
copy_resources,skip_patterns,trailer_pattern,min_file_size,subtitle_extensions,created_at,updated_at`

func scanLibrary(row scanner) (*model.Library, error) {
	var l model.Library
	var auto, nfo, copy int
	err := row.Scan(&l.ID, &l.Name, &l.RootPath, &l.TargetRoot, &l.Region, &l.Templates, &l.MoveMode, &l.Automation,
		&auto, &nfo, &copy, &l.SkipPatterns, &l.TrailerPattern, &l.MinFileSize,
		&l.SubtitleExts, &l.CreatedAt, &l.UpdatedAt)
	if err != nil {
		return nil, err
	}
	l.AutoOrganize, l.WriteNFO, l.CopyResources = auto != 0, nfo != 0, copy != 0
	return &l, nil
}

func (s *Store) CreateLibrary(ctx context.Context, l *model.Library) (int64, error) {
	ts := now()
	if l.Region == "" {
		l.Region = model.RegionJP
	}
	l.CreatedAt, l.UpdatedAt = ts, ts
	res, err := s.DB.ExecContext(ctx, `INSERT INTO libraries(name,root_path,target_root,region,templates,move_mode,automation,auto_organize,
		write_nfo,copy_resources,skip_patterns,trailer_pattern,min_file_size,subtitle_extensions,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, l.Name, l.RootPath, l.TargetRoot, l.Region, l.Templates,
		l.MoveMode, l.Automation,
		boolInt(l.AutoOrganize), boolInt(l.WriteNFO), boolInt(l.CopyResources), l.SkipPatterns,
		l.TrailerPattern, l.MinFileSize, l.SubtitleExts, ts, ts)
	if err != nil {
		return 0, fmt.Errorf("创建媒体库失败: %w", err)
	}
	return res.LastInsertId()
}

func (s *Store) GetLibrary(ctx context.Context, id int64) (*model.Library, error) {
	return scanLibrary(s.DB.QueryRowContext(ctx, `SELECT `+libraryCols+` FROM libraries WHERE id=?`, id))
}

func (s *Store) ListLibraries(ctx context.Context) ([]model.Library, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+libraryCols+`,
		(SELECT count(*) FROM media_files mf WHERE mf.library_id=libraries.id),
		(SELECT count(DISTINCT mf.metadata_id) FROM media_files mf
			WHERE mf.library_id=libraries.id AND mf.metadata_id IS NOT NULL)
		FROM libraries ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Library{}
	for rows.Next() {
		var l model.Library
		var auto, nfo, copy int
		err := rows.Scan(&l.ID, &l.Name, &l.RootPath, &l.TargetRoot, &l.Region, &l.Templates, &l.MoveMode,
			&l.Automation, &auto, &nfo, &copy, &l.SkipPatterns, &l.TrailerPattern, &l.MinFileSize,
			&l.SubtitleExts, &l.CreatedAt, &l.UpdatedAt, &l.FileCount, &l.MetadataCount)
		if err != nil {
			return nil, err
		}
		l.AutoOrganize, l.WriteNFO, l.CopyResources = auto != 0, nfo != 0, copy != 0
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) UpdateLibrary(ctx context.Context, l *model.Library) error {
	l.UpdatedAt = now()
	if l.Region == "" {
		l.Region = model.RegionJP
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE libraries SET name=?,root_path=?,target_root=?,region=?,templates=?,move_mode=?,automation=?,
		auto_organize=?,write_nfo=?,copy_resources=?,skip_patterns=?,trailer_pattern=?,min_file_size=?,
		subtitle_extensions=?,updated_at=? WHERE id=?`, l.Name, l.RootPath, l.TargetRoot, l.Region, l.Templates,
		l.MoveMode, l.Automation, boolInt(l.AutoOrganize), boolInt(l.WriteNFO), boolInt(l.CopyResources),
		l.SkipPatterns, l.TrailerPattern, l.MinFileSize, l.SubtitleExts, l.UpdatedAt, l.ID)
	return err
}

func (s *Store) DeleteLibrary(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM libraries WHERE id=?`, id)
	return err
}

const mediaSelect = `SELECT mf.id,mf.path,mf.library_id,mf.metadata_id,mf.size,mf.definition,mf.mosaic,
	mf.has_subtitle,mf.has_subtitle_in_name,mf.created_at,mf.updated_at,
	COALESCE(m.number,''),COALESCE(m.title,''),COALESCE(m.title_key,''),COALESCE(m.region,''),
	CASE WHEN COALESCE(m.content_type,'')='uncensored' OR mf.mosaic<>''
	          AND mf.mosaic<>'censored' THEN 1 ELSE 0 END AS uncensored,
	CASE WHEN COALESCE(m.content_type,'')='censored' AND mf.mosaic='' THEN 1 ELSE 0 END AS censored
	FROM media_files mf LEFT JOIN metadata m ON m.id=mf.metadata_id `

func scanMedia(row scanner) (*model.MediaFile, error) {
	var f model.MediaFile
	var sub, subName, uncensored, censored int
	err := row.Scan(&f.ID, &f.Path, &f.LibraryID, &f.MetadataID, &f.Size, &f.Definition, &f.Mosaic,
		&sub, &subName, &f.CreatedAt, &f.UpdatedAt, &f.Number, &f.Title, &f.TitleKey, &f.Region,
		&uncensored, &censored)
	if err != nil {
		return nil, err
	}
	f.HasSubtitle = sub != 0
	f.HasSubtitleInName = subName != 0
	f.Uncensored = uncensored != 0
	f.Censored = censored != 0
	return &f, nil
}

func (s *Store) GetMediaFile(ctx context.Context, id int64) (*model.MediaFile, error) {
	f, err := scanMedia(s.DB.QueryRowContext(ctx, mediaSelect+` WHERE mf.id=?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return f, err
}

func (s *Store) GetMediaFileByPath(ctx context.Context, path string) (*model.MediaFile, error) {
	f, err := scanMedia(s.DB.QueryRowContext(ctx, mediaSelect+` WHERE mf.path=?`, path))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return f, err
}

// UpsertMediaFile 登记或刷新文件索引。归属库在入库时确定一次，不随后续扫描改写。
func (s *Store) UpsertMediaFile(ctx context.Context, f *model.MediaFile) (int64, error) {
	ts := now()
	if existing, err := s.GetMediaFileByPath(ctx, f.Path); err == nil && existing != nil {
		f.ID = existing.ID
		f.LibraryID = existing.LibraryID
		f.CreatedAt = existing.CreatedAt
		f.UpdatedAt = ts
		_, err := s.DB.ExecContext(ctx, `UPDATE media_files SET metadata_id=?,size=?,definition=?,mosaic=?,
			has_subtitle=?,has_subtitle_in_name=?,updated_at=? WHERE id=?`, f.MetadataID, f.Size,
			f.Definition, f.Mosaic, boolInt(f.HasSubtitle), boolInt(f.HasSubtitleInName), ts, f.ID)
		return f.ID, err
	}
	f.CreatedAt, f.UpdatedAt = ts, ts
	res, err := s.DB.ExecContext(ctx, `INSERT INTO media_files(path,library_id,metadata_id,size,definition,mosaic,
		has_subtitle,has_subtitle_in_name,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		f.Path, f.LibraryID, f.MetadataID, f.Size, f.Definition, f.Mosaic,
		boolInt(f.HasSubtitle), boolInt(f.HasSubtitleInName), ts, ts)
	if err != nil {
		return 0, fmt.Errorf("登记媒体文件失败: %w", err)
	}
	return res.LastInsertId()
}

// MediaFilter 是文件列表筛选条件。
type MediaFilter struct {
	LibraryID   int64
	MetadataID  int64
	Search      string
	Region      string
	ContentType string
	Definition  string
	Uncensored  *bool
	Offset      int
	Limit       int
	Sort        string
	Order       string
}

func (s *Store) ListMediaFiles(ctx context.Context, f MediaFilter) ([]model.MediaFile, int, error) {
	where := []string{"1=1"}
	args := []any{}
	if f.LibraryID > 0 {
		where = append(where, `mf.library_id=?`)
		args = append(args, f.LibraryID)
	}
	if f.MetadataID > 0 {
		where = append(where, `mf.metadata_id=?`)
		args = append(args, f.MetadataID)
	}
	if f.Search != "" {
		where = append(where, `lower(mf.path) LIKE ?`)
		args = append(args, "%"+strings.ToLower(f.Search)+"%")
	}
	if f.Region != "" {
		where = append(where, `m.region=?`)
		args = append(args, f.Region)
	}
	if f.ContentType != "" {
		where = append(where, `m.content_type=?`)
		args = append(args, f.ContentType)
	}
	if f.Definition != "" {
		where = append(where, `mf.definition=?`)
		args = append(args, f.Definition)
	}
	if f.Uncensored != nil {
		expr := `mf.mosaic<>''
			AND mf.mosaic<>'censored'
			OR COALESCE(m.content_type,'')='uncensored'`
		if *f.Uncensored {
			where = append(where, `(`+expr+`)`)
		} else {
			where = append(where, `NOT (`+expr+`)`)
		}
	}
	cond := strings.Join(where, " AND ")
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM media_files mf LEFT JOIN metadata m ON m.id=mf.metadata_id WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit, offset := f.Limit, f.Offset
	if limit <= 0 {
		limit = 24
	}
	if limit > 500 {
		limit = 500
	}
	order := map[string]string{"path": "mf.path", "updated_at": "mf.updated_at", "size": "mf.size", "id": "mf.id"}
	col, ok := order[f.Sort]
	if !ok {
		col = "mf.updated_at"
	}
	dir := "DESC"
	if strings.EqualFold(f.Order, "asc") {
		dir = "ASC"
	}
	rows, err := s.DB.QueryContext(ctx, mediaSelect+` WHERE `+cond+` ORDER BY `+col+` `+dir+` LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]model.MediaFile, 0, limit)
	for rows.Next() {
		mf, err := scanMedia(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, *mf)
	}
	return items, total, rows.Err()
}

func (s *Store) DeleteMediaFiles(ctx context.Context, ids []int64) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	q := `DELETE FROM media_files WHERE id IN (` + placeholders(len(ids)) + `)`
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	res, err := s.DB.ExecContext(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

func (s *Store) UpdateMediaPath(ctx context.Context, id int64, path string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE media_files SET path=?,updated_at=? WHERE id=?`, path, now(), id)
	return err
}

func (s *Store) MetadataIDsForLibrary(ctx context.Context, libraryID int64) ([]int64, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT metadata_id FROM media_files WHERE library_id=? AND metadata_id IS NOT NULL`, libraryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// MediaPathRow 是扫描回收与一致性检查所需的最小字段。
type MediaPathRow struct {
	ID   int64
	Path string
}

// ListMediaPathRows 返回某库已登记的文件路径，供扫描比对磁盘现状。
func (s *Store) ListMediaPathRows(ctx context.Context, libraryID int64) ([]MediaPathRow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,path FROM media_files WHERE library_id=?`, libraryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]MediaPathRow, 0, 1024)
	for rows.Next() {
		var r MediaPathRow
		if err := rows.Scan(&r.ID, &r.Path); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// DetachMediaMetadata 解除文件与条目的绑定，条目本身保留。
func (s *Store) DetachMediaMetadata(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE media_files SET metadata_id=NULL,updated_at=? WHERE id=?`, now(), id)
	return err
}

// CountLibraryMediaFiles 统计库里已登记的文件数，用于删除前的告知。
func (s *Store) CountLibraryMediaFiles(ctx context.Context, libraryID int64) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM media_files WHERE library_id=?`, libraryID).Scan(&n)
	return n, err
}

// CountOrphanMetadata 统计没有任何文件挂载的条目数。
func (s *Store) CountOrphanMetadata(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM metadata m WHERE NOT EXISTS(
		SELECT 1 FROM media_files mf WHERE mf.metadata_id=m.id)`).Scan(&n)
	return n, err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func placeholders(n int) string {
	if n == 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}
