package svc

import (
	"context"
	"errors"

	"github.com/kar1hsu/go-seed/pkg/dbx"
	"github.com/kar1hsu/go-seed/pkg/storage"
	"github.com/kar1hsu/go-seed/pkg/taskx"
	"github.com/kar1hsu/go-seed/services/internal/jobs"
	"github.com/kar1hsu/go-seed/services/worker/internal/config"
	"gorm.io/gorm"
)

type ServiceContext struct {
	DB       *gorm.DB
	Objects  storage.Store
	Registry *taskx.Worker
	Broker   *taskx.Broker
}

func New(c config.Config) (*ServiceContext, error) {
	if err := c.Queue.Validate(); err != nil {
		return nil, err
	}
	objects, err := storage.New(c.Storage)
	if err != nil {
		return nil, err
	}
	db, err := dbx.OpenMySQL(c.MySQL)
	if err != nil {
		return nil, err
	}
	registry, err := jobs.NewWorker(db, objects)
	if err != nil {
		if pool, dbErr := db.DB(); dbErr == nil {
			_ = pool.Close()
		}
		return nil, err
	}
	return &ServiceContext{
		DB: db, Objects: objects, Registry: registry,
		Broker: &taskx.Broker{Config: c.Queue, Concurrency: c.Concurrency},
	}, nil
}

func (s *ServiceContext) Ready(ctx context.Context) error {
	db, err := s.DB.DB()
	if err != nil {
		return err
	}
	if err = db.PingContext(ctx); err != nil {
		return err
	}
	if !s.Broker.Ready() {
		return errors.New("RabbitMQ consumer not ready")
	}
	return s.Objects.Check(ctx)
}

func (s *ServiceContext) Close() {
	if db, err := s.DB.DB(); err == nil {
		db.Close()
	}
}
