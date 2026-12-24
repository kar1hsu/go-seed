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
