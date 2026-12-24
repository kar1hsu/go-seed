package jobs

import (
	"context"
	"errors"
	"testing"

	"github.com/kar1hsu/go-seed/pkg/taskx"
	"github.com/kar1hsu/go-seed/services/system/internal/task"
)

func TestUnknownAndInvalidMessagesAreRejectedBeforeProcessing(t *testing.T) {
	worker, err := taskx.NewWorker(Worker(nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []struct{ kind, body string }{
		{"system.execute.v1.extra", `{"id":1,"generation":1}`},
		{"system.execute.v2", `{"id":1,"generation":1}`},
		{task.Tick, "invalid"},
		{task.Tick, `{"slot":1}`},
		{task.Execute, "invalid"},
		{task.Execute, `{"id":1}`},
		{task.Execute, `{"id":0,"generation":1}`},
		{task.Execute, `{"id":1,"generation":-1}`},
	} {
		if err := worker.Handle(context.Background(), m.kind, []byte(m.body)); !errors.Is(err, taskx.ErrMalformed) {
			t.Fatalf("accepted %#v: %v", m, err)
		}
	}
}
