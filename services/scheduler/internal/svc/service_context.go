package svc

import (
	"context"

	"github.com/hibiken/asynq"
	"github.com/kar1hsu/go-seed/pkg/taskx"
	"github.com/kar1hsu/go-seed/services/internal/jobs"
	"github.com/kar1hsu/go-seed/services/scheduler/internal/config"
	"github.com/redis/go-redis/v9"
)

type ServiceContext struct {
	client   *asynq.Client
	Registry *taskx.Scheduler
	Redis    *redis.Client
}

func New(c config.Config) (*ServiceContext, error) {
	if err := c.Queue.Validate(); err != nil {
		return nil, err
	}
	client := asynq.NewClient(c.Queue.Redis())
	registry, err := jobs.NewScheduler(client.EnqueueContext, c.Queue.Name)
	if err != nil {
		_ = client.Close()
		return nil, err
	}
	return &ServiceContext{
		client: client, Registry: registry,
		Redis: redis.NewClient(&redis.Options{Addr: c.Queue.Addr, Password: c.Queue.Password, DB: c.Queue.DB}),
	}, nil
}

func (s *ServiceContext) Ready(ctx context.Context) error { return s.Redis.Ping(ctx).Err() }

func (s *ServiceContext) Close() {
	s.client.Close()
	s.Redis.Close()
}
