package svc

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/kar1hsu/go-seed/pkg/dbx"
	"github.com/kar1hsu/go-seed/pkg/taskx"
	"github.com/kar1hsu/go-seed/services/internal/jobs"
	"github.com/kar1hsu/go-seed/services/scheduler/internal/config"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

type ServiceContext struct {
	db       *sql.DB
	cache    *redis.Redis
	Registry *taskx.Scheduler
}

func New(c config.Config) (*ServiceContext, error) {
	cache, err := redis.NewRedis(c.Cache)
	if err != nil {
		return nil, err
	}
	db, err := dbx.OpenMySQL(c.MySQL)
	if err != nil {
		return nil, err
	}
	pool, err := db.DB()
	if err != nil {
		return nil, err
	}
	locks := taskx.NewSlotLocker(cache, c.Namespace, c.Mode, c.MySQL.Database)
	registry, err := jobs.NewScheduler(db, locks, time.Local)
	if err != nil {
		_ = pool.Close()
		return nil, err
	}
	return &ServiceContext{db: pool, cache: cache, Registry: registry}, nil
}

func (s *ServiceContext) Ready(ctx context.Context) error {
	if !s.cache.PingCtx(ctx) {
		return errors.New("scheduler Redis unavailable")
	}
	return s.db.PingContext(ctx)
}

func (s *ServiceContext) Close() { _ = s.db.Close() }
