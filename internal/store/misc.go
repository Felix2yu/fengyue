package store

import (
	"database/sql"
	"errors"

	"github.com/Felix2yu/fengyue/internal/model"
)

// SaveResource 写入或刷新资源记录。
func (s *Store) SaveResource(r *model.Resource) error {
	if r.CreatedAt == "" {
		r.CreatedAt = now()
	}
	_, err := s.DB.Exec(`INSERT INTO resources(url,file_path,mime_type,content_hash,meta,created_at) VALUES(?,?,?,?,?,?)
		ON CONFLICT(url) DO UPDATE SET file_path=excluded.file_path,mime_type=excluded.mime_type,
		content_hash=excluded.content_hash,meta=excluded.meta`,
		r.URL, r.FilePath, r.MimeType, r.ContentHash, r.Meta, r.CreatedAt)
	return err
}

func (s *Store) GetResource(url string) (*model.Resource, error) {
	var r model.Resource
	err := s.DB.QueryRow(`SELECT url,file_path,mime_type,content_hash,meta,created_at FROM resources WHERE url=?`, url).
		Scan(&r.URL, &r.FilePath, &r.MimeType, &r.ContentHash, &r.Meta, &r.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &r, err
}

func (s *Store) GetResourceByHash(hash string) (*model.Resource, error) {
	var r model.Resource
	err := s.DB.QueryRow(`SELECT url,file_path,mime_type,content_hash,meta,created_at FROM resources WHERE content_hash=? LIMIT 1`, hash).
		Scan(&r.URL, &r.FilePath, &r.MimeType, &r.ContentHash, &r.Meta, &r.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &r, err
}

func (s *Store) ListResources() ([]model.Resource, error) {
	rows, err := s.DB.Query(`SELECT url,file_path,mime_type,content_hash,meta,created_at FROM resources ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Resource{}
	for rows.Next() {
		var r model.Resource
		if err := rows.Scan(&r.URL, &r.FilePath, &r.MimeType, &r.ContentHash, &r.Meta, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// DeleteUnreferencedResources 按引用回收资源（非 LRU）。
func (s *Store) DeleteUnreferencedResources() (int, error) {
	rows, err := s.DB.Query(`SELECT url,file_path FROM resources`)
	if err != nil {
		return 0, err
	}
	type item struct{ url, path string }
	all := []item{}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.url, &it.path); err != nil {
			rows.Close()
			return 0, err
		}
		all = append(all, it)
	}
	rows.Close()
	count := 0
	for _, it := range all {
		var used int
		err := s.DB.QueryRow(`SELECT count(*) FROM metadata WHERE instr(poster_url,?)>0 OR instr(thumb_url,?)>0 OR instr(fanart,?)>0`, it.url, it.url, it.url).Scan(&used)
		if err != nil {
			return count, err
		}
		if used > 0 {
			continue
		}
		if _, err := s.DB.Exec(`DELETE FROM resources WHERE url=?`, it.url); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func (s *Store) CreateFeed(f *model.Feed) (int64, error) {
	f.CreatedAt = now()
	res, err := s.DB.Exec(`INSERT INTO feeds(name,url,interval_min,auto_scrape,content_type,enabled,last_fetch,created_at)
		VALUES(?,?,?,?,?,?,'',?)`, f.Name, f.URL, f.IntervalMin, boolInt(f.AutoScrape), f.ContentType, boolInt(f.Enabled), f.CreatedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func scanFeed(row scanner) (*model.Feed, error) {
	var f model.Feed
	var auto, enabled int
	err := row.Scan(&f.ID, &f.Name, &f.URL, &f.IntervalMin, &auto, &f.ContentType, &enabled, &f.LastFetch, &f.CreatedAt)
	if err != nil {
		return nil, err
	}
	f.AutoScrape, f.Enabled = auto != 0, enabled != 0
	return &f, nil
}

func (s *Store) GetFeed(id int64) (*model.Feed, error) {
	f, err := scanFeed(s.DB.QueryRow(`SELECT id,name,url,interval_min,auto_scrape,content_type,enabled,last_fetch,created_at FROM feeds WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return f, err
}

func (s *Store) ListFeeds() ([]model.Feed, error) {
	rows, err := s.DB.Query(`SELECT id,name,url,interval_min,auto_scrape,content_type,enabled,last_fetch,created_at FROM feeds ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Feed{}
	for rows.Next() {
		f, err := scanFeed(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *f)
	}
	return out, rows.Err()
}

func (s *Store) UpdateFeed(f *model.Feed) error {
	_, err := s.DB.Exec(`UPDATE feeds SET name=?,url=?,interval_min=?,auto_scrape=?,content_type=?,enabled=? WHERE id=?`,
		f.Name, f.URL, f.IntervalMin, boolInt(f.AutoScrape), f.ContentType, boolInt(f.Enabled), f.ID)
	return err
}

func (s *Store) DeleteFeed(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM feeds WHERE id=?`, id)
	return err
}

func (s *Store) TouchFeed(id int64) error {
	_, err := s.DB.Exec(`UPDATE feeds SET last_fetch=? WHERE id=?`, now(), id)
	return err
}

// InsertFeedItem 去重插入发现条目，返回是否新条目；新条目带回自增 ID。
func (s *Store) InsertFeedItem(item *model.FeedItem) (bool, error) {
	item.CreatedAt = now()
	res, err := s.DB.Exec(`INSERT OR IGNORE INTO feed_items(feed_id,item_key,number,title,url,published,scraped,created_at)
		VALUES(?,?,?,?,?,?,0,?)`, item.FeedID, item.ItemKey, item.Number, item.Title, item.URL, item.Published, item.CreatedAt)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		item.ID = id
	}
	return true, nil
}

func (s *Store) MarkFeedItemScraped(id int64) error {
	_, err := s.DB.Exec(`UPDATE feed_items SET scraped=1 WHERE id=?`, id)
	return err
}

func (s *Store) ListFeedItems(feedID int64, limit int) ([]model.FeedItem, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.DB.Query(`SELECT id,feed_id,item_key,number,title,url,published,scraped,created_at
		FROM feed_items WHERE feed_id=? ORDER BY id DESC LIMIT ?`, feedID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.FeedItem{}
	for rows.Next() {
		var it model.FeedItem
		var scraped int
		if err := rows.Scan(&it.ID, &it.FeedID, &it.ItemKey, &it.Number, &it.Title, &it.URL, &it.Published, &scraped, &it.CreatedAt); err != nil {
			return nil, err
		}
		it.Scraped = scraped != 0
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) CreateSchedule(sc *model.Schedule) (int64, error) {
	sc.CreatedAt = now()
	res, err := s.DB.Exec(`INSERT INTO schedules(name,cron,task_type,payload,enabled,next_run,last_run,created_at)
		VALUES(?,?,?,?,?,'','',?)`, sc.Name, sc.Cron, sc.TaskType, sc.Payload, boolInt(sc.Enabled), sc.CreatedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func scanSchedule(row scanner) (*model.Schedule, error) {
	var sc model.Schedule
	var enabled int
	err := row.Scan(&sc.ID, &sc.Name, &sc.Cron, &sc.TaskType, &sc.Payload, &enabled, &sc.NextRun, &sc.LastRun, &sc.CreatedAt)
	if err != nil {
		return nil, err
	}
	sc.Enabled = enabled != 0
	return &sc, nil
}

func (s *Store) ListSchedules() ([]model.Schedule, error) {
	rows, err := s.DB.Query(`SELECT id,name,cron,task_type,payload,enabled,next_run,last_run,created_at FROM schedules ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Schedule{}
	for rows.Next() {
		sc, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *sc)
	}
	return out, rows.Err()
}

func (s *Store) GetSchedule(id int64) (*model.Schedule, error) {
	sc, err := scanSchedule(s.DB.QueryRow(`SELECT id,name,cron,task_type,payload,enabled,next_run,last_run,created_at FROM schedules WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return sc, err
}

func (s *Store) UpdateSchedule(sc *model.Schedule) error {
	_, err := s.DB.Exec(`UPDATE schedules SET name=?,cron=?,task_type=?,payload=?,enabled=?,next_run=?,last_run=? WHERE id=?`,
		sc.Name, sc.Cron, sc.TaskType, sc.Payload, boolInt(sc.Enabled), sc.NextRun, sc.LastRun, sc.ID)
	return err
}

func (s *Store) DeleteSchedule(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM schedules WHERE id=?`, id)
	return err
}
