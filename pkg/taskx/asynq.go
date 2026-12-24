package taskx

import (
	"context"
	"errors"
	"time"

	"github.com/hibiken/asynq"
)

type Enqueue func(context.Context, *asynq.Task, ...asynq.Option) (*asynq.TaskInfo, error)

// Publisher treats an already accepted delivery ID as success. Business
// completion still lives in the database, independently of Redis retention.
func Publisher(enqueue Enqueue, queue string) Publish {
	return func(ctx context.Context, id, kind string, body []byte) error {
		_, err := enqueue(ctx, asynq.NewTask(kind, body), asynq.Queue(queue), asynq.TaskID(id),
			asynq.Timeout(time.Minute), asynq.MaxRetry(10), asynq.Retention(2*time.Minute))
		if errors.Is(err, asynq.ErrTaskIDConflict) {
			return nil
		}
		return err
	}
}

func (w *Worker) ProcessTask(ctx context.Context, msg *asynq.Task) error {
	err := w.Handle(ctx, msg.Type(), msg.Payload())
	if errors.Is(err, ErrMalformed) {
		return asynq.SkipRetry
	}
	return err
}
