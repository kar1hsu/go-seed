package authhttp

import (
	"context"
	"time"

	"github.com/kar1hsu/go-seed/apps/admin/api/internal/types"
	"github.com/kar1hsu/go-seed/pkg/xerr"
	"github.com/kar1hsu/go-seed/pkg/xhttp"
	"github.com/kar1hsu/go-seed/services/system/rpc/pb"
	"github.com/zeromicro/go-zero/core/trace"
	"google.golang.org/grpc/codes"
)

func Cookie(project string, secure bool) xhttp.RefreshCookie {
	return xhttp.RefreshCookie{Name: xhttp.RefreshCookieName(project, "mini_admin_refresh"), Path: "/admin-api/v1/auth", Secure: secure}
}

type Session struct {
	Response         *types.AuthResponse
	RefreshToken     string
	RefreshExpiresAt time.Time
}

func Profile(a *pb.AdminProfile) types.AdminProfile {
	return types.AdminProfile{Id: a.Id, Username: a.Username, DisplayName: a.DisplayName}
}
func Response(ctx context.Context, p *pb.AdminAuthResponse) (*Session, error) {
	expires, err := time.Parse(time.RFC3339, p.RefreshExpiresAt)
	if err != nil || p.Admin == nil {
		return nil, xerr.New(codes.Internal)
	}
	return &Session{Response: &types.AuthResponse{Code: 0, Message: "ok", Data: types.AuthData{AccessToken: p.AccessToken, ExpiresAt: p.ExpiresAt, Admin: Profile(p.Admin)}, TraceId: trace.TraceIDFromContext(ctx)}, RefreshToken: p.RefreshToken, RefreshExpiresAt: expires}, nil
}
