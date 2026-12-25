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
	"github.com/kar1hsu/go-seed/services/worker/internal/config"
	"github.com/kar1hsu/go-seed/services/worker/internal/svc"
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
	path := flag.String("f", "services/worker/etc/worker.yaml", "configuration")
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
	if err = s.Server.Start(s.Registry); err != nil {
		return err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		publish := taskx.Publisher(s.Client.EnqueueContext, c.Queue.Name)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			call, stop := context.WithTimeout(ctx, 5*time.Second)
			err := s.Registry.Dispatch(call, publish)
			stop()
			if err != nil && ctx.Err() == nil {
				logx.Errorw("outbox delivery unavailable; records remain pending")
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	health := taskx.HealthServer(c.ListenOn, s.Ready)
	var listenerError error
	failed := make(chan error, 1)
	go func() { failed <- health.ListenAndServe() }()
	select {
	case <-ctx.Done():
	case err = <-failed:
		if err != http.ErrServerClosed {
			listenerError = err
		}
	}
	cancel()
	s.Server.Shutdown()
	<-done
	stopCtx, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	_ = health.Shutdown(stopCtx)
	return listenerError
}
