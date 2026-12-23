package logic

import (
	"context"

	"github.com/kar1hsu/go-seed/pkg/identity"
	"github.com/kar1hsu/go-seed/services/system/internal/application/management"

	"github.com/kar1hsu/go-seed/services/system/rpc/internal/svc"
	"github.com/kar1hsu/go-seed/services/system/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type UpdateMenuLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdateMenuLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateMenuLogic {
	return &UpdateMenuLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *UpdateMenuLogic) UpdateMenu(in *pb.UpdateMenuRequest) (*pb.MenuTree, error) {
	id, err := management.ID(in.GetId())
	if err != nil {
		return nil, err
	}
	input, err := parseMenu(in.GetInput())
	if err != nil {
		return nil, err
	}
	tree, err := l.svcCtx.Management.UpdateMenu(l.ctx, identity.RawToken(l.ctx), in.GetInput().GetRevision(), id, input)
	if err != nil {
		return nil, err
	}
	return menuTree(tree), nil
}
