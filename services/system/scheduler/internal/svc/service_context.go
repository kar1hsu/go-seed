package svc

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/kar1hsu/go-seed/pkg/dbx"
	"github.com/kar1hsu/go-seed/services/system/internal/repository"
	"github.com/kar1hsu/go-seed/services/system/scheduler/internal/config"
	"github.com/kar1hsu/go-seed/services/system/scheduler/internal/schedule"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

type ServiceContext struct {
	db     *sql.DB
	cache  *redis.Redis
	Runner *schedule.Runner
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
	return &ServiceContext{db: pool, cache: cache, Runner: schedule.New(repository.NewSchedules(db), cache, c.Namespace, c.Mode, c.MySQL.Database, time.Local)}, nil
}
func (s *ServiceContext) Ready(ctx context.Context) error {
	if !s.cache.PingCtx(ctx) {
		return errors.New("scheduler Redis unavailable")
	}
	return s.db.PingContext(ctx)
}
func (s *ServiceContext) Close() { _ = s.db.Close() }
