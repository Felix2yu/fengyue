package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Felix2yu/fengyue/internal/apperr"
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
func (s *Store) EnqueueTask(ctx context.Context, taskType string, payload any, priority int, parentID model.OptID, taskStatus string) (int64, error) {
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
	res, err := s.DB.ExecContext(ctx, `INSERT INTO tasks(type,status,priority,attempts,payload,result,error,parent_id,created_at,updated_at)
		VALUES(?,?,?,0,?,'{}','',?,?,?)`, taskType, taskStatus, priority, string(b), parent, ts, ts)
	if err != nil {
		return 0, fmt.Errorf("任务入队失败: %w", err)
	}
	return res.LastInsertId()
}

// ClaimTask 原子认领一条排队任务。
func (s *Store) ClaimTask(ctx context.Context) (*model.Task, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	row := tx.QueryRowContext(ctx, `SELECT `+taskCols+` FROM tasks WHERE status='pending' ORDER BY priority DESC,id ASC LIMIT 1`)
	t, err := scanTask(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ts := now()
	if _, err := tx.ExecContext(ctx, `UPDATE tasks SET status='running',attempts=attempts+1,started_at=?,updated_at=? WHERE id=?`, ts, ts, t.ID); err != nil {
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
func (s *Store) FinishTask(ctx context.Context, id int64, status string, result any, errText string) error {
	b, err := json.Marshal(result)
	if err != nil {
		return err
	}
	if result == nil {
		b = []byte("{}")
	}
	ts := now()
	_, err = s.DB.ExecContext(ctx, `UPDATE tasks SET status=?,result=?,error=?,finished_at=?,updated_at=? WHERE id=?`,
		status, string(b), errText, ts, ts, id)
	return err
}

func (s *Store) GetTask(ctx context.Context, id int64) (*model.Task, error) {
	t, err := scanTask(s.DB.QueryRowContext(ctx, `SELECT `+taskCols+` FROM tasks WHERE id=?`, id))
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

func (s *Store) ListTasks(ctx context.Context, f TaskFilter) ([]model.Task, int, error) {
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
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM tasks WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit, offset := f.Limit, f.Offset
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	// worker 按 id ASC 认领，若列表也按 id DESC 展示，正在跑的和刚成功的一定压在
	// 最后几页。把 running 置顶，其余按最近变动倒序，扫完一屏就能看到队列进展。
	rows, err := s.DB.QueryContext(ctx, `SELECT `+taskCols+` FROM tasks WHERE `+cond+`
		ORDER BY CASE WHEN status='running' THEN 0 ELSE 1 END, updated_at DESC, id DESC
		LIMIT ? OFFSET ?`, append(args, limit, offset)...)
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

// TaskStatusCounts 返回全部任务的状态分布，供任务页展示队列进度；不受列表筛选影响。
func (s *Store) TaskStatusCounts(ctx context.Context) (map[string]int, error) {
	out := map[string]int{"pending": 0, "running": 0, "success": 0, "partial": 0, "failed": 0, "canceled": 0}
	rows, err := s.DB.QueryContext(ctx, `SELECT status, count(*) FROM tasks GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, err
		}
		out[status] = n
	}
	return out, rows.Err()
}

func (s *Store) CancelTasks(ctx context.Context, ids []int64) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	q := `UPDATE tasks SET status='canceled',finished_at=?,updated_at=? WHERE id IN (` + placeholders(len(ids)) + `) AND status='pending'`
	args := []any{now(), now()}
	for _, id := range ids {
		args = append(args, id)
	}
	res, err := s.DB.ExecContext(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("读取取消结果失败: %w", err)
	}
	return int(n), nil
}

func (s *Store) DeleteTasks(ctx context.Context, ids []int64) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	q := `DELETE FROM tasks WHERE id IN (` + placeholders(len(ids)) + `) AND status IN ('success','partial','failed','canceled')`
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	res, err := s.DB.ExecContext(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("读取删除结果失败: %w", err)
	}
	return int(n), nil
}

func (s *Store) RetryTask(ctx context.Context, id int64) (int64, error) {
	t, err := s.GetTask(ctx, id)
	if err != nil {
		return 0, err
	}
	if t == nil {
		// 不存在必须报错：返回 (0, nil) 会让调用方把「没做任何事」记成成功。
		return 0, apperr.Errorf("任务不存在: %d", id)
	}
	// 不完整任务通常只是缺字段，重试可能补全，因此与失败任务一并允许重试。
	if t.Status != "failed" && t.Status != "partial" {
		return 0, apperr.Errorf("只有失败或不完整的任务可以重试")
	}
	return s.EnqueueTask(ctx, t.Type, t.Payload, t.Priority, t.ParentID, "pending")
}

// RecoverInterruptedTasks 在启动时回收上次进程遗留的 running 任务。
// 未达重试上限的重回 pending 交由 worker 再跑一次；已达上限的直接判失败。
// 否则被强杀的任务会永久停留在 running，总览的运行数与真实情况不符。
func (s *Store) RecoverInterruptedTasks(ctx context.Context, maxAttempts int) (recovered, failed int, err error) {
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	ts := now()
	res, err := s.DB.ExecContext(ctx, `UPDATE tasks SET status='pending',started_at='',updated_at=?
		WHERE status='running' AND attempts<?`, ts, maxAttempts)
	if err != nil {
		return 0, 0, err
	}
	if n, affectedErr := res.RowsAffected(); affectedErr == nil {
		recovered = int(n)
	}
	res, err = s.DB.ExecContext(ctx, `UPDATE tasks SET status='failed',error=?,finished_at=?,updated_at=?
		WHERE status='running'`, "进程中断，且已达最大尝试次数", ts, ts, ts)
	if err != nil {
		return recovered, 0, err
	}
	if n, affectedErr := res.RowsAffected(); affectedErr == nil {
		failed = int(n)
	}
	return recovered, failed, nil
}

// HasActiveTaskWithPayload 判断同参数的同类任务是否已在队列里，供定时器避免重复入队。
func (s *Store) HasActiveTaskWithPayload(ctx context.Context, taskType, payload string) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM tasks
		WHERE type=? AND payload=? AND status IN ('pending','running')`, taskType, payload).Scan(&n)
	return n > 0, err
}

// ActiveTaskPayloads 返回某类任务当前排队/运行中的全部 payload 集合，
// 供批量入队时一次性查重，避免逐行查询。
func (s *Store) ActiveTaskPayloads(ctx context.Context, taskType string) (map[string]bool, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT payload FROM tasks
		WHERE type=? AND status IN ('pending','running')`, taskType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out[p] = true
	}
	return out, rows.Err()
}

func (s *Store) AppendTaskLog(ctx context.Context, taskID int64, level, text string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO task_logs(task_id,level,text,at) VALUES(?,?,?,?)`, taskID, level, text, now())
	return err
}

func (s *Store) ListTaskLogs(ctx context.Context, taskID int64, limit int) ([]model.TaskLog, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id,task_id,level,text,at FROM task_logs WHERE task_id=? ORDER BY id DESC LIMIT ?`, taskID, limit)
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

func (s *Store) PendingTaskCount(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM tasks WHERE status IN ('pending','running')`).Scan(&n)
	return n, err
}
