package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/kar1hsu/go-seed/pkg/logpolicy"
	"github.com/kar1hsu/go-seed/pkg/taskx"
	"github.com/kar1hsu/go-seed/pkg/timezone"
	"github.com/kar1hsu/go-seed/services/scheduler/internal/config"
	"github.com/kar1hsu/go-seed/services/scheduler/internal/svc"
	"github.com/robfig/cron/v3"
	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
)

func main() {
	if err := timezone.Configure(); err != nil {
		log.Fatal(err)
	}
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	path := flag.String("f", "services/scheduler/etc/scheduler.yaml", "configuration")
	flag.Parse()
	var c config.Config
	conf.MustLoad(*path, &c, conf.UseEnv())
	stopLogs, err := logpolicy.Configure(&c.Log)
	if err != nil {
		return err
	}
	defer stopLogs()
	if err := c.SetUp(); err != nil {
		return err
	}
	defer logx.Close()
	s, err := svc.New(c)
	if err != nil {
		return err
	}
	defer s.Close()
	logx.Infow("service starting", logx.Field("service", c.Name))
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()
	health := taskx.HealthServer(c.ListenOn, s.Ready)
	var listenerError error
	failed := make(chan error, 1)
	go func() { failed <- health.ListenAndServe() }()
	// Scan at startup and skip overlaps while a previous pass is still running.
	runner := cron.New(cron.WithChain(cron.SkipIfStillRunning(cron.DiscardLogger)))
	scan := func() {
		call, stop := context.WithTimeout(ctx, 4*time.Second)
		defer stop()
		if err := s.Registry.Scan(call); err != nil && ctx.Err() == nil {
			logx.Errorw("schedule scan failed; due entries will be retried")
		}
	}
	runner.Schedule(cron.Every(5*time.Second), cron.FuncJob(scan))
	scan()
	runner.Start()
	select {
	case <-ctx.Done():
	case err = <-failed:
		if err != http.ErrServerClosed {
			listenerError = err
		}
	}
	cancel()
	<-runner.Stop().Done()
	stopCtx, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	_ = health.Shutdown(stopCtx)
	return listenerError
}
