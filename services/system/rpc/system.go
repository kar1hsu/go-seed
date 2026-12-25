package main

import (
	"flag"
	"github.com/kar1hsu/go-seed/pkg/logpolicy"
	"github.com/kar1hsu/go-seed/pkg/timezone"
	"log"

	"github.com/kar1hsu/go-seed/pkg/rpcx"
	"github.com/kar1hsu/go-seed/services/system/rpc/internal/config"
	"github.com/kar1hsu/go-seed/services/system/rpc/internal/server"
	"github.com/kar1hsu/go-seed/services/system/rpc/internal/svc"
	"github.com/kar1hsu/go-seed/services/system/rpc/pb"
	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var configFile = flag.String("f", "etc/system.yaml", "the config file")

func main() {
	if err := timezone.Configure(); err != nil {
		log.Fatal(err)
	}
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c, conf.UseEnv())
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

	methods := []string{
		pb.System_RunSchedule_FullMethodName,
		pb.System_DeleteSchedule_FullMethodName,
		pb.System_UpdateSchedule_FullMethodName,
		pb.System_CreateSchedule_FullMethodName,
		pb.System_ListSchedules_FullMethodName,
		pb.System_ListFiles_FullMethodName,
		pb.System_CreateFile_FullMethodName,
		pb.System_AuthorizeFileUpload_FullMethodName,
		pb.System_CompleteFileUpload_FullMethodName,
		pb.System_DownloadFile_FullMethodName,
		pb.System_DeleteFile_FullMethodName,
		pb.System_ListTasks_FullMethodName,
		pb.System_ExportDictionaries_FullMethodName,
		pb.System_RetryTask_FullMethodName,

		pb.System_GetMenuTree_FullMethodName,
		pb.System_CreateMenu_FullMethodName,
		pb.System_UpdateMenu_FullMethodName,
		pb.System_DeleteMenu_FullMethodName,
		pb.System_GetDictionary_FullMethodName,
		pb.System_ListDictionaries_FullMethodName,
		pb.System_CreateDictionary_FullMethodName,
		pb.System_UpdateDictionary_FullMethodName,
		pb.System_DeleteDictionary_FullMethodName,
		pb.System_ListSettings_FullMethodName,
		pb.System_CreateSetting_FullMethodName,
		pb.System_UpdateSetting_FullMethodName,
		pb.System_DeleteSetting_FullMethodName,

		pb.System_ListAuditLogs_FullMethodName,
		pb.System_GetAuditLog_FullMethodName,
		pb.System_ListAdministrators_FullMethodName,
		pb.System_CreateAdministrator_FullMethodName,
		pb.System_UpdateAdministrator_FullMethodName,
		pb.System_AssignAdministratorRoles_FullMethodName,
		pb.System_ListRoles_FullMethodName,
		pb.System_CreateRole_FullMethodName,
		pb.System_UpdateRole_FullMethodName,
		pb.System_GrantRole_FullMethodName,
		pb.System_DeleteRole_FullMethodName,
		pb.System_ListPermissions_FullMethodName,

		pb.System_AdminLogin_FullMethodName,
		pb.System_AdminRefresh_FullMethodName,
		pb.System_AdminLogout_FullMethodName,
		pb.System_AdminCurrent_FullMethodName,
		pb.System_AdminChangePassword_FullMethodName,
	}
	callers := []rpcx.Caller{{Name: "admin-api", Secret: c.AdminAPISecret, Methods: methods}}
	for _, caller := range c.DomainCallers {
		allowed := []string{pb.System_CheckAccess_FullMethodName}
		if caller.Name == "member-rpc" && caller.PermissionPrefix == "member." {
			allowed = append(allowed, pb.System_GetMemberRateLimits_FullMethodName)
		}
		callers = append(callers, rpcx.Caller{Name: caller.Name, Secret: caller.Secret, Methods: allowed})
	}
	methods = append(methods, pb.System_CheckAccess_FullMethodName, pb.System_GetMemberRateLimits_FullMethodName)
	public := []string{
		pb.System_Ping_FullMethodName,
		pb.System_CheckReady_FullMethodName,
		"/grpc.health.v1.Health/Check",
	}
	guard, err := rpcx.Server(callers, public)
	if err != nil {
		log.Fatal(err)
	}
	c.Middlewares.StatConf.IgnoreContentMethods = append(c.Middlewares.StatConf.IgnoreContentMethods, methods...)
	c.Middlewares.StatConf.IgnoreContentMethods = append(c.Middlewares.StatConf.IgnoreContentMethods, public...)
	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		pb.RegisterSystemServer(grpcServer, server.NewSystemServer(ctx))

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	s.AddOptions(tlsOptions...)
	defer s.Stop()
	s.AddUnaryInterceptors(guard)

	logx.Infow("service starting", logx.Field("service", c.Name))
	s.Start()
}
