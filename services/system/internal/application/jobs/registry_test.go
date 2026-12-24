package jobs

import (
	"testing"

	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/kar1hsu/go-seed/services/system/internal/task"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestRegisteredBusinessKinds(t *testing.T) {
	for _, code := range []string{task.Cleanup, task.Delete, task.Export} {
		if definitions[code].run == nil {
			t.Errorf("no handler for %q", code)
		}
	}
	for _, code := range []string{"", "unknown", task.Execute} {
		_, _, err := (&Service{}).execute(t.Context(), &model.Task{Kind: code})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatal("unrecognized business kind", code, err)
		}
	}
}

func TestSchedulePickerMatchesExecutionAllowlist(t *testing.T) {
	kinds := ScheduleKinds()
	if len(kinds) != 1 || kinds[0].Code != task.Cleanup || kinds[0].Name == "" || !Schedulable(kinds[0].Code) {
		t.Fatal(kinds)
	}
	kinds[0].Code = task.Export
	if ScheduleKinds()[0].Code != task.Cleanup {
		t.Fatal("caller mutated catalog")
	}
	for _, code := range []string{task.Export, task.Delete, task.Execute, "unknown"} {
		if Schedulable(code) {
			t.Errorf("unsafe scheduled kind %q", code)
		}
	}
}
