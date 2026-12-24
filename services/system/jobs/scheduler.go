package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/kar1hsu/go-seed/pkg/taskx"
	"github.com/kar1hsu/go-seed/services/system/internal/application/jobs"
	"github.com/kar1hsu/go-seed/services/system/internal/repository"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

func Scheduler(db *gorm.DB, locks *taskx.SlotLocker, location *time.Location) taskx.ScheduleSource {
	const domain = "system"
	store := repository.NewSchedules(db)
	return taskx.ScheduleSource{
		Name: domain,
		Scan: func(ctx context.Context) error {
			rows, err := store.Due(ctx)
			if err != nil {
				return err
			}
			var failed []error
			for _, row := range rows {
				if err := ctx.Err(); err != nil {
					return err
				}
				err := locks.WithSlot(ctx, domain, row.ID, *row.NextRunAt, func(ctx context.Context) error {
					return jobs.FireDue(ctx, store, row, location)
				})
				if err != nil {
					logx.WithContext(ctx).Errorw("schedule registration failed", logx.Field("scheduleId", row.ID), logx.Field("slot", row.NextRunAt.Unix()))
					failed = append(failed, err)
				}
			}
			return errors.Join(failed...)
		},
	}
}
