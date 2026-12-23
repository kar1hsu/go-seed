package jobs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/kar1hsu/go-seed/services/system/internal/repository"
	"github.com/kar1hsu/go-seed/services/system/internal/task"
	"github.com/robfig/cron/v3"
	"gorm.io/gorm"
)

// Only jobs that need neither an owner nor an arbitrary payload can be scheduled.
type Kind struct{ Code, Name string }

func ScheduleKinds() []Kind { return []Kind{{task.Cleanup, "清理过期上传与残留文件"}} }
func Registered(kind string) bool {
	for _, item := range ScheduleKinds() {
		if item.Code == kind {
			return true
		}
	}
	return false
}

// Use only the five calendar fields. Never accept a job-specific time zone,
// descriptors, seconds or unbounded free-form expressions from the admin API.
func Next(expr string, now time.Time, location *time.Location) (time.Time, error) {
	if len(expr) > 128 || len(strings.Fields(expr)) != 5 || strings.ContainsAny(expr, "@=\r\n") {
		return time.Time{}, errors.New("expected five cron fields")
	}
	spec, err := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow).Parse(expr)
	if err != nil {
		return time.Time{}, err
	}
	next := spec.Next(now.In(location))
	if next.IsZero() {
		return time.Time{}, errors.New("schedule has no next occurrence")
	}
	return next.UTC(), nil
}

// Do not update the editable revision when only the execution cursor changes.
func FireDue(ctx context.Context, store *repository.Schedules, candidate model.Schedule, location *time.Location) error {
	var reason string
	err := store.Transaction(ctx, func(tx *repository.Schedules, tasks *repository.FilesTasks) error {
		row, err := tx.Lock(ctx, candidate.ID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if !row.Enabled || row.NextRunAt == nil || candidate.NextRunAt == nil || !row.NextRunAt.Equal(*candidate.NextRunAt) {
			return nil
		}
		now, err := tx.Now(ctx)
		if err != nil {
			return err
		}
		if now.Before(*row.NextRunAt) || (row.RetryAfter != nil && row.RetryAfter.After(now)) {
			return nil
		}
		if !Registered(row.Kind) || (row.Misfire != "once" && row.Misfire != "skip") {
			reason = "不支持的任务类型或补跑策略"
			return errors.New(reason)
		}
		next, err := Next(row.Cron, now, location)
		if err != nil {
			reason = "Cron 表达式无可用执行时间"
			return err
		}
		// Collapse downtime to one run, or skip missed minutes. A current
		// minute that is also due must not be lost after an outage.
		slot := *row.NextRunAt
		if now.Sub(slot) >= time.Minute {
			minute := now.Truncate(time.Minute)
			current, err := Next(row.Cron, minute.Add(-time.Minute), location)
			if err != nil {
				return err
			}
			if current.Equal(minute) {
				slot = minute
			} else if row.Misfire == "skip" {
				return tx.Advance(ctx, row.ID, next)
			}
		}
		key := fmt.Sprintf("schedule:%d:%d", row.ID, slot.Unix())
		// Reuse the old built-in hourly key across a rolling migration.
		if row.Builtin {
			key = fmt.Sprintf("upload-cleanup:%d", slot.Unix())
		}
		job, err := tasks.TaskByKey(ctx, key)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			job = &model.Task{Kind: row.Kind, ScheduleName: row.Name, TriggerSource: "cron", ScheduledAt: &slot, DedupKey: key, Status: "pending", Generation: 1, MaxAttempts: 5}
			err = tasks.CreateTask(ctx, job)
		}
		if err != nil {
			return err
		}
		if err = tx.LastTask(ctx, row.ID, job.ID); err != nil {
			return err
		}
		return tx.Advance(ctx, row.ID, next)
	})

	if err == nil || ctx.Err() != nil {
		return err
	}
	if reason == "" {
		reason = "任务登记失败"
	}
	return errors.Join(err, store.Defer(ctx, candidate, reason))
}
