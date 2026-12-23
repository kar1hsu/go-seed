// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package schedules

import (
	"context"
	"github.com/kar1hsu/go-seed/services/system/rpc/pb"
	"github.com/zeromicro/go-zero/core/trace"

	"github.com/kar1hsu/go-seed/apps/admin/api/internal/svc"
	"github.com/kar1hsu/go-seed/apps/admin/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type UpdateScheduleLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// Edit or toggle a schedule, checking its revision
func NewUpdateScheduleLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateScheduleLogic {
	return &UpdateScheduleLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *UpdateScheduleLogic) UpdateSchedule(req *types.UpdateScheduleRequest) (resp *types.ActionResponse, err error) {
	_, err = l.svcCtx.System.UpdateSchedule(l.ctx, &pb.UpdateScheduleRequest{Id: req.Id, Name: req.Name, Cron: req.Cron, Misfire: req.Misfire, Enabled: req.Enabled, Revision: req.Revision})
	if err != nil {
		return nil, err
	}
	return &types.ActionResponse{Message: "ok", Data: types.ActionData{Success: true}, TraceId: trace.TraceIDFromContext(l.ctx)}, nil
}
