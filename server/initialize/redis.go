// Package initialize 初始化
package initialize

import (
	"context"
	"fmt"
	"time"

	"github.com/lihongsheng/pay-gateway/config"
	"github.com/lihongsheng/pay-gateway/global"
	"github.com/redis/go-redis/v9"
)

// InitRedis 初始化 Redis 客户端
func InitRedis() {
	rdb, err := openRedis(context.Background(), global.Cfg.Redis)
	if err != nil {
		panic(fmt.Sprintf("redis ping failed: %v", err))
	}
	global.Redis = rdb
}

func openRedis(ctx context.Context, cfg config.Redis) (*redis.Client, error) {
	if !cfg.Enable {
		return nil, nil
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:                  cfg.Addr,
		ContextTimeoutEnabled: true,
		Password:              cfg.Password,
		DB:                    cfg.DB,
	})
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		rdb.Close()
		return nil, err
	}
	return rdb, nil
}
