// Package scheduler 按 cron 表达式把计划任务入队。next_run 落库，避免重启后重复触发。
package scheduler

import (
	"log"
	"sync"
	"time"

	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/store"
	"github.com/Felix2yu/fengyue/internal/task"
	"github.com/robfig/cron/v3"
)

var parser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

type Scheduler struct {
	store  *store.Store
	engine *task.Engine
	stop   chan struct{}
	wg     sync.WaitGroup
}

func New(st *store.Store, engine *task.Engine) *Scheduler {
	return &Scheduler{store: st, engine: engine, stop: make(chan struct{})}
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
	s.wg.Wait()
}

func (s *Scheduler) tick() {
	now := time.Now()
	items, err := s.store.ListSchedules()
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
		if _, err := s.engine.Enqueue(sc.TaskType, sc.Payload, 0, model.NoID()); err != nil {
			log.Printf("计划任务 %s 入队失败: %v", sc.Name, err)
			continue
		}
		sc.LastRun = now.Format(time.RFC3339)
		sc.NextRun = sched.Next(now).Format(time.RFC3339)
		if err := s.store.UpdateSchedule(&sc); err != nil {
			log.Printf("更新计划任务 %s 失败: %v", sc.Name, err)
		}
	}
}

// NextRun 计算下一次触发时间，供 API 在创建/更新时落库。
func NextRun(expr string) (string, error) {
	sched, err := parser.Parse(expr)
	if err != nil {
		return "", err
	}
	return sched.Next(time.Now()).Format(time.RFC3339), nil
}
