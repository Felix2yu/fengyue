package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Felix2yu/fengyue/internal/model"
)

const taskCols = `id,type,status,priority,attempts,payload,result,error,parent_id,created_at,updated_at,started_at,finished_at`

func scanTask(row scanner) (*model.Task, error) {
	var t model.Task
	err := row.Scan(&t.ID, &t.Type, &t.Status, &t.Priority, &t.Attempts, &t.Payload,
		&t.Result, &t.Error, &t.ParentID, &t.CreatedAt, &t.UpdatedAt, &t.StartedAt, &t.FinishedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// EnqueueTask 把任务写入持久化队列。
func (s *Store) EnqueueTask(taskType string, payload any, priority int, parentID model.OptID, taskStatus string) (int64, error) {
	if taskStatus == "" {
		taskStatus = "pending"
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return 0, fmt.Errorf("序列化任务参数失败: %w", err)
	}
	parent, err := parentID.Value()
	if err != nil {
		return 0, err
	}
	ts := now()
	res, err := s.DB.Exec(`INSERT INTO tasks(type,status,priority,attempts,payload,result,error,parent_id,created_at,updated_at)
		VALUES(?,?,?,0,?,'{}','',?,?,?)`, taskType, taskStatus, priority, string(b), parent, ts, ts)
	if err != nil {
		return 0, fmt.Errorf("任务入队失败: %w", err)
	}
	return res.LastInsertId()
}

// ClaimTask 原子认领一条排队任务。
func (s *Store) ClaimTask() (*model.Task, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	row := tx.QueryRow(`SELECT ` + taskCols + ` FROM tasks WHERE status='pending' ORDER BY priority DESC,id ASC LIMIT 1`)
	t, err := scanTask(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ts := now()
	if _, err := tx.Exec(`UPDATE tasks SET status='running',attempts=attempts+1,started_at=?,updated_at=? WHERE id=?`, ts, ts, t.ID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	t.Status, t.StartedAt, t.UpdatedAt = "running", ts, ts
	t.Attempts++
	return t, nil
}

// FinishTask 写入任务终态与结果。
func (s *Store) FinishTask(id int64, status string, result any, errText string) error {
	b, err := json.Marshal(result)
	if err != nil {
		return err
	}
	if result == nil {
		b = []byte("{}")
	}
	ts := now()
	_, err = s.DB.Exec(`UPDATE tasks SET status=?,result=?,error=?,finished_at=?,updated_at=? WHERE id=?`,
		status, string(b), errText, ts, ts, id)
	return err
}

func (s *Store) GetTask(id int64) (*model.Task, error) {
	t, err := scanTask(s.DB.QueryRow(`SELECT `+taskCols+` FROM tasks WHERE id=?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return t, err
}

type TaskFilter struct {
	Status string
	Type   string
	Offset int
	Limit  int
}

func (s *Store) ListTasks(f TaskFilter) ([]model.Task, int, error) {
	where := []string{"1=1"}
	args := []any{}
	if f.Status != "" {
		where = append(where, `status=?`)
		args = append(args, f.Status)
	}
	if f.Type != "" {
		where = append(where, `type=?`)
		args = append(args, f.Type)
	}
	cond := strings.Join(where, " AND ")
	var total int
	if err := s.DB.QueryRow(`SELECT count(*) FROM tasks WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit, offset := f.Limit, f.Offset
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	rows, err := s.DB.Query(`SELECT `+taskCols+` FROM tasks WHERE `+cond+` ORDER BY id DESC LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]model.Task, 0, limit)
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *t)
	}
	return out, total, rows.Err()
}

func (s *Store) CancelTasks(ids []int64) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	q := `UPDATE tasks SET status='canceled',finished_at=?,updated_at=? WHERE id IN (` + placeholders(len(ids)) + `) AND status='pending'`
	args := []any{now(), now()}
	for _, id := range ids {
		args = append(args, id)
	}
	res, err := s.DB.Exec(q, args...)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

func (s *Store) DeleteTasks(ids []int64) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	q := `DELETE FROM tasks WHERE id IN (` + placeholders(len(ids)) + `) AND status IN ('success','failed','canceled')`
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	res, err := s.DB.Exec(q, args...)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

func (s *Store) RetryTask(id int64) (int64, error) {
	t, err := s.GetTask(id)
	if err != nil || t == nil {
		return 0, err
	}
	if t.Status != "failed" {
		return 0, fmt.Errorf("只有失败任务可以重试")
	}
	return s.EnqueueTask(t.Type, t.Payload, t.Priority, t.ParentID, "pending")
}

func (s *Store) AppendTaskLog(taskID int64, level, text string) error {
	_, err := s.DB.Exec(`INSERT INTO task_logs(task_id,level,text,at) VALUES(?,?,?,?)`, taskID, level, text, now())
	return err
}

func (s *Store) ListTaskLogs(taskID int64, limit int) ([]model.TaskLog, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := s.DB.Query(`SELECT id,task_id,level,text,at FROM task_logs WHERE task_id=? ORDER BY id DESC LIMIT ?`, taskID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.TaskLog{}
	for rows.Next() {
		var l model.TaskLog
		if err := rows.Scan(&l.ID, &l.TaskID, &l.Level, &l.Text, &l.At); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) PendingTaskCount() (int, error) {
	var n int
	err := s.DB.QueryRow(`SELECT count(*) FROM tasks WHERE status IN ('pending','running')`).Scan(&n)
	return n, err
}
