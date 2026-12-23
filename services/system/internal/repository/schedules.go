package repository

import (
	"context"
	"time"

	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Schedules struct{ db *gorm.DB }

func NewSchedules(db *gorm.DB) *Schedules { return &Schedules{db} }
func (r *RBAC) Schedules() *Schedules     { return NewSchedules(r.db) }

func (r *Schedules) List(ctx context.Context, page, size int64, keyword, enabled string) ([]model.Schedule, int64, error) {
	q := r.db.WithContext(ctx).Model(&model.Schedule{})
	if keyword != "" {
		pattern := literalLike(keyword)
		q = q.Where("schedules.name LIKE ? ESCAPE '!' OR CONVERT(schedules.kind USING utf8mb4) LIKE ? ESCAPE '!'", pattern, pattern)
	}
	if enabled != "all" {
		q = q.Where("schedules.enabled = ?", enabled == "enabled")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []model.Schedule
	err := q.Select("schedules.*, COALESCE(tasks.status, '') AS last_status").
		Joins("LEFT JOIN tasks ON tasks.id = schedules.last_task_id").
		Order("schedules.id DESC").Offset(int((page - 1) * size)).Limit(int(size)).Find(&items).Error
	return items, total, err
}

func (r *Schedules) Create(ctx context.Context, row *model.Schedule) error {
	return r.db.WithContext(ctx).Create(row).Error
}
func (r *Schedules) Update(ctx context.Context, row *model.Schedule) error {
	return r.db.WithContext(ctx).Select("name", "cron", "misfire", "enabled", "next_run_at", "revision", "retry_after", "last_error").Updates(row).Error
}
func (r *Schedules) Delete(ctx context.Context, id uint64) error {
	return r.db.WithContext(ctx).Delete(&model.Schedule{}, id).Error
}
func (r *Schedules) Lock(ctx context.Context, id uint64) (*model.Schedule, error) {
	var row model.Schedule
	err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, id).Error
	return &row, err
}
func (r *Schedules) LastTask(ctx context.Context, id, taskID uint64) error {
	return r.db.WithContext(ctx).Model(&model.Schedule{}).Where("id = ?", id).Update("last_task_id", taskID).Error
}

// The database clock is shared by replicas. A candidate is never executed without
// re-reading its current state under a row lock.
func (r *Schedules) Now(ctx context.Context) (time.Time, error) {
	return databaseTime(ctx, r.db)
}
func (r *Schedules) Due(ctx context.Context) ([]model.Schedule, error) {
	var rows []model.Schedule
	err := r.db.WithContext(ctx).Select("id", "next_run_at", "revision").Where("enabled = 1 AND next_run_at <= UTC_TIMESTAMP(6) AND (retry_after IS NULL OR retry_after <= UTC_TIMESTAMP(6))").Order("next_run_at, id").Limit(100).Find(&rows).Error
	return rows, err
}
func (r *Schedules) Transaction(ctx context.Context, fn func(*Schedules, *FilesTasks) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return fn(NewSchedules(tx), NewFilesTasks(tx)) })
}
func (r *Schedules) Advance(ctx context.Context, id uint64, next time.Time) error {
	return r.db.WithContext(ctx).Model(&model.Schedule{}).Where("id = ?", id).Updates(map[string]any{"next_run_at": next, "retry_after": nil, "last_error": ""}).Error
}

// Back off only the exact snapshot that failed. An edit or another replica's
// successful advance must never be delayed by this stale failure.
func (r *Schedules) Defer(ctx context.Context, row model.Schedule, reason string) error {
	return r.db.WithContext(ctx).Model(&model.Schedule{}).
		Where("id=? AND enabled=1 AND revision=? AND next_run_at=? AND (retry_after IS NULL OR retry_after<=UTC_TIMESTAMP(6))", row.ID, row.Revision, row.NextRunAt).
		Updates(map[string]any{"retry_after": gorm.Expr("UTC_TIMESTAMP(6)+INTERVAL 1 MINUTE"), "last_error": reason}).Error
}
