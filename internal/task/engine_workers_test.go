package task

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Felix2yu/fengyue/internal/config"
	"github.com/Felix2yu/fengyue/internal/store"
)

func workerCount(e *Engine) int {
	e.workersMu.Lock()
	defer e.workersMu.Unlock()
	return len(e.workers)
}

// TestWorkerConcurrencyAppliesWithoutRestart 验证 Worker.Concurrency 热生效：
// 改配置后 applyWorkers 立即增减 worker，无需重启进程。
func TestWorkerConcurrencyAppliesWithoutRestart(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	st, err := store.Open(context.Background(), dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	e := New(config.Config{DataDir: dataDir}, st)
	defer e.Stop()

	settings, err := st.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	settings.Worker.Concurrency = 3
	if err := st.SaveSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	e.applyWorkers()
	if got := workerCount(e); got != 3 {
		t.Fatalf("扩容后 worker = %d, want 3", got)
	}

	// 缩容：跟踪数立即减少，退出中的 worker 不再计入。
	settings.Worker.Concurrency = 1
	if err := st.SaveSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	e.applyWorkers()
	if got := workerCount(e); got != 1 {
		t.Fatalf("缩容后 worker = %d, want 1", got)
	}

	// 越界配置被钳制到上限。
	settings.Worker.Concurrency = 5000
	if err := st.SaveSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	e.applyWorkers()
	if got := workerCount(e); got != config.MaxWorkerConcurrency {
		t.Fatalf("钳制后 worker = %d, want %d", got, config.MaxWorkerConcurrency)
	}

	// 通知不阻塞：满缓冲时重复调用直接返回。
	e.NotifyConfigChanged()
	e.NotifyConfigChanged()
}
