// Package task 实现持久化任务队列与副作用处理器。
package task

import (
	"context"
	"errors"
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
	// ctx 是引擎级取消源：Stop 时取消在跑任务，
	// 不让一个 30 分钟超时的长任务把优雅退出拖死。
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	// worker 池由 superviseWorkers 按热配置动态增减；
	// wake 是配置变更的即时唤醒信号（带缓冲 1，非阻塞发送）。
	wake       chan struct{}
	workersMu  sync.Mutex
	workers    map[int64]chan struct{}
	nextWorker int64
}

func New(cfg config.Config, st *store.Store) *Engine {
	// UA 每次下载时从热配置读取，设置页改完立即生效。
	res := resource.New(st, cfg.DataDir, func(ctx context.Context) string {
		settings, err := st.GetSettings(ctx)
		if err != nil {
			return ""
		}
		return settings.Scraping.ResolveUserAgent()
	})
	scraper := scrape.New(st, cfg.DataDir)
	if cfg.CDPURL != "" {
		if err := scraper.ConfigureCDP(cfg.CDPURL); err != nil {
			log.Printf("CDP 配置无效，已禁用浏览器渲染: %v", err)
		} else {
			log.Printf("外部浏览器渲染已启用: %s", cfg.CDPURL)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Engine{
		store:     st,
		scraper:   scraper,
		resources: res,
		organizer: organize.New(st, res, cfg.SafeDirs...),
		feeds:     feed.New(st),
		stop:      make(chan struct{}),
		ctx:       ctx,
		cancel:    cancel,
		wake:      make(chan struct{}, 1),
		workers:   map[int64]chan struct{}{},
	}
}

// MaxAttempts 是单条任务的最大尝试次数（含进程中断后的重跑）。
const MaxAttempts = 3

// Start 启动 N 个 worker；N 与轮询间隔都由热配置决定。
func (e *Engine) Start() {
	ctx, cancel := context.WithTimeout(e.ctx, time.Minute)
	defer cancel()
	recovered, failed, err := e.store.RecoverInterruptedTasks(ctx, MaxAttempts)
	if err != nil {
		log.Printf("回收中断任务失败: %v", err)
	} else if recovered > 0 || failed > 0 {
		log.Printf("回收中断任务：重新排队 %d 条，判定失败 %d 条", recovered, failed)
	}
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		e.superviseWorkers()
	}()
}

func (e *Engine) Stop() {
	close(e.stop)
	e.cancel()
	e.wg.Wait()
}

func (e *Engine) SetPaused(paused bool) { e.paused.Store(paused) }
func (e *Engine) IsPaused() bool        { return e.paused.Load() }

// NotifyConfigChanged 通知 worker 监督者立即按新配置对账（非阻塞）。
// PATCH /api/config 成功后调用，实现 Worker.Concurrency 热生效。
func (e *Engine) NotifyConfigChanged() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

// superviseWorkers 维持 worker 数与热配置一致：配置变更立即增减，
// 平时每 3 秒兜底对账一次（防信号丢失）。
func (e *Engine) superviseWorkers() {
	e.applyWorkers()
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-e.stop:
			return
		case <-e.wake:
		case <-ticker.C:
		}
		e.applyWorkers()
	}
}

// applyWorkers 按当前热配置把 worker 数调整到目标值。
// 缩容只发停止信号：worker 手头任务跑完即退出，不打断执行中的任务。
func (e *Engine) applyWorkers() {
	ctx, cancel := context.WithTimeout(e.ctx, 10*time.Second)
	defer cancel()
	target := 2
	if settings, err := e.store.GetSettings(ctx); err == nil {
		target = settings.Worker.Concurrency
	}
	if target > config.MaxWorkerConcurrency {
		target = config.MaxWorkerConcurrency
	}
	if target < 1 {
		target = 1
	}
	e.workersMu.Lock()
	defer e.workersMu.Unlock()
	for len(e.workers) < target {
		e.nextWorker++
		id := e.nextWorker
		stopCh := make(chan struct{})
		e.workers[id] = stopCh
		e.wg.Add(1)
		go func() {
			defer e.wg.Done()
			e.worker(stopCh)
		}()
	}
	for len(e.workers) > target {
		for id, stopCh := range e.workers {
			close(stopCh)
			delete(e.workers, id)
			break
		}
	}
}

// worker 单个任务循环；stopCh 用于缩容时单独退出。
func (e *Engine) worker(stopCh chan struct{}) {
	for {
		select {
		case <-e.stop:
			return
		case <-stopCh:
			return
		default:
		}
		if e.paused.Load() {
			if !e.sleepOrStop(stopCh, 300*time.Millisecond) {
				return
			}
			continue
		}
		t, err := e.store.ClaimTask(e.ctx)
		if err != nil {
			log.Printf("认领任务失败: %v", err)
			if !e.sleepOrStop(stopCh, time.Second) {
				return
			}
			continue
		}
		if t == nil {
			wait := 300 * time.Millisecond
			if settings, err := e.store.GetSettings(e.ctx); err == nil {
				wait = time.Duration(settings.Worker.PollMS) * time.Millisecond
			}
			if !e.sleepOrStop(stopCh, wait) {
				return
			}
			continue
		}
		e.run(t)
	}
}

// sleepOrStop 等待 d；期间收到引擎停止或缩容信号立即返回 false。
func (e *Engine) sleepOrStop(stopCh chan struct{}, d time.Duration) bool {
	select {
	case <-e.stop:
		return false
	case <-stopCh:
		return false
	case <-time.After(d):
		return true
	}
}

func (e *Engine) run(t *model.Task) {
	ctx, cancel := context.WithTimeout(e.ctx, 30*time.Minute)
	defer cancel()
	e.store.AppendAppLog(ctx, "info", "worker", fmt.Sprintf("任务 #%d %s 开始", t.ID, t.Type), t.ID)
	log := func(text string) {
		if err := e.store.AppendTaskLog(ctx, t.ID, "info", text); err != nil {
			fmt.Printf("写任务日志失败: %v\n", err)
		}
	}
	result, err := e.handle(ctx, t, log)
	if err != nil {
		// 关键字段缺失属于「有产出但不完整」，与硬失败分开落库，
		// 避免把半成品冒充成 success，也避免和彻底失败共用同一种处理口径。
		var incomplete *incompleteError
		if errors.As(err, &incomplete) {
			log("不完整: " + incomplete.Error())
			e.store.AppendAppLog(ctx, "warn", "worker", fmt.Sprintf("任务 #%d 结果不完整: %s", t.ID, incomplete.Error()), t.ID)
			if finishErr := e.store.FinishTask(ctx, t.ID, "partial", result, incomplete.Error()); finishErr != nil {
				fmt.Printf("写任务终态失败: %v\n", finishErr)
			}
			return
		}
		log("失败: " + err.Error())
		e.store.AppendAppLog(ctx, "error", "worker", fmt.Sprintf("任务 #%d 失败: %s", t.ID, err.Error()), t.ID)
		if finishErr := e.store.FinishTask(ctx, t.ID, "failed", result, err.Error()); finishErr != nil {
			fmt.Printf("写任务终态失败: %v\n", finishErr)
		}
		return
	}
	if finishErr := e.store.FinishTask(ctx, t.ID, "success", result, ""); finishErr != nil {
		fmt.Printf("写任务终态失败: %v\n", finishErr)
	} else {
		e.store.AppendAppLog(ctx, "info", "worker", fmt.Sprintf("任务 #%d 完成", t.ID), t.ID)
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
func (e *Engine) Enqueue(ctx context.Context, taskType string, payload any, priority int, parent model.OptID) (int64, error) {
	return e.store.EnqueueTask(ctx, taskType, payload, priority, parent, "pending")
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
		if _, err := fmt.Sscanf(v, "%d", &n); err != nil {
			return 0
		}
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
