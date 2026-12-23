package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/kar1hsu/go-seed/pkg/dbx"
	"github.com/kar1hsu/go-seed/pkg/xerr"
	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/kar1hsu/go-seed/services/system/internal/repository"
	"github.com/kar1hsu/go-seed/services/system/internal/task"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
)

var errPartialCleanup = errors.New("cleanup deferred one or more files")
var errDeletionBusy = errors.New("file deletion already claimed")

func lockOwner(ctx context.Context, r *repository.FilesTasks, job *model.Task) error {
	current, err := r.Task(ctx, job.ID, true)
	if err != nil {
		return err
	}
	now, err := r.Now(ctx)
	if err != nil {
		return err
	}
	if !sameAttempt(current, job, now) {
		return errLostLease
	}
	return nil
}

func (s *Service) deleteFile(ctx context.Context, job *model.Task, id uint64, cutoff time.Time) error {
	var key string
	// Serialize transitions from pending with upload completion and manual retry.
	err := s.rbac.Transaction(ctx, true, func(tx *repository.RBAC) error {
		r := tx.FilesTasks()
		if err := lockOwner(ctx, r, job); err != nil {
			return err
		}
		claimed, err := r.ClaimDeletion(ctx, job, id, cutoff)
		if err != nil {
			return err
		}
		if !claimed && job.Kind == task.Cleanup {
			return nil
		}
		f, err := r.File(ctx, id)
		if err != nil {
			return err
		}
		if !claimed {
			switch f.Status {
			case "deleted":
				return nil
			case "deleting":
				return errDeletionBusy
			default:
				return xerr.New(codes.FailedPrecondition)
			}
		}
		key = f.ObjectKey
		return nil
	})
	if err != nil || key == "" {
		return err
	}
	if err = s.checkOwner(ctx, job); err != nil {
		return err
	}
	removeErr := s.objects.Delete(ctx, key)
	save, stop := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer stop()
	err = s.store.Transaction(save, func(tx *repository.FilesTasks) error {
		if err := lockOwner(save, tx, job); err != nil {
			return err
		}
		changed, err := tx.FinishDeletion(save, job, id, removeErr == nil)
		if err != nil {
			return err
		}
		if !changed {
			return errLostLease
		}
		return nil
	})
	if err != nil {
		return err
	}
	if removeErr != nil && job.Kind == task.Cleanup {
		logx.WithContext(ctx).Errorw("file cleanup deferred", append(dbx.ErrorFields(removeErr), logx.Field("fileId", id))...)
		return errPartialCleanup
	}
	return removeErr
}

func (s *Service) cleanup(ctx context.Context, job *model.Task) error {
	now, err := s.store.Now(ctx)
	if err != nil {
		return err
	}
	cutoff := now.Add(-24 * time.Hour)
	rows, err := s.store.ExpiredUploads(ctx, cutoff)
	if err != nil {
		return err
	}
	var failures []error
	for _, f := range rows {
		err = s.deleteFile(ctx, job, f.ID, cutoff)
		if errors.Is(err, errPartialCleanup) {
			continue
		}
		if err != nil {
			return err
		}
	}
	// The file deferral survives process failure. Never mark this run successful
	// just because its outstanding objects are hidden by the one-hour backoff.
	count, err := s.store.DeferredCount(ctx, job.ID)
	if err != nil {
		return err
	}
	if count > 0 {
		failures = append(failures, errPartialCleanup)
	}
	if err = s.checkOwner(ctx, job); err != nil {
		return err
	}
	if s.retentionDays > 0 {
		failures = append(failures, s.rbac.Audit().Prune(ctx, now.AddDate(0, 0, -s.retentionDays)))
	}
	if err = s.checkOwner(ctx, job); err != nil {
		return err
	}
	return errors.Join(append(failures, s.objects.CleanupTemporary(ctx, cutoff))...)
}
