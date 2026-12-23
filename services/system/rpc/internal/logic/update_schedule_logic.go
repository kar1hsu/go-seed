package logic

import (
	"context"
	"github.com/kar1hsu/go-seed/pkg/identity"
	"github.com/kar1hsu/go-seed/services/system/internal/application/management"

	"github.com/kar1hsu/go-seed/services/system/rpc/internal/svc"
	"github.com/kar1hsu/go-seed/services/system/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type UpdateScheduleLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdateScheduleLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateScheduleLogic {
	return &UpdateScheduleLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *UpdateScheduleLogic) UpdateSchedule(in *pb.UpdateScheduleRequest) (*pb.AdminActionResponse, error) {
	id, err := management.ID(in.Id)
	if err != nil {
		return nil, err
	}
	input := management.ScheduleInput{Name: in.Name, Cron: in.Cron, Misfire: in.Misfire, Enabled: in.Enabled}
	err = l.svcCtx.Management.UpdateSchedule(l.ctx, identity.RawToken(l.ctx), id, in.Revision, input)
	return &pb.AdminActionResponse{}, err
}
