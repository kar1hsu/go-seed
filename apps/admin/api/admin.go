// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package main

import (
	"context"
	"flag"
	"github.com/kar1hsu/go-seed/pkg/clientip"
	"github.com/kar1hsu/go-seed/pkg/logpolicy"
	"github.com/kar1hsu/go-seed/pkg/timezone"
	"log"

	"github.com/kar1hsu/go-seed/apps/admin/api/internal/config"
	"github.com/kar1hsu/go-seed/apps/admin/api/internal/handler"
	"github.com/kar1hsu/go-seed/apps/admin/api/internal/middleware"
	"github.com/kar1hsu/go-seed/apps/admin/api/internal/svc"
	"github.com/kar1hsu/go-seed/pkg/xhttp"
	memberpb "github.com/kar1hsu/go-seed/services/member/rpc/pb"
	"github.com/kar1hsu/go-seed/services/system/rpc/pb"
	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/rest/httpx"
	"net/http"
)

var configFile = flag.String("f", "etc/admin-api.yaml", "the config file")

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
	httpx.SetErrorHandlerCtx(xhttp.ErrorHandler)

	c.Middlewares.Log = false // Never log password, cookie, or token bodies.
	server := rest.MustNewServer(c.RestConf, xhttp.WithAccessLog(c.Name))
	defer server.Stop()

	ctx, err := svc.NewServiceContext(c)
	if err != nil {
		log.Fatal(err)
	}
	defer ctx.Close()
	xhttp.RegisterHealth(server, func(callCtx context.Context) error {
		if err := ctx.Objects.Check(callCtx); err != nil {
			return err
		}
		if _, err := ctx.System.CheckReady(callCtx, &pb.CheckReadyRequest{}); err != nil {
			return err
		}
		_, err := ctx.Member.CheckReady(callCtx, &memberpb.Empty{})
		return err
	})
	ipMiddleware, err := clientip.Middleware(c.TrustedProxies)
	if err != nil {
		log.Fatal(err)
	}
	server.Use(ipMiddleware)
	handler.RegisterHandlers(server, ctx)

	logx.Infow("service starting", logx.Field("service", c.Name))
	server.StartWithOpts(func(server *http.Server) {
		server.Handler = middleware.FinishUploadBody(server.Handler)
	})
}
