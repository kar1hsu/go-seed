// Package schedule coordinates short registration transactions, not job execution.
package schedule

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/kar1hsu/go-seed/services/system/internal/application/jobs"
	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/kar1hsu/go-seed/services/system/internal/repository"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

type Runner struct {
	store    *repository.Schedules
	cache    *redis.Redis
	prefix   string
	location *time.Location
}

func New(store *repository.Schedules, cache *redis.Redis, namespace, mode, database string, location *time.Location) *Runner {
	return &Runner{store: store, cache: cache, prefix: namespace + ":" + mode + ":system:schedule:" + database + ":", location: location}
}

func (r *Runner) Scan(ctx context.Context) error {
	rows, err := r.store.Due(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := r.register(ctx, row); err != nil {
			logx.WithContext(ctx).Errorw("schedule registration failed", logx.Field("scheduleId", row.ID), logx.Field("slot", row.NextRunAt.Unix()))
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

func (r *Runner) register(ctx context.Context, row model.Schedule) error {
	lock := r.lock(row)
	lock.SetExpire(10)
	acquired, err := lock.AcquireCtx(ctx)
	if err != nil || !acquired {
		return err
	}
	// go-zero compares the lock owner's token before deletion. If the lease
	// expires during a pause, the DB cursor and unique key still fence duplicates.
	defer func() {
		release, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_, _ = lock.ReleaseCtx(release)
	}()
	return jobs.FireDue(ctx, r.store, row, r.location)
}

func (r *Runner) lock(row model.Schedule) *redis.RedisLock {
	return redis.NewRedisLock(r.cache, fmt.Sprintf("%s%d:%d", r.prefix, row.ID, row.NextRunAt.Unix()))
}
