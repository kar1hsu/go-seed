package main

import (
	"flag"
	"github.com/kar1hsu/go-seed/pkg/logpolicy"
	"github.com/kar1hsu/go-seed/pkg/rpcx"
	"github.com/kar1hsu/go-seed/pkg/timezone"
	"github.com/kar1hsu/go-seed/services/member/rpc/internal/config"
	"github.com/kar1hsu/go-seed/services/member/rpc/internal/server"
	"github.com/kar1hsu/go-seed/services/member/rpc/internal/svc"
	"github.com/kar1hsu/go-seed/services/member/rpc/pb"
	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"log"
)

func main() {
	if err := timezone.Configure(); err != nil {
		log.Fatal(err)
	}
	file := flag.String("f", "etc/member.yaml", "configuration file")
	flag.Parse()
	var c config.Config
	conf.MustLoad(*file, &c, conf.UseEnv())
	stopLogs, err := logpolicy.Configure(&c.Log)
	if err != nil {
		log.Fatal(err)
	}
	defer stopLogs()
	tlsOptions, err := c.TLS.Options(c.Mode)
	if err != nil {
		log.Fatal(err)
	}
	ctx, err := svc.NewServiceContext(c)
	if err != nil {
		log.Fatal(err)
	}
	defer ctx.Close()
	admin := []string{pb.Member_ListUsers_FullMethodName, pb.Member_GetUser_FullMethodName, pb.Member_SetUserStatus_FullMethodName}
	app := []string{pb.Member_Register_FullMethodName, pb.Member_Login_FullMethodName, pb.Member_Refresh_FullMethodName, pb.Member_Logout_FullMethodName, pb.Member_Current_FullMethodName, pb.Member_UpdateProfile_FullMethodName, pb.Member_ChangePassword_FullMethodName}
	public := []string{pb.Member_CheckReady_FullMethodName, "/grpc.health.v1.Health/Check"}
	guard, err := rpcx.Server([]rpcx.Caller{{Name: "admin-api", Secret: c.AdminAPISecret, Methods: admin}, {Name: "app-api", Secret: c.AppAPISecret, Methods: app}}, public)
	if err != nil {
		log.Fatal(err)
	}
	c.Middlewares.StatConf.IgnoreContentMethods = append(append(c.Middlewares.StatConf.IgnoreContentMethods, admin...), app...)
	c.Middlewares.StatConf.IgnoreContentMethods = append(c.Middlewares.StatConf.IgnoreContentMethods, public...)
	s := zrpc.MustNewServer(c.RpcServerConf, func(server *grpc.Server) { pb.RegisterMemberServer(server, serverAdapter(ctx)) })
	s.AddOptions(tlsOptions...)
	defer s.Stop()
	s.AddUnaryInterceptors(guard)
	logx.Infow("service starting", logx.Field("service", c.Name))
	s.Start()
}
func serverAdapter(ctx *svc.ServiceContext) pb.MemberServer { return server.NewMemberServer(ctx) }
