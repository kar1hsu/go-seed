package jobs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
	"github.com/kar1hsu/go-seed/pkg/taskx"
	"github.com/kar1hsu/go-seed/services/system/internal/task"
)

func Scheduler(enqueue taskx.Enqueue, queue string) taskx.ScheduleSource {
	return taskx.ScheduleSource{
		Name: task.Tick,
		Scan: func(ctx context.Context) error {
			return submit(ctx, enqueue, queue, time.Now())
		},
	}
}

// A stable UTC slot deduplicates retries, including restarts within the hour.
// The worker checks its database deduplication key again after Redis data loss.
func submit(ctx context.Context, enqueue taskx.Enqueue, queue string, now time.Time) error {
	slot := now.UTC().Truncate(time.Hour)
	_, err := enqueue(ctx, asynq.NewTask(task.Tick, task.TickMessage(slot)),
		asynq.Queue(queue), asynq.TaskID(fmt.Sprintf("cleanup-tick-%d", slot.Unix())),
		asynq.MaxRetry(100), asynq.Timeout(10*time.Second), asynq.Retention(48*time.Hour))
	if errors.Is(err, asynq.ErrTaskIDConflict) {
		return nil
	}
	return err
}
