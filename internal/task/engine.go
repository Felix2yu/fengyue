// Package task 实现持久化任务队列与副作用处理器。
package task

import (
	"context"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Felix2yu/fengyue/internal/config"
	"github.com/Felix2yu/fengyue/internal/feed"
	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/organize"
	"github.com/Felix2yu/fengyue/internal/resource"
	"github.com/Felix2yu/fengyue/internal/scrape"
	"github.com/Felix2yu/fengyue/internal/store"
)

// Engine 拥有 worker 池与全部副作用处理器。
type Engine struct {
	store     *store.Store
	scraper   *scrape.Service
	resources *resource.Store
	organizer *organize.Service
	feeds     *feed.Service
	paused    atomic.Bool
	stop      chan struct{}
	wg        sync.WaitGroup
}

func New(cfg config.Config, st *store.Store) *Engine {
	res := resource.New(st, cfg.DataDir)
	scraper := scrape.New(st, cfg.DataDir)
	if cfg.CDPURL != "" {
		if err := scraper.ConfigureCDP(cfg.CDPURL); err != nil {
			log.Printf("CDP 配置无效，已禁用浏览器渲染: %v", err)
		} else {
			log.Printf("外部浏览器渲染已启用: %s", cfg.CDPURL)
		}
	}
	return &Engine{
		store:     st,
		scraper:   scraper,
		resources: res,
		organizer: organize.New(st, res, cfg.SafeDirs...),
		feeds:     feed.New(st),
		stop:      make(chan struct{}),
	}
}

// MaxAttempts 是单条任务的最大尝试次数（含进程中断后的重跑）。
const MaxAttempts = 3

// Start 启动 N 个 worker；N 与轮询间隔都由热配置决定。
func (e *Engine) Start() {
	recovered, failed, err := e.store.RecoverInterruptedTasks(MaxAttempts)
	if err != nil {
		log.Printf("回收中断任务失败: %v", err)
	} else if recovered > 0 || failed > 0 {
		log.Printf("回收中断任务：重新排队 %d 条，判定失败 %d 条", recovered, failed)
	}
	cfg, err := e.store.GetSettings()
	if err != nil {
		cfg = config.DefaultSettings()
	}
	for i := 0; i < cfg.Worker.Concurrency; i++ {
		e.wg.Add(1)
		go func() {
			defer e.wg.Done()
			e.loop()
		}()
	}
}

func (e *Engine) Stop() {
	close(e.stop)
	e.wg.Wait()
}

func (e *Engine) SetPaused(paused bool) { e.paused.Store(paused) }
func (e *Engine) IsPaused() bool        { return e.paused.Load() }

func (e *Engine) loop() {
	for {
		select {
		case <-e.stop:
			return
		default:
		}
		if e.paused.Load() {
			time.Sleep(300 * time.Millisecond)
			continue
		}
		t, err := e.store.ClaimTask()
		if err != nil {
			time.Sleep(time.Second)
			continue
		}
		if t == nil {
			settings, err := e.store.GetSettings()
			wait := 300 * time.Millisecond
			if err == nil {
				wait = time.Duration(settings.Worker.PollMS) * time.Millisecond
			}
			select {
			case <-e.stop:
				return
			case <-time.After(wait):
			}
			continue
		}
		e.run(t)
	}
}

func (e *Engine) run(t *model.Task) {
	e.store.AppendAppLog("info", "worker", fmt.Sprintf("任务 #%d %s 开始", t.ID, t.Type), t.ID)
	log := func(text string) {
		if err := e.store.AppendTaskLog(t.ID, "info", text); err != nil {
			fmt.Printf("写任务日志失败: %v\n", err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	result, err := e.handle(ctx, t, log)
	if err != nil {
		log("失败: " + err.Error())
		e.store.AppendAppLog("error", "worker", fmt.Sprintf("任务 #%d 失败: %s", t.ID, err.Error()), t.ID)
		if finishErr := e.store.FinishTask(t.ID, "failed", result, err.Error()); finishErr != nil {
			fmt.Printf("写任务终态失败: %v\n", finishErr)
		}
		return
	}
	if finishErr := e.store.FinishTask(t.ID, "success", result, ""); finishErr != nil {
		fmt.Printf("写任务终态失败: %v\n", finishErr)
	} else {
		e.store.AppendAppLog("info", "worker", fmt.Sprintf("任务 #%d 完成", t.ID), t.ID)
	}
}

func (e *Engine) handle(ctx context.Context, t *model.Task, log func(string)) (model.JSONMap, error) {
	switch t.Type {
	case "scan_library":
		return e.handleScan(ctx, t, log)
	case "scrape", "rescrape":
		return e.handleScrape(ctx, t, log)
	case "organize":
		return e.handleOrganize(ctx, t, log)
	case "actor_scrape":
		return e.handleActorScrape(ctx, t, log)
	case "feed_fetch":
		return e.handleFeedFetch(ctx, t, log)
	case "cleanup":
		return e.handleCleanup(ctx, t, log)
	default:
		return nil, fmt.Errorf("未知任务类型: %s", t.Type)
	}
}

// Enqueue 入队任务。
func (e *Engine) Enqueue(taskType string, payload any, priority int, parent model.OptID) (int64, error) {
	return e.store.EnqueueTask(taskType, payload, priority, parent, "pending")
}

func stringField(p model.JSONMap, key string) string {
	if v, ok := p[key]; ok && v != nil {
		if s, ok := v.(string); ok {
			return s
		}
		return fmt.Sprint(v)
	}
	return ""
}

func intField(p model.JSONMap, key string) int64 {
	switch v := p[key].(type) {
	case float64:
		return int64(v)
	case int:
		return int64(v)
	case int64:
		return v
	case string:
		var n int64
		_, _ = fmt.Sscanf(v, "%d", &n)
		return n
	default:
		return 0
	}
}

func boolField(p model.JSONMap, key string) bool {
	switch v := p[key].(type) {
	case bool:
		return v
	case float64:
		return v != 0
	case string:
		return v == "true" || v == "1"
	default:
		return false
	}
}
