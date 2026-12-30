package install

import (
	"context"
	"errors"
	"testing"

	"github.com/lihongsheng/pay-gateway/config"
	dto "github.com/lihongsheng/pay-gateway/dto/install"
	"github.com/lihongsheng/pay-gateway/global"
	"github.com/lihongsheng/pay-gateway/queue"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestFailedBrokerDoesNotInstall(t *testing.T) {
	old := global.Cfg
	global.Cfg = &config.Config{}
	defer func() { global.Cfg = old }()
	var client *redis.Client
	svc := NewServiceWithClients(func(_ context.Context, c config.Redis) (*redis.Client, error) {
		require.Equal(t, "redis:6379", c.Addr)
		client = redis.NewClient(&redis.Options{})
		return client, nil
	}, func(c config.Config) (queue.Broker, error) {
		require.Equal(t, "rabbitmq", c.Queue.Driver)
		return nil, errors.New("private-credential")
	})
	_, err := svc.Install(t.Context(), dto.InitReq{Services: &dto.Services{
		APIHost: "https://pay.example.com", Redis: dto.RedisInput{Addr: "redis:6379"},
		RabbitMQ: &dto.RabbitInput{Addr: "rabbitmq:5672", Username: "gateway", Password: "private-credential"},
	}}, nil)
	require.ErrorContains(t, err, "消息队列")
	require.NotContains(t, err.Error(), "private-credential")
	require.False(t, global.Installed.Load())
	require.Empty(t, global.Cfg.Redis.Addr)
	require.ErrorIs(t, client.Ping(t.Context()).Err(), redis.ErrClosed)
}
