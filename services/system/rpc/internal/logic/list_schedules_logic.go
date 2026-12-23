package logic

import (
	"context"
	"github.com/kar1hsu/go-seed/pkg/identity"
	"github.com/kar1hsu/go-seed/services/system/internal/application/jobs"
	"github.com/kar1hsu/go-seed/services/system/internal/application/management"
	"strconv"

	"github.com/kar1hsu/go-seed/services/system/rpc/internal/svc"
	"github.com/kar1hsu/go-seed/services/system/rpc/pb"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListSchedulesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListSchedulesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListSchedulesLogic {
	return &ListSchedulesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListSchedulesLogic) ListSchedules(in *pb.ListManagementRequest) (*pb.ListSchedulesResponse, error) {
	items, total, err := l.svcCtx.Management.ListSchedules(l.ctx, identity.RawToken(l.ctx), managementQuery(in))
	if err != nil {
		return nil, err
	}
	resp := &pb.ListSchedulesResponse{Total: total, Timezone: l.svcCtx.Management.ScheduleZone()}
	for _, k := range jobs.ScheduleKinds() {
		resp.Kinds = append(resp.Kinds, &pb.ScheduleKind{Code: k.Code, Name: k.Name})
	}
	for _, s := range items {
		row := &pb.ScheduleRecord{Id: strconv.FormatUint(s.ID, 10), Name: s.Name, Kind: s.Kind, Cron: s.Cron, Misfire: s.Misfire, Builtin: s.Builtin, Enabled: s.Enabled, LastStatus: s.LastStatus, Revision: strconv.FormatUint(s.Revision, 10)}
		row.LastError = s.LastError
		if s.RetryAfter != nil {
			row.RetryAfter = management.Revision(*s.RetryAfter)
		}
		if s.NextRunAt != nil {
			row.NextRunAt = management.Revision(*s.NextRunAt)
		}
		if s.LastTaskID != 0 {
			row.LastTaskId = strconv.FormatUint(s.LastTaskID, 10)
		}
		resp.Items = append(resp.Items, row)
	}
	return resp, nil
}
