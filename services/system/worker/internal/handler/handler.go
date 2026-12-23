package handler

import (
	"context"
	"encoding/json"

	"github.com/kar1hsu/go-seed/pkg/taskx"
	"github.com/kar1hsu/go-seed/services/system/internal/application/jobs"
	"github.com/kar1hsu/go-seed/services/system/internal/task"
)

func Consume(service *jobs.Service) taskx.Handler {
	return func(ctx context.Context, kind string, body []byte) error {
		payload, err := task.Decode(body)
		if kind != task.Execute || err != nil {
			return taskx.ErrMalformed
		}
		return service.Process(ctx, payload)
	}
}

func Dispatch(service *jobs.Service) taskx.Dispatch {
	return func(ctx context.Context, publish taskx.Publish) error {
		return service.Dispatch(ctx, func(ctx context.Context, id string, payload task.Payload) error {
			body, err := json.Marshal(payload)
			if err != nil {
				return err
			}
			return publish(ctx, id, task.Execute, body)
		})
	}
}
