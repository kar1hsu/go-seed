package logic

import (
	"context"
	"strings"
	"testing"

	"github.com/kar1hsu/go-seed/pkg/rpcx"
	"github.com/kar1hsu/go-seed/services/system/rpc/pb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestMemberRateLimitsRequireMemberIdentity(t *testing.T) {
	method := pb.System_GetMemberRateLimits_FullMethodName
	call := func(ctx context.Context, _ any) (any, error) {
		return NewGetMemberRateLimitsLogic(ctx, nil).GetMemberRateLimits(&pb.GetMemberRateLimitsRequest{})
	}
	// Raw metadata alone must not authorize the method.
	ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs("x-service-name", "member-rpc"))
	if _, err := call(ctx, nil); status.Code(err) != codes.PermissionDenied {
		t.Fatal(err)
	}
	// Even if the outer grant is misconfigured, another verified domain cannot read the limits.
	secret := strings.Repeat("s", 48)
	guard, err := rpcx.Server([]rpcx.Caller{{Name: "other-rpc", Secret: secret, Methods: []string{method}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx = metadata.NewIncomingContext(t.Context(), metadata.Pairs("x-service-name", "other-rpc", "x-service-secret", secret))
	if _, err = guard(ctx, nil, &grpc.UnaryServerInfo{FullMethod: method}, call); status.Code(err) != codes.PermissionDenied {
		t.Fatal(err)
	}
}
