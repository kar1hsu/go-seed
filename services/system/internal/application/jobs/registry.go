package jobs

import (
	"context"
	"sort"
	"time"

	"github.com/kar1hsu/go-seed/pkg/xerr"
	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/kar1hsu/go-seed/services/system/internal/task"
	"google.golang.org/grpc/codes"
)

type definition struct {
	scheduleName string // Only ownerless, payload-free jobs may opt in.
	run          func(*Service, context.Context, *model.Task) (int64, string, error)
}

// Keys are persisted, versioned task kinds. Duplicate constant keys fail the build.
var definitions = map[string]definition{
	task.Export: {run: (*Service).export},
	task.Delete: {
		run: func(s *Service, ctx context.Context, job *model.Task) (int64, string, error) {
			return 0, "", s.deleteFile(ctx, job, job.FileID, time.Time{})
		},
	},
	task.Cleanup: {
		scheduleName: "清理过期上传与残留文件",
		run: func(s *Service, ctx context.Context, job *model.Task) (int64, string, error) {
			return 0, "", s.cleanup(ctx, job)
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

type Kind struct{ Code, Name string }

func Schedulable(kind string) bool {
	d := definitions[kind]
	return d.run != nil && d.scheduleName != ""
}

// Use the same allowlist for the admin picker, edits, manual runs and due scans.
func ScheduleKinds() []Kind {
	var kinds []Kind
	for code, d := range definitions {
		if Schedulable(code) {
			kinds = append(kinds, Kind{Code: code, Name: d.scheduleName})
		}
	}
	sort.Slice(kinds, func(i, j int) bool { return kinds[i].Code < kinds[j].Code })
	return kinds
}
