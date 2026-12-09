package store

import (
	"context"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/Felix2yu/fengyue/internal/model"
)

// 进程被强杀时 tasks 会停留在 running，总览里的运行数因此永远不归零。
// 启动回收必须把未达上限的重回 pending，已达上限的直接判失败，且可重复执行。
func TestRecoverInterruptedTasks(t *testing.T) {
	st, err := Open(context.Background(), filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	ids := make([]int64, 0, 3)
	for i := 0; i < 3; i++ {
		id, err := st.EnqueueTask(context.Background(), "cleanup", map[string]any{"i": i}, 0, model.NoID(), "pending")
		if err != nil {
			t.Fatalf("第 %d 条入队失败: %v", i+1, err)
		}
		ids = append(ids, id)
	}
	// 三条都被认领成 running 后进程被强杀，没有机会写终态。
	for i := 0; i < 3; i++ {
		task, err := st.ClaimTask(context.Background())
		if err != nil || task == nil {
			t.Fatalf("第 %d 次认领失败: %v", i+1, err)
		}
	}
	// 其中一条已经用满尝试次数：再回收也不该继续重跑。
	if _, err := st.DB.Exec(`UPDATE tasks SET attempts=3 WHERE id=?`, ids[0]); err != nil {
		t.Fatal(err)
	}

	recovered, failed, err := st.RecoverInterruptedTasks(context.Background(), 3)
	if err != nil {
		t.Fatal(err)
	}
	if recovered != 2 || failed != 1 {
		t.Fatalf("回收结果应为 recovered=2 failed=1，实际 recovered=%d failed=%d", recovered, failed)
	}

	first, err := st.GetTask(context.Background(), ids[0])
	if err != nil || first == nil {
		t.Fatalf("读取第一条失败: %v", err)
	}
	if first.Status != "failed" {
		t.Fatalf("尝试次数用尽的任务应判失败，实际 %q", first.Status)
	}
	if first.Error == "" {
		t.Fatal("判失败的任务必须带原因，否则前端只有一个空错误")
	}

	second, err := st.GetTask(context.Background(), ids[1])
	if err != nil || second == nil {
		t.Fatalf("读取第二条失败: %v", err)
	}
	if second.Status != "pending" {
		t.Fatalf("未达上限的任务应重回 pending，实际 %q", second.Status)
	}
	if second.StartedAt != "" {
		t.Fatalf("重回 pending 时必须清空 started_at，实际 %q", second.StartedAt)
	}

	// 回收本身幂等：再跑一次没有 running 可处理。
	recovered, failed, err = st.RecoverInterruptedTasks(context.Background(), 3)
	if err != nil {
		t.Fatal(err)
	}
	if recovered != 0 || failed != 0 {
		t.Fatalf("二次回收应为 0/0，实际 recovered=%d failed=%d", recovered, failed)
	}

	// 回收后的 pending 任务能被再次认领，attempts 继续累加。
	claimed, err := st.ClaimTask(context.Background())
	if err != nil || claimed == nil {
		t.Fatalf("回收后的任务应可再次认领: %v", err)
	}
	if claimed.ID != ids[1] && claimed.ID != ids[2] {
		t.Fatalf("认领到了错误的任务: %s", strconv.FormatInt(claimed.ID, 10))
	}
	if claimed.Attempts != 2 {
		t.Fatalf("再次认领后 attempts 应为 2，实际 %d", claimed.Attempts)
	}
}
