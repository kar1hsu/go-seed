package management

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/kar1hsu/go-seed/pkg/xerr"
	"github.com/kar1hsu/go-seed/services/system/internal/application/jobs"
	"github.com/kar1hsu/go-seed/services/system/internal/audit"
	"github.com/kar1hsu/go-seed/services/system/internal/authorization"
	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/kar1hsu/go-seed/services/system/internal/repository"
	"github.com/kar1hsu/go-seed/services/system/resources"
	"google.golang.org/grpc/codes"
	"gorm.io/gorm"
)

type ScheduleInput struct {
	Name, Cron, Misfire string
	Enabled             bool
}

func (s *Service) ScheduleZone() string { return s.location.String() }
func (s *Service) ListSchedules(ctx context.Context, raw string, q Query) ([]model.Schedule, int64, error) {
	if err := validateQuery(q); err != nil {
		return nil, 0, err
	}
	var items []model.Schedule
	var total int64
	err := s.runData(ctx, raw, resources.ScheduleRead, false, func(tx *repository.RBAC, _ *authorization.Access) error {
		var err error
		items, total, err = tx.Schedules().List(ctx, q.Page, q.PageSize, strings.TrimSpace(q.Keyword), q.Enabled)
		return err
	})
	return items, total, err
}
func (s *Service) applySchedule(ctx context.Context, store *repository.Schedules, row *model.Schedule, in ScheduleInput) error {
	if !validName(in.Name) || !jobs.Schedulable(row.Kind) || (in.Misfire != "once" && in.Misfire != "skip") {
		return xerr.New(codes.InvalidArgument)
	}
	now, err := store.Now(ctx)
	if err != nil {
		return err
	}
	expr := strings.TrimSpace(in.Cron)
	next, err := jobs.Next(expr, now, s.location)
	if err != nil {
		return xerr.New(codes.InvalidArgument)
	}
	if !in.Enabled {
		row.NextRunAt = nil
	} else if !row.Enabled || row.Cron != expr {
		row.NextRunAt = &next
	}
	row.Cron, row.Name, row.Enabled, row.Misfire = expr, strings.TrimSpace(in.Name), in.Enabled, in.Misfire
	row.LastError, row.RetryAfter = "", nil
	row.Revision++
	return nil
}
func (s *Service) CreateSchedule(ctx context.Context, raw, kind string, in ScheduleInput) error {
	return s.runData(ctx, raw, resources.ScheduleCreate, true, func(tx *repository.RBAC, a *authorization.Access) error {
		row := &model.Schedule{Kind: kind}
		if err := s.applySchedule(ctx, tx.Schedules(), row, in); err != nil {
			return err
		}
		if err := tx.Schedules().Create(ctx, row); err != nil {
			return err
		}
		return appendAudit(ctx, tx, a, resources.ScheduleCreate, "schedule", row.ID, kind, row.Name, nil, audit.Schedule(*row))
	})
}
func lockedSchedule(ctx context.Context, tx *repository.RBAC, id uint64, revision string) (*model.Schedule, error) {
	if id == 0 {
		return nil, xerr.New(codes.InvalidArgument)
	}
	row, err := tx.Schedules().Lock(ctx, id)
	if err != nil {
		return nil, err
	}
	if revision != strconv.FormatUint(row.Revision, 10) {
		return nil, xerr.New(codes.Aborted)
	}
	return row, nil
}
func (s *Service) UpdateSchedule(ctx context.Context, raw string, id uint64, revision string, in ScheduleInput) error {
	return s.runData(ctx, raw, resources.ScheduleUpdate, true, func(tx *repository.RBAC, a *authorization.Access) error {
		row, err := lockedSchedule(ctx, tx, id, revision)
		if err != nil {
			return err
		}
		before := audit.Schedule(*row)
		if err = s.applySchedule(ctx, tx.Schedules(), row, in); err != nil {
			return err
		}
		if err = tx.Schedules().Update(ctx, row); err != nil {
			return err
		}
		return appendAudit(ctx, tx, a, resources.ScheduleUpdate, "schedule", id, row.Kind, row.Name, before, audit.Schedule(*row))
	})
}
func (s *Service) DeleteSchedule(ctx context.Context, raw string, id uint64, revision string) error {
	return s.runData(ctx, raw, resources.ScheduleDelete, true, func(tx *repository.RBAC, a *authorization.Access) error {
		row, err := lockedSchedule(ctx, tx, id, revision)
		if err != nil {
			return err
		}
		if row.Enabled || row.Builtin {
			return xerr.New(codes.FailedPrecondition)
		}
		if err = tx.Schedules().Delete(ctx, row.ID); err != nil {
			return err
		}
		return appendAudit(ctx, tx, a, resources.ScheduleDelete, "schedule", row.ID, row.Kind, row.Name, audit.Schedule(*row), nil)
	})
}
func (s *Service) RunSchedule(ctx context.Context, raw string, id uint64, revision, key string) (*model.Task, error) {
	if !validRequestKey(key) {
		return nil, xerr.New(codes.InvalidArgument)
	}
	var job *model.Task
	err := s.runData(ctx, raw, resources.ScheduleRun, true, func(tx *repository.RBAC, a *authorization.Access) error {
		row, err := lockedSchedule(ctx, tx, id, revision)
		if err != nil {
			return err
		}
		if !jobs.Schedulable(row.Kind) || !row.Enabled {
			return xerr.New(codes.FailedPrecondition)
		}
		dedup := fmt.Sprintf("manual:%d:%d:%s", id, a.Admin.ID, key)
		job, err = tx.FilesTasks().TaskByKey(ctx, dedup)
		if err == nil {
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		job = newTask(ctx, 0, row.Kind, dedup, 0)
		job.ScheduleName, job.TriggerSource = row.Name, "manual"
		if err = tx.FilesTasks().CreateTask(ctx, job); err != nil {
			return err
		}
		if err = tx.Schedules().LastTask(ctx, id, job.ID); err != nil {
			return err
		}
		return appendAudit(ctx, tx, a, resources.ScheduleRun, "schedule", id, row.Kind, row.Name, nil, audit.Snapshot{{Key: "taskId", Label: "任务编号", Values: []string{strconv.FormatUint(job.ID, 10)}}})
	})
	return job, err
}
