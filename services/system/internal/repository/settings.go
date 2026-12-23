package repository

import (
	"context"
	"errors"

	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"gorm.io/gorm"
)

type Settings struct{ db *gorm.DB }

func (r *RBAC) Settings() *Settings { return &Settings{r.db} }
func settingFilter(q *gorm.DB, keyword, enabled string) *gorm.DB {
	if keyword != "" {
		pattern := literalLike(keyword)
		// Codes use ascii_bin. Compare in UTF-8 so Unicode keywords can match names.
		q = q.Where("name LIKE ? ESCAPE '!' OR CONVERT(code USING utf8mb4) COLLATE utf8mb4_bin LIKE ? ESCAPE '!'", pattern, pattern)
	}
	if enabled != "all" {
		q = q.Where("enabled = ?", enabled == "enabled")
	}
	return q
}
func (r *Settings) ListDictionaries(ctx context.Context, page, size int64, keyword, enabled string) ([]model.Dictionary, int64, error) {
	q := settingFilter(r.db.WithContext(ctx).Model(&model.Dictionary{}), keyword, enabled)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	items := []model.Dictionary{}
	err := q.Select("dictionaries.*, (SELECT COUNT(*) FROM dictionary_items WHERE dictionary_id = dictionaries.id) AS item_count").Order("id DESC").Offset(int((page - 1) * size)).Limit(int(size)).Find(&items).Error
	return items, total, err
}
func (r *Settings) Dictionary(ctx context.Context, id uint64) (*model.Dictionary, error) {
	var item model.Dictionary
	err := r.db.WithContext(ctx).First(&item, id).Error
	return &item, err
}
func (r *Settings) Items(ctx context.Context, id uint64) ([]model.DictionaryItem, error) {
	items := []model.DictionaryItem{}
	err := r.db.WithContext(ctx).Where("dictionary_id = ?", id).Order("sort ASC, value ASC").Find(&items).Error
	return items, err
}
func (r *Settings) CreateDictionary(ctx context.Context, item *model.Dictionary) error {
	return r.db.WithContext(ctx).Create(item).Error
}
func (r *Settings) UpdateDictionary(ctx context.Context, item *model.Dictionary) error {
	return r.db.WithContext(ctx).Model(&model.Dictionary{}).Where("id = ?", item.ID).Updates(map[string]any{"name": item.Name, "description": item.Description, "enabled": item.Enabled, "updated_at": item.UpdatedAt}).Error
}
func (r *Settings) ReplaceItems(ctx context.Context, id uint64, items []model.DictionaryItem) error {
	if err := r.db.WithContext(ctx).Where("dictionary_id = ?", id).Delete(&model.DictionaryItem{}).Error; err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}
	rows := append([]model.DictionaryItem(nil), items...)
	for i := range rows {
		rows[i].DictionaryID = id
	}
	return r.db.WithContext(ctx).Create(&rows).Error
}
func (r *Settings) DeleteDictionary(ctx context.Context, id uint64) error {
	return r.db.WithContext(ctx).Delete(&model.Dictionary{}, id).Error
}
func (r *Settings) ListSettings(ctx context.Context, page, size int64, keyword, enabled string) ([]model.Setting, int64, error) {
	q := settingFilter(r.db.WithContext(ctx).Model(&model.Setting{}), keyword, enabled)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	items := []model.Setting{}
	// Page first so label lookups are bounded and never affect keyword matching or counts.
	pageQuery := q.Order("id DESC").Offset(int((page - 1) * size)).Limit(int(size))
	err := r.db.WithContext(ctx).Table("(?) AS s", pageQuery).
		Select("s.*, d.name AS dictionary_name, i.label AS value_label").
		Joins("LEFT JOIN dictionaries d ON d.code = s.dictionary_code").
		Joins("LEFT JOIN dictionary_items i ON i.dictionary_id = d.id AND i.value = s.value COLLATE utf8mb4_bin").
		Order("s.id DESC").Scan(&items).Error
	return items, total, err
}
func (r *Settings) Setting(ctx context.Context, id uint64) (*model.Setting, error) {
	var item model.Setting
	err := r.db.WithContext(ctx).First(&item, id).Error
	return &item, err
}
func (r *Settings) CreateSetting(ctx context.Context, item *model.Setting) error {
	return r.db.WithContext(ctx).Create(item).Error
}
func (r *Settings) UpdateSetting(ctx context.Context, item *model.Setting) error {
	return r.db.WithContext(ctx).Model(&model.Setting{}).Where("id = ?", item.ID).Updates(map[string]any{"name": item.Name, "description": item.Description, "value": item.Value, "dictionary_code": item.DictionaryCode, "enabled": item.Enabled, "updated_at": item.UpdatedAt}).Error
}
func (r *Settings) DeleteSetting(ctx context.Context, id uint64) error {
	return r.db.WithContext(ctx).Delete(&model.Setting{}, id).Error
}

// Resolve a live option in the same transaction as the setting mutation.
func (r *Settings) EnabledOption(ctx context.Context, code, value string) (string, string, error) {
	var option struct{ Name, Label string }
	err := r.db.WithContext(ctx).Table("dictionaries d").
		Select("d.name, i.label").
		Joins("JOIN dictionary_items i ON i.dictionary_id = d.id").
		Where("d.code = ? AND d.enabled = TRUE AND i.value = ? AND i.enabled = TRUE", code, value).
		Take(&option).Error
	return option.Name, option.Label, err
}

// Only distinct values are needed, even when many settings share the same option.
func (r *Settings) ReferencedValues(ctx context.Context, code string) ([]string, error) {
	var values []string
	err := r.db.WithContext(ctx).Model(&model.Setting{}).Where("dictionary_code = ?", code).
		Select("DISTINCT value COLLATE utf8mb4_bin").Scan(&values).Error
	return values, err
}

// MemberRates reads both quotas in one statement on the primary. Do not share
// a cached result across requests that may straddle an administrator's commit.
func (r *Settings) MemberRates(ctx context.Context) (login, register int, err error) {
	var settings []model.Setting
	if err := r.db.WithContext(ctx).Select("code", "type", "value", "enabled", "dictionary_code").
		Where("code IN ?", []string{model.MemberLoginRate, model.MemberRegisterRate}).Find(&settings).Error; err != nil {
		return 0, 0, err
	}
	for _, setting := range settings {
		n, err := setting.RuntimeValue()
		if err != nil {
			return 0, 0, err
		}
		switch setting.Code {
		case model.MemberLoginRate:
			login = n
		case model.MemberRegisterRate:
			register = n
		}
	}
	if login == 0 || register == 0 {
		return 0, 0, errors.New("missing member rate limit")
	}
	return login, register, nil
}
