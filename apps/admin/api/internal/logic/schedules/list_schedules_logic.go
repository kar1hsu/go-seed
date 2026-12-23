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

type ListSchedulesLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// List schedules, registered jobs and scheduler timezone
func NewListSchedulesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListSchedulesLogic {
	return &ListSchedulesLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ListSchedulesLogic) ListSchedules(req *types.ListManagementRequest) (resp *types.ScheduleListResponse, err error) {
	reply, err := l.svcCtx.System.ListSchedules(l.ctx, &pb.ListManagementRequest{Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Enabled: req.Enabled})
	if err != nil {
		return nil, err
	}
	data := types.ScheduleListData{Items: []types.ScheduleRecord{}, Kinds: []types.ScheduleKind{}, Total: reply.Total, Page: req.Page, PageSize: req.PageSize, Timezone: reply.Timezone}
	for _, k := range reply.Kinds {
		data.Kinds = append(data.Kinds, types.ScheduleKind{Code: k.Code, Name: k.Name})
	}
	for _, v := range reply.Items {
		data.Items = append(data.Items, types.ScheduleRecord{Id: v.Id, Name: v.Name, Kind: v.Kind, Cron: v.Cron, Misfire: v.Misfire, Enabled: v.Enabled, Builtin: v.Builtin, NextRunAt: v.NextRunAt, LastTaskId: v.LastTaskId, LastStatus: v.LastStatus, Revision: v.Revision, RetryAfter: v.RetryAfter, LastError: v.LastError})
	}
	return &types.ScheduleListResponse{Message: "ok", Data: data, TraceId: trace.TraceIDFromContext(l.ctx)}, nil
}
