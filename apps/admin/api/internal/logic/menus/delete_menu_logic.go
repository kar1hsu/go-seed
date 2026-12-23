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

type DeleteMenuLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// Delete an unreferenced leaf
func NewDeleteMenuLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteMenuLogic {
	return &DeleteMenuLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *DeleteMenuLogic) DeleteMenu(req *types.DeleteMenuRequest) (resp *types.MenuTreeResponse, err error) {
	reply, err := l.svcCtx.System.DeleteMenu(l.ctx, &pb.DeleteMenuRequest{Id: req.Id, Revision: req.Revision})
	return menuhttp.Response(l.ctx, reply, err)
}
