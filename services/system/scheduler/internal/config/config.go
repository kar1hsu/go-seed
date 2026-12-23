package config

import (
	"github.com/kar1hsu/go-seed/pkg/dbx"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

type Config struct {
	service.ServiceConf
	Namespace string
	ListenOn  string
	Cache     redis.RedisConf
	MySQL     dbx.MySQLConfig
}
