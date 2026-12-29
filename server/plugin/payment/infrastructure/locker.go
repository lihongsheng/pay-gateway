package infrastructure

import (
	"context"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"time"
)

type Locker struct{ Client *redis.Client }

// 释放锁时原子比较持有者令牌，避免旧任务超时后误删其他实例新获得的锁。
var unlock = redis.NewScript(`if redis.call("GET",KEYS[1])==ARGV[1] then return redis.call("DEL",KEYS[1]) end return 0`)

func (l Locker) Acquire(ctx context.Context, key string, ttl time.Duration) (func(), bool, error) {
	token := uuid.NewString()
	ok, err := l.Client.SetNX(ctx, key, token, ttl).Result()
	if err != nil || !ok {
		return nil, false, err
	}
	return func() {
		// 即使业务请求已取消，也给解锁操作保留一个独立的短超时。
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		unlock.Run(cleanup, l.Client, []string{key}, token)
	}, true, nil
}
