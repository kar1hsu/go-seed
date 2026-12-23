// Code scaffolded by goctl. Safe to edit.
package member

import (
	"net/http"
	"time"

	authlogic "github.com/kar1hsu/go-seed/apps/app/api/internal/logic/member"
	"github.com/kar1hsu/go-seed/apps/app/api/internal/svc"
	"github.com/zeromicro/go-zero/rest/httpx"
)

func MemberLogoutHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, err := svcCtx.RefreshCookie.Read(r)
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}
		l := authlogic.NewMemberLogoutLogic(r.Context(), svcCtx)
		resp, err := l.MemberLogout(raw)
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}
		svcCtx.RefreshCookie.Set(w, "", time.Time{})
		httpx.OkJsonCtx(r.Context(), w, resp)
	}
}
