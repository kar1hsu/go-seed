package repository

import (
	"context"

	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"gorm.io/gorm"
)

func (r *RBAC) MenuRevision(ctx context.Context) (uint64, error) {
	var item model.MenuState
	err := r.db.WithContext(ctx).First(&item, 1).Error
	return item.Revision, err
}
func (r *RBAC) Menus(ctx context.Context, grants []model.RoleMenu) ([]model.Menu, error) {
	var nodes []model.Menu
	var deps []model.MenuDependency
	if err := r.db.WithContext(ctx).Order("sort,id").Find(&nodes).Error; err != nil {
		return nil, err
	}
	if err := r.db.WithContext(ctx).Order("menu_id,required_id").Find(&deps).Error; err != nil {
		return nil, err
	}
	return nodes, model.ResolveMenus(nodes, deps, grants)
}

// The caller holds the policy row lock and has already checked the revision.
func (r *RBAC) CreateMenu(ctx context.Context, node *model.Menu) error {
	return r.db.WithContext(ctx).Create(node).Error
}
func (r *RBAC) UpdateMenu(ctx context.Context, node *model.Menu) error {
	return r.db.WithContext(ctx).Model(node).Select("ParentID", "Title", "Path", "Component", "Permission", "Icon", "Sort", "Hidden", "Enabled", "UpdatedAt").Updates(node).Error
}
func (r *RBAC) DeleteMenu(ctx context.Context, id uint64) error {
	return r.db.WithContext(ctx).Delete(&model.Menu{}, id).Error
}
func (r *RBAC) AdvanceMenu(ctx context.Context) error {
	return r.db.WithContext(ctx).Model(&model.MenuState{}).Where("id=1").UpdateColumn("revision", gorm.Expr("revision+1")).Error
}
