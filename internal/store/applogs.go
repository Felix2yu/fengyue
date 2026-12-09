package store

import (
	"strings"
)

// AppLogEntry 是应用级日志的一行。与 task_logs 分开：后者归属单任务，前者是全局流水。
type AppLogEntry struct {
	ID      int64  `json:"id"`
	Level   string `json:"level"`
	Source  string `json:"source"`
	Message string `json:"message"`
	TaskID  int64  `json:"task_id,omitempty"`
	At      string `json:"at"`
}

const appLogLimit = 5000

// AppendAppLog 写一条应用日志并裁剪到最近 5000 条。
func (s *Store) AppendAppLog(level, source, message string, taskID int64) {
	if len(message) > 4000 {
		message = message[:4000] + "…"
	}
	if _, err := s.DB.Exec(`INSERT INTO app_logs(level,source,message,task_id,at) VALUES(?,?,?,?,?)`,
		level, source, message, taskID, now()); err != nil {
		return
	}
	_, _ = s.DB.Exec(`DELETE FROM app_logs WHERE id <= (
		SELECT id FROM app_logs ORDER BY id DESC LIMIT 1 OFFSET ?)`, appLogLimit)
}

type AppLogFilter struct {
	Level  string
	Search string
	Offset int
	Limit  int
}

func (s *Store) ListAppLogs(f AppLogFilter) ([]AppLogEntry, int, error) {
	where := []string{"1=1"}
	args := []any{}
	if f.Level != "" {
		where = append(where, `lower(level)=lower(?)`)
		args = append(args, f.Level)
	}
	if f.Search != "" {
		where = append(where, `(lower(message) LIKE ? OR lower(source) LIKE ?)`)
		like := "%" + strings.ToLower(f.Search) + "%"
		args = append(args, like, like)
	}
	cond := strings.Join(where, " AND ")
	var total int
	if err := s.DB.QueryRow(`SELECT count(*) FROM app_logs WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit, offset := f.Limit, f.Offset
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	rows, err := s.DB.Query(`SELECT id,level,source,message,task_id,at FROM app_logs WHERE `+cond+
		` ORDER BY id DESC LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []AppLogEntry{}
	for rows.Next() {
		var e AppLogEntry
		if err := rows.Scan(&e.ID, &e.Level, &e.Source, &e.Message, &e.TaskID, &e.At); err != nil {
			return nil, 0, err
		}
		out = append(out, e)
	}
	return out, total, rows.Err()
}

func (s *Store) ClearAppLogs() error {
	_, err := s.DB.Exec(`DELETE FROM app_logs`)
	return err
}
