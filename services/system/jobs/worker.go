// Package jobs exposes only the system domain's task registration points.
package jobs

import (
	"context"
	"encoding/json"

	"github.com/kar1hsu/go-seed/pkg/storage"
	"github.com/kar1hsu/go-seed/pkg/taskx"
	"github.com/kar1hsu/go-seed/services/system/internal/application/jobs"
	"github.com/kar1hsu/go-seed/services/system/internal/authorization"
	"github.com/kar1hsu/go-seed/services/system/internal/repository"
	"github.com/kar1hsu/go-seed/services/system/internal/task"
	"gorm.io/gorm"
)

func Worker(db *gorm.DB, objects storage.Store) taskx.WorkerModule {
	service := jobs.New(repository.NewFilesTasks(db), repository.NewRBAC(db), authorization.NewDeferred(), objects)
	return taskx.WorkerModule{
		Name: "system",
		Handlers: map[string]taskx.MessageHandler{
			task.Execute: func(ctx context.Context, body []byte) error {
				payload, err := task.Decode(body)
				if err != nil {
					return taskx.ErrMalformed
				}
				return service.Process(ctx, payload)
			},
			task.Tick: service.Schedule,
		},
		Dispatch: func(ctx context.Context, publish taskx.Publish) error {
			return service.Dispatch(ctx, func(ctx context.Context, id string, payload task.Payload) error {
				body, err := json.Marshal(payload)
				if err != nil {
					return err
				}
				return publish(ctx, id, task.Execute, body)
			})
		},
	}
}
