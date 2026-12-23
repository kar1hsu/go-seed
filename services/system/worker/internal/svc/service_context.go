package svc

import (
	"context"
	"errors"
	"github.com/kar1hsu/go-seed/pkg/dbx"
	"github.com/kar1hsu/go-seed/pkg/storage"
	"github.com/kar1hsu/go-seed/pkg/taskx"
	"github.com/kar1hsu/go-seed/services/system/internal/application/jobs"
	"github.com/kar1hsu/go-seed/services/system/internal/authorization"
	"github.com/kar1hsu/go-seed/services/system/internal/repository"
	"github.com/kar1hsu/go-seed/services/system/worker/internal/config"
	"gorm.io/gorm"
)

type ServiceContext struct {
	DB      *gorm.DB
	Objects storage.Store
	Jobs    *jobs.Service
	Broker  *taskx.Broker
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
	jobsSvc := jobs.New(repository.NewFilesTasks(db), repository.NewRBAC(db), authorization.NewDeferred(), objects)
	jobsSvc.SetAuditRetention(c.AuditRetentionDays)
	return &ServiceContext{DB: db, Objects: objects, Jobs: jobsSvc, Broker: &taskx.Broker{Config: c.Queue, Concurrency: c.Concurrency}}, nil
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
