package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Felix2yu/fengyue/internal/api"
	"github.com/Felix2yu/fengyue/internal/backup"
	"github.com/Felix2yu/fengyue/internal/config"
	"github.com/Felix2yu/fengyue/internal/scheduler"
	"github.com/Felix2yu/fengyue/internal/store"
	"github.com/Felix2yu/fengyue/internal/task"
)

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	fs := flag.NewFlagSet("fengyue", flag.ContinueOnError)
	addr := fs.String("addr", "", "监听地址，默认 :8787")
	dataDir := fs.String("data-dir", "", "数据目录，默认 ./data 或 FENGYUE_DATA_DIR")
	showVersion := fs.Bool("version", false, "打印版本")
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	if *showVersion {
		fmt.Println(version)
		return
	}
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("读取配置失败: %v", err)
	}
	if *addr != "" {
		cfg.Addr = *addr
	}
	if *dataDir != "" {
		cfg.DataDir, err = filepath.Abs(*dataDir)
		if err != nil {
			log.Fatalf("解析数据目录失败: %v", err)
		}
	}
	if args := fs.Args(); len(args) > 0 && args[0] == "backup" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		if err := backup.Run(ctx, filepath.Join(cfg.DataDir, "fengyue.db"), os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "备份失败:", err)
			os.Exit(1)
		}
		return
	}
	run(cfg)
}

func run(cfg config.Config) {
	openCtx, openCancel := context.WithTimeout(context.Background(), time.Minute)
	defer openCancel()
	st, err := store.Open(openCtx, cfg.DataDir)
	if err != nil {
		log.Fatalf("初始化数据库失败: %v", err)
	}
	engine := task.New(cfg, st)
	engine.Start()
	sched := scheduler.New(st, engine)
	sched.Start()

	server, err := api.New(cfg, st, engine)
	if err != nil {
		log.Fatalf("初始化 HTTP 服务失败: %v", err)
	}
	httpServer := &http.Server{
		Addr:              cfg.Addr,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
	go func() {
		log.Printf("风月 %s 已启动，监听 %s，数据目录 %s", version, cfg.Addr, cfg.DataDir)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP 服务退出: %v", err)
		}
	}()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	<-signals
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		log.Printf("优雅退出失败: %v", err)
	}
	// 按依赖顺序收尾：先停调度器（不再入队）、再停引擎（取消在跑任务并等待退出）、
	// 最后关数据库。旧实现用 defer 逆序执行，且「已停止」日志打在收尾之前。
	sched.Stop()
	engine.Stop()
	if err := st.Close(); err != nil {
		log.Printf("关闭数据库失败: %v", err)
	}
	log.Println("已停止")
}
