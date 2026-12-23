package logic

import (
	"context"

	"github.com/kar1hsu/go-seed/pkg/identity"

	"github.com/kar1hsu/go-seed/services/system/rpc/internal/svc"
	"github.com/kar1hsu/go-seed/services/system/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreateMenuLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateMenuLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateMenuLogic {
	return &CreateMenuLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreateMenuLogic) CreateMenu(in *pb.MenuInput) (*pb.MenuTree, error) {
	input, err := parseMenu(in)
	if err != nil {
		return nil, err
	}
	tree, err := l.svcCtx.Management.CreateMenu(l.ctx, identity.RawToken(l.ctx), in.GetRevision(), input)
	if err != nil {
		return nil, err
	}
	return menuTree(tree), nil
}
