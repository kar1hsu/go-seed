// Code scaffolded by goctl. Safe to edit.
package auth

import (
	"net/http"
	"time"

	authlogic "github.com/kar1hsu/go-seed/apps/admin/api/internal/logic/auth"
	"github.com/kar1hsu/go-seed/apps/admin/api/internal/svc"
	"github.com/zeromicro/go-zero/rest/httpx"
)

func LogoutHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, err := svcCtx.RefreshCookie.Read(r)
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}
		l := authlogic.NewLogoutLogic(r.Context(), svcCtx)
		resp, err := l.Logout(raw)
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}
		svcCtx.RefreshCookie.Set(w, "", time.Time{})
		httpx.OkJsonCtx(r.Context(), w, resp)
	}
}
