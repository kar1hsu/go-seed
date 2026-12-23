package logic

import (
	"context"

	"github.com/kar1hsu/go-seed/pkg/rpcx"
	"github.com/kar1hsu/go-seed/pkg/xerr"
	"github.com/kar1hsu/go-seed/services/system/rpc/internal/svc"
	"github.com/kar1hsu/go-seed/services/system/rpc/pb"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
)

type GetMemberRateLimitsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetMemberRateLimitsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetMemberRateLimitsLogic {
	return &GetMemberRateLimitsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// Restricted to member-rpc. Only IP quotas are exposed, never arbitrary settings.
func (l *GetMemberRateLimitsLogic) GetMemberRateLimits(in *pb.GetMemberRateLimitsRequest) (*pb.GetMemberRateLimitsResponse, error) {
	if rpcx.ServiceName(l.ctx) != "member-rpc" {
		return nil, xerr.New(codes.PermissionDenied)
	}
	login, register, err := l.svcCtx.Management.MemberRateLimits(l.ctx)
	if err != nil {
		return nil, err
	}
	return &pb.GetMemberRateLimitsResponse{LoginPerMinute: int32(login), RegisterPerMinute: int32(register)}, nil
}
