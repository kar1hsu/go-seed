// Code scaffolded by goctl. Safe to edit.
package member

import (
	"github.com/kar1hsu/go-seed/apps/app/api/internal/types"
	"github.com/kar1hsu/go-seed/pkg/identity"
	"github.com/kar1hsu/go-seed/pkg/xerr"
	"net/http"
	"time"

	authlogic "github.com/kar1hsu/go-seed/apps/app/api/internal/logic/member"
	"github.com/kar1hsu/go-seed/apps/app/api/internal/svc"
	"github.com/zeromicro/go-zero/rest/httpx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func MemberRefreshHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.MemberRefreshRequest
		if err := httpx.ParseHeaders(r, &req); err != nil || !identity.ValidRefreshKey(req.RetryKey) {
			httpx.ErrorCtx(r.Context(), w, xerr.New(codes.InvalidArgument))
			return
		}
		r = r.WithContext(identity.WithRefreshKey(r.Context(), req.RetryKey))
		raw, err := svcCtx.RefreshCookie.Read(r)
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}
		l := authlogic.NewMemberRefreshLogic(r.Context(), svcCtx)
		resp, err := l.MemberRefresh(raw)
		if err != nil {
			if status.Code(err) == codes.Unauthenticated {
				svcCtx.RefreshCookie.Set(w, "", time.Time{})
			}
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}
		svcCtx.RefreshCookie.Set(w, resp.RefreshToken, resp.RefreshExpiresAt)
		httpx.OkJsonCtx(r.Context(), w, resp.Response)
	}
}
