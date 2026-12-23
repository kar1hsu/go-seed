package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/kar1hsu/go-seed/services/system/internal/repository"
)

var errLostLease = errors.New("execution lease lost")

func (s *Service) checkOwner(ctx context.Context, job *model.Task) error {
	ok, err := s.store.OwnsExecution(ctx, job)
	if err != nil {
		return err
	}
	if !ok {
		return errLostLease
	}
	return nil
}

// The execution budget is independent of renewal. Cancellation stops further
// side effects. The final transaction still checks ownership under lock.
func (s *Service) keepLease(parent context.Context, job *model.Task) (context.Context, func()) {
	ctx, cancel := context.WithTimeout(parent, 50*time.Second)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(repository.ExecutionLease / 6)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				call, stop := context.WithTimeout(ctx, 3*time.Second)
				ok, err := s.store.RenewExecution(call, job)
				stop()
				if err != nil || !ok {
					cancel()
					return
				}
			}
		}
	}()
	return ctx, func() { cancel(); <-done }
}
