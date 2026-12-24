package taskx

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/hibiken/asynq"
)

func TestAsynqDeliveryAndRetryPolicy(t *testing.T) {
	unavailable := errors.New("queue unavailable")
	for _, result := range []error{nil, asynq.ErrTaskIDConflict, unavailable} {
		var attempts int
		publish := Publisher(func(ctx context.Context, msg *asynq.Task, options ...asynq.Option) (*asynq.TaskInfo, error) {
			attempts++
			values := map[asynq.OptionType]any{}
			for _, o := range options {
				values[o.Type()] = o.Value()
			}
			if msg.Type() != "example.work.v1" || string(msg.Payload()) != "body" ||
				values[asynq.QueueOpt] != "shop_tasks" || values[asynq.TaskIDOpt] != "delivery-3" ||
				values[asynq.TimeoutOpt] != time.Minute || values[asynq.MaxRetryOpt] != 10 ||
				values[asynq.RetentionOpt] != 2*time.Minute {
				t.Fatal(msg.Type(), values)
			}
			return nil, result
		}, "shop_tasks")
		err := publish(t.Context(), "delivery-3", "example.work.v1", []byte("body"))
		if attempts != 1 || (result == unavailable && !errors.Is(err, unavailable)) || (result != unavailable && err != nil) {
			t.Fatal("unexpected publish result", result, err)
		}
	}
	w, err := NewWorker(WorkerModule{Name: "demo", Handlers: map[string]MessageHandler{
		"demo.execute": func(context.Context, []byte) error { return unavailable },
		"demo.invalid": func(context.Context, []byte) error { return ErrMalformed },
	}})
	if err != nil {
		t.Fatal(err)
	}
	for kind, want := range map[string]error{"demo.execute": unavailable, "demo.invalid": asynq.SkipRetry, "demo.execute.v2": asynq.SkipRetry} {
		if err := w.ProcessTask(t.Context(), asynq.NewTask(kind, nil)); !errors.Is(err, want) {
			t.Errorf("retry policy for %s: got %v, want %v", kind, err, want)
		}
	}
}
