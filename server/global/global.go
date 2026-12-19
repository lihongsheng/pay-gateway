// Package global 持有进程级共享对象：配置 / DB / Logger / 安装状态
// 注意：尽量避免使用全局变量，新代码应该使用依赖注入
package global

import (
	"github.com/lihongsheng/pay-gateway/queue"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"sync/atomic"

	"github.com/lihongsheng/pay-gateway/config"

	"gorm.io/gorm"
)

var (
	Cfg   *config.Config
	DB    *gorm.DB
	Redis *redis.Client
	Viper *viper.Viper
	// Installed 全局安装状态，安装中间件读取
	Installed atomic.Bool
	Broker    queue.Broker
)

// SetDB 安装完成 / 启动加载完成后写入
func SetDB(db *gorm.DB) { DB = db }
