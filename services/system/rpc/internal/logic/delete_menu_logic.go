package logic

import (
	"context"

	"github.com/kar1hsu/go-seed/pkg/identity"
	"github.com/kar1hsu/go-seed/services/system/internal/application/management"

	"github.com/kar1hsu/go-seed/services/system/rpc/internal/svc"
	"github.com/kar1hsu/go-seed/services/system/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type DeleteMenuLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewDeleteMenuLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteMenuLogic {
	return &DeleteMenuLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *DeleteMenuLogic) DeleteMenu(in *pb.DeleteMenuRequest) (*pb.MenuTree, error) {
	id, err := management.ID(in.GetId())
	if err != nil {
		return nil, err
	}
	tree, err := l.svcCtx.Management.DeleteMenu(l.ctx, identity.RawToken(l.ctx), in.GetRevision(), id)
	if err != nil {
		return nil, err
	}
	return menuTree(tree), nil
}
