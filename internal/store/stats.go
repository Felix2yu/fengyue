package store

import "context"

// Stats 是一次请求内可取的全局计数，避免前端为首页打十余个分页接口。
type Stats struct {
	Metadata  int `json:"metadata"`
	Favorites int `json:"favorites"`
	Media     int `json:"media"`
	Libraries int `json:"libraries"`
	Feeds     int `json:"feeds"`
	Schedules int `json:"schedules"`
	Pending   int `json:"pending"`
	Running   int `json:"running"`
	Partial   int `json:"partial"`
	Failed    int `json:"failed"`
}

// GetStats 用一条 SQL 取齐首页与侧栏需要的计数。
func (s *Store) GetStats(ctx context.Context, favoriteTag string) (Stats, error) {
	var st Stats
	err := s.DB.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM metadata),
		(SELECT count(*) FROM media_files),
		(SELECT count(*) FROM libraries),
		(SELECT count(*) FROM feeds WHERE enabled=1),
		(SELECT count(*) FROM schedules),
		(SELECT count(*) FROM tasks WHERE status='pending'),
		(SELECT count(*) FROM tasks WHERE status='running'),
		(SELECT count(*) FROM tasks WHERE status='partial'),
		(SELECT count(*) FROM tasks WHERE status='failed'),
		(SELECT count(*) FROM metadata m WHERE EXISTS(
			SELECT 1 FROM metadata_user_tags mut JOIN user_tags ut ON ut.id=mut.tag_id
			WHERE mut.metadata_id=m.id AND ut.name=?))`, favoriteTag).
		Scan(&st.Metadata, &st.Media, &st.Libraries, &st.Feeds, &st.Schedules,
			&st.Pending, &st.Running, &st.Partial, &st.Failed, &st.Favorites)
	return st, err
}
