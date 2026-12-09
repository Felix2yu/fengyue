package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"

	"github.com/Felix2yu/fengyue/internal/model"
)

// Thumbnail 是缓存到数据目录的小尺寸封面，读取它不需要触碰媒体库所在的硬盘。
type Thumbnail struct {
	MetadataID int64  `json:"metadata_id"`
	SourceKey  string `json:"source_key"`
	FilePath   string `json:"file_path"`
	MimeType   string `json:"mime_type"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	CreatedAt  string `json:"created_at"`
}

func (s *Store) GetThumbnail(ctx context.Context, metadataID int64) (*Thumbnail, error) {
	var th Thumbnail
	err := s.DB.QueryRowContext(ctx, `SELECT metadata_id,source_key,file_path,mime_type,width,height,created_at
		FROM thumbnails WHERE metadata_id=?`, metadataID).Scan(
		&th.MetadataID, &th.SourceKey, &th.FilePath, &th.MimeType, &th.Width, &th.Height, &th.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &th, err
}

func (s *Store) SaveThumbnail(ctx context.Context, th *Thumbnail) error {
	if th.CreatedAt == "" {
		th.CreatedAt = now()
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO thumbnails(metadata_id,source_key,file_path,mime_type,width,height,created_at)
		VALUES(?,?,?,?,?,?,?) ON CONFLICT(metadata_id) DO UPDATE SET source_key=excluded.source_key,
		file_path=excluded.file_path,mime_type=excluded.mime_type,width=excluded.width,
		height=excluded.height,created_at=excluded.created_at`,
		th.MetadataID, th.SourceKey, th.FilePath, th.MimeType, th.Width, th.Height, th.CreatedAt)
	return err
}

func (s *Store) DeleteThumbnail(ctx context.Context, metadataID int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM thumbnails WHERE metadata_id=?`, metadataID)
	return err
}

// LibraryScanState 记录媒体库的目录指纹与最近一次实际触发活动的时刻。
type LibraryScanState struct {
	LibraryID      int64  `json:"library_id"`
	Signature      string `json:"signature"`
	LastActivityAt string `json:"last_activity_at"`
	LastCheckAt    string `json:"last_check_at"`
}

func (s *Store) GetLibraryScanState(ctx context.Context, libraryID int64) (*LibraryScanState, error) {
	var st LibraryScanState
	err := s.DB.QueryRowContext(ctx, `SELECT library_id,signature,last_activity_at,last_check_at
		FROM library_scan_state WHERE library_id=?`, libraryID).Scan(
		&st.LibraryID, &st.Signature, &st.LastActivityAt, &st.LastCheckAt)
	if errors.Is(err, sql.ErrNoRows) {
		return &LibraryScanState{LibraryID: libraryID}, nil
	}
	return &st, err
}

func (s *Store) SaveLibraryScanState(ctx context.Context, st *LibraryScanState) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO library_scan_state(library_id,signature,last_activity_at,last_check_at)
		VALUES(?,?,?,?) ON CONFLICT(library_id) DO UPDATE SET signature=excluded.signature,
		last_activity_at=excluded.last_activity_at,last_check_at=excluded.last_check_at`,
		st.LibraryID, st.Signature, st.LastActivityAt, st.LastCheckAt)
	return err
}

// MarkLibraryActivity 只在应用确实访问了媒体库磁盘时调用；定时器不得调用它，
// 否则休眠盘仍会被定时唤醒。
func (s *Store) MarkLibraryChecked(ctx context.Context, libraryID int64, signature string) error {
	st, err := s.GetLibraryScanState(ctx, libraryID)
	if err != nil {
		return err
	}
	st.LastCheckAt = nowNano()
	if signature != "" {
		st.Signature = signature
	}
	return s.SaveLibraryScanState(ctx, st)
}

func (s *Store) MarkLibraryActivity(ctx context.Context, libraryID int64) error {
	st, err := s.GetLibraryScanState(ctx, libraryID)
	if err != nil {
		return err
	}
	st.LastActivityAt = nowNano()
	return s.SaveLibraryScanState(ctx, st)
}

// LibrariesForPath 返回根目录包含给定路径的媒体库，用于把文件浏览等磁盘访问标记为活动。
func (s *Store) LibrariesForPath(ctx context.Context, path string) ([]model.Library, error) {
	libs, err := s.ListLibraries(ctx)
	if err != nil {
		return nil, err
	}
	out := []model.Library{}
	for _, lib := range libs {
		root, err := filepath.Abs(lib.RootPath)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			continue
		}
		if rel == "." || (!strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel)) {
			out = append(out, lib)
		}
	}
	return out, nil
}
