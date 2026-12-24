package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/hibiken/asynq"
	"github.com/kar1hsu/go-seed/services/system/internal/task"
)

func TestHourlyScheduleKeepsUTCSlotAndRetryIdentity(t *testing.T) {
	now := time.Date(2026, 12, 24, 15, 42, 8, 0, time.FixedZone("local", 5*3600+1800))
	start := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	unavailable := errors.New("redis unavailable")
	var calls int
	for _, tc := range []struct {
		at, slot     time.Time
		result, want error
	}{
		{now, start, nil, nil},
		{now.Add(10 * time.Second), start, asynq.ErrTaskIDConflict, nil},
		{now.Add(time.Hour), start.Add(time.Hour), unavailable, unavailable},
	} {
		err := submit(t.Context(), func(ctx context.Context, msg *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error) {
			calls++
			var p task.Schedule
			if err := json.Unmarshal(msg.Payload(), &p); err != nil || p.Slot != tc.slot.Unix() || msg.Type() != task.Tick {
				t.Fatal(p, msg.Type(), err)
			}
			values := map[asynq.OptionType]any{}
			for _, o := range opts {
				values[o.Type()] = o.Value()
			}
			if values[asynq.QueueOpt] != "client_tasks" || values[asynq.TaskIDOpt] != fmt.Sprintf("cleanup-tick-%d", p.Slot) ||
				values[asynq.MaxRetryOpt] != 100 || values[asynq.TimeoutOpt] != 10*time.Second || values[asynq.RetentionOpt] != 48*time.Hour {
				t.Fatal(values)
			}
			return nil, tc.result
		}, "client_tasks", tc.at)
		if !errors.Is(err, tc.want) {
			t.Fatal(err)
		}
	}
	if calls != 3 {
		t.Fatal("missed scan", calls)
	}
}
