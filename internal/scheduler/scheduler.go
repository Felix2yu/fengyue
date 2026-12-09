// Package scheduler 按 cron 表达式把计划任务入队，并按订阅自身的检查间隔自动拉取。
// next_run 与 last_fetch 落库，避免重启后重复触发。
package scheduler

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/Felix2yu/fengyue/internal/libraryscan"
	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/store"
	"github.com/Felix2yu/fengyue/internal/task"
	"github.com/robfig/cron/v3"
)

var parser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

// minFeedRetryFloor 是拉取失败后的最短重试间隔：last_fetch 不前进时避免每 30 秒重排。
const minFeedRetryFloor = 5 * time.Minute
const maxFeedRetryFloor = 30 * time.Minute

type Scheduler struct {
	store  *store.Store
	engine *task.Engine
	stop   chan struct{}
	// ctx 随 Stop 取消；每次 tick 在其上派生带超时的子 ctx。
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	mu     sync.Mutex
	// feedAttempts 记录本进程上次为某订阅入队拉取的时刻，只在内存里，进程重启即重置。
	feedAttempts map[int64]time.Time
}

func New(st *store.Store, engine *task.Engine) *Scheduler {
	ctx, cancel := context.WithCancel(context.Background())
	return &Scheduler{
		store: st, engine: engine, stop: make(chan struct{}),
		ctx: ctx, cancel: cancel, feedAttempts: map[int64]time.Time{},
	}
}

func (s *Scheduler) Start() {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		s.tick()
		for {
			select {
			case <-s.stop:
				return
			case <-ticker.C:
				s.tick()
			}
		}
	}()
}

func (s *Scheduler) Stop() {
	close(s.stop)
	s.cancel()
	s.wg.Wait()
}

func (s *Scheduler) tick() {
	ctx, cancel := context.WithTimeout(s.ctx, 2*time.Minute)
	defer cancel()
	s.tickSchedules(ctx)
	s.tickFeeds(ctx)
}

func (s *Scheduler) tickSchedules(ctx context.Context) {
	now := time.Now()
	items, err := s.store.ListSchedules(ctx)
	if err != nil {
		log.Printf("读取计划任务失败: %v", err)
		return
	}
	for _, sc := range items {
		if !sc.Enabled {
			continue
		}
		sched, err := parser.Parse(sc.Cron)
		if err != nil {
			log.Printf("计划任务 %s 的 cron 非法: %v", sc.Name, err)
			continue
		}
		due := sc.NextRun == ""
		if !due {
			t, err := time.Parse(time.RFC3339, sc.NextRun)
			if err != nil || !t.After(now) {
				due = true
			}
		}
		if !due {
			continue
		}
		if sc.TaskType == "scan_library" {
			s.enqueueDueLibraryScans(ctx, sc)
		} else if _, err := s.engine.Enqueue(ctx, sc.TaskType, sc.Payload, 0, model.NoID()); err != nil {
			log.Printf("计划任务 %s 入队失败: %v", sc.Name, err)
			continue
		}
		sc.LastRun = now.Format(time.RFC3339)
		sc.NextRun = sched.Next(now).Format(time.RFC3339)
		if err := s.store.UpdateSchedule(ctx, &sc); err != nil {
			log.Printf("更新计划任务 %s 失败: %v", sc.Name, err)
		}
	}
}

// tickFeeds 让订阅的 interval_min 真正生效：到期且队列里没有在跑的拉取任务时入队。
// enqueueDueLibraryScans 只在库被应用访问过且目录指纹变化时入队。
// 定时器本身不读媒体库目录，休眠盘保持休眠。
func (s *Scheduler) enqueueDueLibraryScans(ctx context.Context, sc model.Schedule) {
	cfg, err := s.store.GetSettings(ctx)
	if err != nil {
		log.Printf("读取热配置失败: %v", err)
		return
	}
	exts := map[string]bool{}
	for _, ext := range cfg.MediaExtensions {
		exts[strings.ToLower(ext)] = true
	}
	libs, err := s.store.ListLibraries(ctx)
	if err != nil {
		log.Printf("读取媒体库失败: %v", err)
		return
	}
	if id := scheduleLibraryID(sc.Payload); id > 0 {
		filtered := []model.Library{}
		for _, lib := range libs {
			if lib.ID == id {
				filtered = append(filtered, lib)
			}
		}
		libs = filtered
	}
	for _, lib := range libs {
		due, err := libraryscan.Due(ctx, s.store, lib, exts)
		if err != nil {
			log.Printf("检查媒体库 %s 变化失败: %v", lib.Name, err)
			continue
		}
		if !due {
			continue
		}
		payload := map[string]any{"library_id": lib.ID}
		raw, err := json.Marshal(payload)
		if err != nil {
			log.Printf("序列化扫描参数失败: %v", err)
			continue
		}
		active, err := s.store.HasActiveTaskWithPayload(ctx, "scan_library", string(raw))
		if err != nil || active {
			continue
		}
		if _, err := s.engine.Enqueue(ctx, "scan_library", payload, 0, model.NoID()); err != nil {
			log.Printf("计划任务 %s 入队失败: %v", sc.Name, err)
		}
	}
}

func scheduleLibraryID(payload model.JSONMap) int64 {
	switch v := payload["library_id"].(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	}
	return 0
}

func (s *Scheduler) tickFeeds(ctx context.Context) {
	feeds, err := s.store.ListFeeds(ctx)
	if err != nil {
		log.Printf("读取订阅源失败: %v", err)
		return
	}
	now := time.Now()
	for _, f := range feeds {
		if !f.Enabled || f.IntervalMin <= 0 {
			continue
		}
		interval := time.Duration(f.IntervalMin) * time.Minute
		if f.LastFetch != "" {
			if last, err := time.Parse(time.RFC3339, f.LastFetch); err == nil && now.Sub(last) < interval {
				continue
			}
		}
		if last, ok := s.attempted(f.ID); ok && now.Sub(last) < retryFloor(interval) {
			continue
		}
		payload := map[string]any{"feed_id": f.ID}
		raw, err := json.Marshal(payload)
		if err != nil {
			continue
		}
		active, err := s.store.HasActiveTaskWithPayload(ctx, "feed_fetch", string(raw))
		if err != nil {
			log.Printf("检查订阅 %s 队列状态失败: %v", f.Name, err)
			continue
		}
		if active {
			continue
		}
		if _, err := s.engine.Enqueue(ctx, "feed_fetch", payload, 0, model.NoID()); err != nil {
			log.Printf("订阅 %s 到期入队失败: %v", f.Name, err)
			continue
		}
		s.markAttempt(f.ID, now)
		log.Printf("订阅 %s 已到检查间隔（%d 分钟），已入队拉取", f.Name, f.IntervalMin)
	}
}

func retryFloor(interval time.Duration) time.Duration {
	floor := interval
	if floor < minFeedRetryFloor {
		floor = minFeedRetryFloor
	}
	if floor > maxFeedRetryFloor {
		floor = maxFeedRetryFloor
	}
	return floor
}

func (s *Scheduler) attempted(id int64) (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.feedAttempts[id]
	return t, ok
}

func (s *Scheduler) markAttempt(id int64, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.feedAttempts[id] = at
}

// NextRun 计算下一次触发时间，供 API 在创建/更新时落库。
func NextRun(expr string) (string, error) {
	sched, err := parser.Parse(expr)
	if err != nil {
		return "", err
	}
	return sched.Next(time.Now()).Format(time.RFC3339), nil
}
