package api

import (
	"net/http"

	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/store"
)

// taskListResponse 在分页外壳上附带全库状态分布；内嵌字段会平铺到响应顶层，
// 保持 items/total/offset/limit 的既有契约不变。
type taskListResponse struct {
	model.Page[model.Task]
	Counts map[string]int `json:"counts"`
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	offset, limit := pageQuery(r)
	items, total, err := s.store.ListTasks(r.Context(), store.TaskFilter{
		Status: r.URL.Query().Get("status"), Type: r.URL.Query().Get("type"),
		Offset: offset, Limit: limit,
	})
	if err != nil {
		s.internalError(w, "handleListTasks", err)
		return
	}
	counts, err := s.store.TaskStatusCounts(r.Context())
	if err != nil {
		s.internalError(w, "handleListTasks", err)
		return
	}
	// 列表下发 payload（参数是定位任务的唯一线索，字段都很小）；result 只在详情里给，
	// 它可能带几十条来源错误，不适合放进每 3 秒轮询的列表。
	for i := range items {
		items[i].Result = nil
	}
	writeJSON(w, http.StatusOK, taskListResponse{
		Page:   model.Page[model.Task]{Items: items, Total: total, Offset: offset, Limit: limit},
		Counts: counts,
	})
}

func (s *Server) handleGetTask(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	t, err := s.store.GetTask(r.Context(), id)
	if err != nil || t == nil {
		writeError(w, http.StatusNotFound, "任务不存在")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) handleTaskLogs(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	logs, err := s.store.ListTaskLogs(r.Context(), id, intQuery(r, "limit"))
	if err != nil {
		s.internalError(w, "handleTaskLogs", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": logs})
}

func (s *Server) handleTaskBatch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TaskIDs []int64 `json:"task_ids"`
		Action  string  `json:"action"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if batchTooLarge(w, len(req.TaskIDs)) {
		return
	}
	var affected int
	var newIDs []int64
	var err error
	failed := []map[string]any{}
	switch req.Action {
	case "cancel":
		affected, err = s.store.CancelTasks(r.Context(), req.TaskIDs)
	case "delete":
		affected, err = s.store.DeleteTasks(r.Context(), req.TaskIDs)
	case "retry":
		for _, id := range req.TaskIDs {
			newID, e := s.store.RetryTask(r.Context(), id)
			if e != nil {
				// 不静默：跳过的任务逐条带上原因，否则调用方只看到数字对不上。
				failed = append(failed, map[string]any{"id": id, "reason": e.Error()})
				continue
			}
			newIDs = append(newIDs, newID)
		}
		affected = len(newIDs)
	default:
		writeError(w, http.StatusBadRequest, "未知 action")
		return
	}
	if err != nil {
		s.internalError(w, "handleTaskBatch", err)
		return
	}
	// skipped 让前端能说清「为什么只处理了一部分」：只有排队中的任务可取消，
	// 只有已结束的任务可删除。
	writeJSON(w, http.StatusOK, map[string]any{
		"affected": affected, "skipped": len(req.TaskIDs) - affected, "task_ids": newIDs,
		"failed": failed,
	})
}

// handleWorkerStatus 只读当前 worker 状态；读状态用 GET，POST 仅负责变更。
func (s *Server) handleWorkerStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"paused": s.engine.IsPaused()})
}

func (s *Server) handleWorkerControl(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paused *bool `json:"paused"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Paused != nil {
		s.engine.SetPaused(*req.Paused)
	}
	writeJSON(w, http.StatusOK, map[string]any{"paused": s.engine.IsPaused()})
}
