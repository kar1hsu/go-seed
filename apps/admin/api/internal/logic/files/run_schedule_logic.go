// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package files

import (
	"context"
	"github.com/kar1hsu/go-seed/services/system/rpc/pb"
	"github.com/zeromicro/go-zero/core/trace"

	"github.com/kar1hsu/go-seed/apps/admin/api/internal/svc"
	"github.com/kar1hsu/go-seed/apps/admin/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type RunScheduleLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// Enqueue one manual run without changing the next scheduled time
func NewRunScheduleLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RunScheduleLogic {
	return &RunScheduleLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *RunScheduleLogic) RunSchedule(req *types.RunScheduleRequest) (resp *types.TaskResponse, err error) {
	reply, err := l.svcCtx.System.RunSchedule(l.ctx, &pb.RunScheduleRequest{Id: req.Id, RequestKey: req.RequestKey, Revision: req.Revision})
	if err != nil {
		return nil, err
	}
	return &types.TaskResponse{Message: "ok", Data: types.TaskData{Record: taskRecord(reply.Record)}, TraceId: trace.TraceIDFromContext(l.ctx)}, nil
}
