//go:build !http_probe

package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/kar1hsu/go-seed/pkg/rpcx"
	memberpb "github.com/kar1hsu/go-seed/services/member/rpc/pb"
	"github.com/kar1hsu/go-seed/services/system/rpc/pb"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc/health/grpc_health_v1"
)

var (
	target = flag.String("rpc", "", "RPC target")
	domain = flag.String("domain", "system", "RPC domain: system or member")
	ready  = flag.Bool("ready", false, "check RPC dependencies as well")
)

func check(ctx context.Context, url string) error {
	if url != "" {
		return checkHTTP(ctx, url)
	}
	return checkRPC(ctx, *target, *ready, *domain)
}

func checkRPC(ctx context.Context, target string, ready bool, domain string) error {
	if target == "" {
		return fmt.Errorf("pass -rpc or -http")
	}
	tlsOptions, err := (rpcx.ClientTLS{CAFile: os.Getenv("RPC_TLS_CA"), ServerName: os.Getenv(strings.ToUpper(domain) + "_RPC_TLS_NAME")}).Options(os.Getenv("ENV_MODE"))
	if err != nil {
		return err
	}
	client, err := zrpc.NewClient(zrpc.RpcClientConf{Endpoints: []string{target}, NonBlock: true}, tlsOptions...)
	if err != nil {
		return err
	}
	conn := client.Conn()
	defer conn.Close()
	result, err := grpc_health_v1.NewHealthClient(conn).Check(ctx, &grpc_health_v1.HealthCheckRequest{})
	if err != nil {
		return err
	}
	if result.Status != grpc_health_v1.HealthCheckResponse_SERVING {
		return fmt.Errorf("RPC is not serving")
	}
	if ready {
		switch domain {
		case "system":
			_, err = pb.NewSystemClient(conn).CheckReady(ctx, &pb.CheckReadyRequest{})
		case "member":
			_, err = memberpb.NewMemberClient(conn).CheckReady(ctx, &memberpb.Empty{})
		default:
			return fmt.Errorf("unknown RPC domain")
		}
	}
	return err
}
