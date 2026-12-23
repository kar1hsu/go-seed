package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/kar1hsu/go-seed/services/system/internal/task"
	"gorm.io/gorm"
)

// Explicit delete tasks have priority over the sweeper. Repeat the eligibility
// check while claiming the file because the earlier scan is only a snapshot.
const sweepable = `((status='pending' AND created_at < ? AND
 (source='upload' OR EXISTS(SELECT 1 FROM tasks WHERE tasks.file_id=files.id AND tasks.status='failed')))
 OR (status='deleting' AND NOT EXISTS(SELECT 1 FROM tasks WHERE tasks.file_id=files.id AND tasks.kind=? AND tasks.status IN ('pending','running'))))
 AND (cleanup_after IS NULL OR cleanup_after <= UTC_TIMESTAMP(6))`
const deletionFree = "(delete_until IS NULL OR delete_until <= UTC_TIMESTAMP(6))"

func (r *FilesTasks) ExpiredUploads(ctx context.Context, cutoff time.Time) ([]model.File, error) {
	var items []model.File
	err := r.db.WithContext(ctx).Where(sweepable, cutoff, task.Delete).Where(deletionFree).Order("id ASC").Limit(200).Find(&items).Error
	return items, err
}

func deleteOwner(job *model.Task) string {
	return fmt.Sprintf("%d:%d:%d", job.ID, job.Generation, job.Attempts)
}

// A short CAS protects both deletion paths. No SQL transaction spans storage
// I/O. The file lease outlasts the 50s execution deadline and is reclaimable.
func (r *FilesTasks) ClaimDeletion(ctx context.Context, job *model.Task, id uint64, cutoff time.Time) (bool, error) {
	q := r.db.WithContext(ctx).Model(&model.File{}).Where("id = ?", id).Where(deletionFree)
	// Use the original execution deadline. After a crash the task must not
	// become reclaimable before its own unfinished file.
	changes := map[string]any{"status": "deleting", "delete_owner": deleteOwner(job),
		"delete_until": job.LeaseUntil, "updated_at": gorm.Expr("UTC_TIMESTAMP(6)")}
	if job.Kind == task.Cleanup {
		changes["deferred_by"] = job.ID
		q = q.Where(sweepable, cutoff, task.Delete)
	} else {
		q = q.Where("status='deleting' AND id=?", job.FileID)
	}
	result := q.Updates(changes)
	return result.RowsAffected == 1, result.Error
}

func (r *FilesTasks) FinishDeletion(ctx context.Context, job *model.Task, id uint64, success bool) (bool, error) {
	changes := map[string]any{"delete_owner": "", "delete_until": nil, "updated_at": gorm.Expr("UTC_TIMESTAMP(6)")}
	if success {
		changes["status"] = "deleted"
		changes["cleanup_after"] = nil
		changes["deferred_by"] = 0
	} else if job.Kind == task.Cleanup {
		changes["cleanup_after"] = gorm.Expr("UTC_TIMESTAMP(6)+INTERVAL 1 HOUR")
	}
	result := r.db.WithContext(ctx).Model(&model.File{}).
		Where("id=? AND status='deleting' AND delete_owner=? AND delete_until>UTC_TIMESTAMP(6)", id, deleteOwner(job)).
		Updates(changes)
	return result.RowsAffected == 1, result.Error
}
func (r *FilesTasks) DeferredCount(ctx context.Context, id uint64) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.File{}).Where("deferred_by=? AND status='deleting'", id).Count(&count).Error
	return count, err
}
