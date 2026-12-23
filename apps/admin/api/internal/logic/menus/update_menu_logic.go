// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package menus

import (
	"context"

	"github.com/kar1hsu/go-seed/apps/admin/api/internal/menuhttp"
	"github.com/kar1hsu/go-seed/services/system/rpc/pb"

	"github.com/kar1hsu/go-seed/apps/admin/api/internal/svc"
	"github.com/kar1hsu/go-seed/apps/admin/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type UpdateMenuLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// Update a directory, menu or button
func NewUpdateMenuLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateMenuLogic {
	return &UpdateMenuLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *UpdateMenuLogic) UpdateMenu(req *types.UpdateMenuRequest) (resp *types.MenuTreeResponse, err error) {
	reply, err := l.svcCtx.System.UpdateMenu(l.ctx, &pb.UpdateMenuRequest{Id: req.Id, Input: &pb.MenuInput{Revision: req.Revision, ParentId: req.ParentId, Kind: req.Kind, Title: req.Title, Path: req.Path, Component: req.Component, Permission: req.Permission, Icon: req.Icon, Sort: req.Sort, Enabled: req.Enabled, Hidden: req.Hidden}})
	return menuhttp.Response(l.ctx, reply, err)
}
