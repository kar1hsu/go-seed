package logic

import (
	"context"
	"github.com/kar1hsu/go-seed/pkg/identity"
	"github.com/kar1hsu/go-seed/services/system/internal/application/management"

	"github.com/kar1hsu/go-seed/services/system/rpc/internal/svc"
	"github.com/kar1hsu/go-seed/services/system/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreateScheduleLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateScheduleLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateScheduleLogic {
	return &CreateScheduleLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreateScheduleLogic) CreateSchedule(in *pb.CreateScheduleRequest) (*pb.AdminActionResponse, error) {
	input := management.ScheduleInput{Name: in.Name, Cron: in.Cron, Misfire: in.Misfire, Enabled: in.Enabled}
	err := l.svcCtx.Management.CreateSchedule(l.ctx, identity.RawToken(l.ctx), in.Kind, input)
	return &pb.AdminActionResponse{}, err
}
