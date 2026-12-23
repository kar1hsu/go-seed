package authhttp

import (
	"context"
	"time"

	"github.com/kar1hsu/go-seed/apps/app/api/internal/types"
	"github.com/kar1hsu/go-seed/pkg/xerr"
	"github.com/kar1hsu/go-seed/pkg/xhttp"
	"github.com/kar1hsu/go-seed/services/member/rpc/pb"
	"github.com/zeromicro/go-zero/core/trace"
	"google.golang.org/grpc/codes"
)

func Cookie(project string, secure bool) xhttp.RefreshCookie {
	return xhttp.RefreshCookie{Name: xhttp.RefreshCookieName(project, "mini_member_refresh"), Path: "/api/v1/auth", Secure: secure}
}

type Session struct {
	Response         *types.MemberAuthResponse
	RefreshToken     string
	RefreshExpiresAt time.Time
}

func Profile(a *pb.Profile) types.MemberProfile {
	return types.MemberProfile{Id: a.Id, Username: a.Username, Nickname: a.Nickname, Revision: a.Revision, CreatedAt: a.CreatedAt}
}
func Response(ctx context.Context, p *pb.SessionResponse) (*Session, error) {
	expires, err := time.Parse(time.RFC3339, p.RefreshExpiresAt)
	if err != nil || p.User == nil {
		return nil, xerr.New(codes.Internal)
	}
	return &Session{Response: &types.MemberAuthResponse{Code: 0, Message: "ok", Data: types.MemberAuthData{AccessToken: p.AccessToken, ExpiresAt: p.ExpiresAt, User: Profile(p.User)}, TraceId: trace.TraceIDFromContext(ctx)}, RefreshToken: p.RefreshToken, RefreshExpiresAt: expires}, nil
}
