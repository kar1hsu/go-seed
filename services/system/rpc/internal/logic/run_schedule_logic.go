package logic

import (
	"context"
	"github.com/kar1hsu/go-seed/pkg/identity"
	"github.com/kar1hsu/go-seed/services/system/internal/application/management"

	"github.com/kar1hsu/go-seed/services/system/rpc/internal/svc"
	"github.com/kar1hsu/go-seed/services/system/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type RunScheduleLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewRunScheduleLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RunScheduleLogic {
	return &RunScheduleLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *RunScheduleLogic) RunSchedule(in *pb.RunScheduleRequest) (*pb.TaskResponse, error) {
	id, err := management.ID(in.Id)
	if err != nil {
		return nil, err
	}
	job, err := l.svcCtx.Management.RunSchedule(l.ctx, identity.RawToken(l.ctx), id, in.Revision, in.RequestKey)
	if err != nil {
		return nil, err
	}
	return &pb.TaskResponse{Record: taskRecord(*job)}, nil
}
