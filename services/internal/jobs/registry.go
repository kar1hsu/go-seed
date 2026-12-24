// Package jobs is the composition root for the task processes. Add a domain
// here without exposing its private models, payloads or database transactions.
package jobs

import (
	"github.com/kar1hsu/go-seed/pkg/storage"
	"github.com/kar1hsu/go-seed/pkg/taskx"
	systemjobs "github.com/kar1hsu/go-seed/services/system/jobs"
	"gorm.io/gorm"
)

func NewWorker(systemDB *gorm.DB, objects storage.Store) (*taskx.Worker, error) {
	return taskx.NewWorker(
		systemjobs.Worker(systemDB, objects),
	)
}

func NewScheduler(enqueue taskx.Enqueue, queue string) (*taskx.Scheduler, error) {
	return taskx.NewScheduler(
		systemjobs.Scheduler(enqueue, queue),
	)
}
