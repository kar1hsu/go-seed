package repository

import (
	"context"
	"strings"

	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type FilesTasks struct{ db *gorm.DB }

func (r *RBAC) FilesTasks() *FilesTasks     { return &FilesTasks{r.db} }
func NewFilesTasks(db *gorm.DB) *FilesTasks { return &FilesTasks{db} }
func (r *FilesTasks) Transaction(ctx context.Context, fn func(*FilesTasks) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return fn(&FilesTasks{tx}) })
}
func (r *FilesTasks) File(ctx context.Context, id uint64) (*model.File, error) {
	var f model.File
	err := r.db.WithContext(ctx).First(&f, id).Error
	return &f, err
}
func (r *FilesTasks) CreateFile(ctx context.Context, f *model.File) error {
	return r.db.WithContext(ctx).Create(f).Error
}
func (r *FilesTasks) SaveFile(ctx context.Context, f *model.File) error {
	return r.db.WithContext(ctx).Save(f).Error
}
func (r *FilesTasks) ListFiles(ctx context.Context, owner uint64, page, size int64, keyword, status string) ([]model.File, int64, error) {
	q := r.db.WithContext(ctx).Model(&model.File{}).Where("owner_id = ? AND status <> 'deleted'", owner)
	if keyword != "" {
		q = q.Where("name LIKE ? ESCAPE '!'", likePattern(keyword))
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	items := []model.File{}
	err := q.Order("id DESC").Offset(int((page - 1) * size)).Limit(int(size)).Find(&items).Error
	return items, total, err
}
func likePattern(s string) string {
	return "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(s) + "%"
}
func (r *FilesTasks) Task(ctx context.Context, id uint64, lock bool) (*model.Task, error) {
	q := r.db.WithContext(ctx)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var t model.Task
	err := q.First(&t, id).Error
	return &t, err
}
func (r *FilesTasks) TaskByKey(ctx context.Context, key string) (*model.Task, error) {
	var t model.Task
	err := r.db.WithContext(ctx).Where("dedup_key = ?", key).First(&t).Error
	return &t, err
}
func (r *FilesTasks) CreateTask(ctx context.Context, t *model.Task) error {
	now, err := r.Now(ctx)
	if err != nil {
		return err
	}
	t.CreatedAt, t.UpdatedAt, t.NextRunAt = now, now, now
	if err := r.db.WithContext(ctx).Create(t).Error; err != nil {
		return err
	}
	return r.PutOutbox(ctx, t)
}
func (r *FilesTasks) SaveTask(ctx context.Context, t *model.Task) error {
	return r.db.WithContext(ctx).Save(t).Error
}
func (r *FilesTasks) PutOutbox(ctx context.Context, t *model.Task) error {
	o := model.TaskOutbox{TaskID: t.ID, Generation: t.Generation, AvailableAt: t.NextRunAt}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{DoUpdates: clause.AssignmentColumns([]string{"generation", "available_at", "delivered_at"})}).Create(&o).Error
}
func (r *FilesTasks) DropOutbox(ctx context.Context, id uint64) error {
	return r.db.WithContext(ctx).Where("task_id = ?", id).Delete(&model.TaskOutbox{}).Error
}
func (r *FilesTasks) ListTasks(ctx context.Context, owner uint64, page, size int64, keyword, status string) ([]model.Task, int64, error) {
	q := r.db.WithContext(ctx).Model(&model.Task{}).Where("owner_id IN ?", []uint64{owner, 0})
	if keyword != "" {
		// Avoid binding non-ASCII plan names to ASCII task types and trace IDs.
		pattern := literalLike(keyword)
		q = q.Where("CONVERT(kind USING utf8mb4) LIKE ? ESCAPE '!' OR schedule_name LIKE ? ESCAPE '!' OR CONVERT(trace_id USING utf8mb4) = ? OR CAST(id AS CHAR) = ?", pattern, pattern, keyword, keyword)
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	items := []model.Task{}
	err := q.Order("id DESC").Offset(int((page - 1) * size)).Limit(int(size)).Find(&items).Error
	return items, total, err
}

// A bounded, consistent export snapshot. Oversize exports fail rather than silently truncate.
func (r *FilesTasks) DictionaryExport(ctx context.Context) ([]model.Dictionary, []model.DictionaryItem, error) {
	dictionaries := []model.Dictionary{}
	items := []model.DictionaryItem{}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Order("id ASC").Limit(1001).Find(&dictionaries).Error; err != nil {
			return err
		}
		return tx.Order("dictionary_id ASC, sort ASC, value ASC").Limit(10001).Find(&items).Error
	})
	return dictionaries, items, err
}
