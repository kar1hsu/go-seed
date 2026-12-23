package repository

import (
	"context"
	"errors"
	"time"

	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"gorm.io/gorm"
)

// All decisions about eligibility and ownership use the same MySQL clock.
func (r *FilesTasks) Now(ctx context.Context) (time.Time, error) {
	return databaseTime(ctx, r.db)
}
func databaseTime(ctx context.Context, db *gorm.DB) (time.Time, error) {
	var now time.Time
	err := db.WithContext(ctx).Raw("SELECT UTC_TIMESTAMP(6)").Row().Scan(&now)
	return now, err
}

const deliveryEligible = `o.available_at <= UTC_TIMESTAMP(6) AND t.generation = o.generation
 AND t.next_run_at <= UTC_TIMESTAMP(6)
 AND ((t.status='pending' AND (o.delivered_at IS NULL OR o.delivered_at <= UTC_TIMESTAMP(6) - INTERVAL 10 MINUTE))
 OR (t.status='running' AND (t.lease_until IS NULL OR t.lease_until <= UTC_TIMESTAMP(6))))`

func (r *FilesTasks) PendingOutbox(ctx context.Context) ([]model.TaskOutbox, error) {
	var rows []model.TaskOutbox
	err := r.db.WithContext(ctx).Table("task_outbox AS o").Select("o.*").Joins("JOIN tasks AS t ON t.id=o.task_id").
		Where(deliveryEligible).Order("o.available_at, o.task_id").Limit(50).Find(&rows).Error
	return rows, err
}

// Delivery is a CAS version. Bump it on execution claim too, so a confirm
// arriving after a fast consumer cannot postpone a business retry.
func (r *FilesTasks) ReserveDelivery(ctx context.Context, o model.TaskOutbox) (bool, error) {
	result := r.db.WithContext(ctx).Exec(`UPDATE task_outbox o JOIN tasks t ON t.id=o.task_id
 SET o.delivery=o.delivery+1,o.available_at=UTC_TIMESTAMP(6)+INTERVAL 30 SECOND,o.delivered_at=NULL
 WHERE o.task_id=? AND o.generation=? AND o.delivery=? AND o.available_at=? AND `+deliveryEligible,
		o.TaskID, o.Generation, o.Delivery, o.AvailableAt)
	return result.RowsAffected == 1, result.Error
}

// Short leases recover uncertain publishes. A confirmed delivery is checked
// only after a much longer absence of consumer progress.
func (r *FilesTasks) Delivered(ctx context.Context, o model.TaskOutbox) error {
	return r.db.WithContext(ctx).Exec(`UPDATE task_outbox SET delivered_at=UTC_TIMESTAMP(6),available_at=UTC_TIMESTAMP(6)+INTERVAL 10 MINUTE
 WHERE task_id=? AND generation=? AND delivery=? AND delivered_at IS NULL`, o.TaskID, o.Generation, o.Delivery+1).Error
}

func (r *FilesTasks) StartExecution(ctx context.Context, t *model.Task) error {
	result := r.db.WithContext(ctx).Exec(`UPDATE task_outbox SET delivery=delivery+1, delivered_at=NULL, available_at=?
 WHERE task_id=? AND generation=?`, t.LeaseUntil, t.ID, t.Generation)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errors.New("task does not have a matching outbox")
	}
	return nil
}

const ExecutionLease = 2 * time.Minute

func (r *FilesTasks) RenewExecution(ctx context.Context, t *model.Task) (bool, error) {
	result := r.db.WithContext(ctx).Model(&model.Task{}).
		Where("id=? AND generation=? AND attempts=? AND status='running' AND lease_until>UTC_TIMESTAMP(6)", t.ID, t.Generation, t.Attempts).
		UpdateColumn("lease_until", gorm.Expr("TIMESTAMPADD(SECOND,?,UTC_TIMESTAMP(6))", int(ExecutionLease/time.Second)))
	return result.RowsAffected == 1, result.Error
}

func (r *FilesTasks) OwnsExecution(ctx context.Context, t *model.Task) (bool, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&model.Task{}).
		Where("id=? AND generation=? AND attempts=? AND status='running' AND lease_until>UTC_TIMESTAMP(6)", t.ID, t.Generation, t.Attempts).Count(&n).Error
	return n == 1, err
}
