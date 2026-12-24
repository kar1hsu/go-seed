package jobs

import (
	"context"

	"github.com/kar1hsu/go-seed/pkg/xerr"
	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/kar1hsu/go-seed/services/system/internal/task"
	"google.golang.org/grpc/codes"
)

type definition struct {
	run func(*Service, context.Context, *model.Task) (int64, string, error)
}

// Keys are persisted, versioned task kinds. Duplicate constant keys fail the build.
var definitions = map[string]definition{
	task.Export: {run: (*Service).export},
	task.Delete: {
		run: func(s *Service, ctx context.Context, job *model.Task) (int64, string, error) {
			return 0, "", s.deleteFile(ctx, job.FileID)
		},
	},
	task.Cleanup: {
		run: func(s *Service, ctx context.Context, job *model.Task) (int64, string, error) {
			return 0, "", s.cleanup(ctx)
		},
	},
}

func (s *Service) execute(ctx context.Context, job *model.Task) (int64, string, error) {
	run := definitions[job.Kind].run
	if run == nil {
		return 0, "", xerr.New(codes.InvalidArgument)
	}
	return run(s, ctx, job)
}
