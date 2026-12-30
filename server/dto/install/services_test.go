package install

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lihongsheng/pay-gateway/config"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/stretchr/testify/require"
)

func TestServiceSettingsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("plugin:\n  payment_config:\n    web_host: https://shop.example.com\nqueue:\n  driver: rocketmq\n"), 0600))
	cfg, _, err := config.Load(path)
	require.NoError(t, err)
	s := Services{APIHost: "https://pay.example.com:8443/api/", Redis: RedisInput{Addr: "redis:6379", DB: 2, Password: "auth#123"}}
	require.NoError(t, s.Apply(cfg))
	require.Equal(t, "rocketmq", cfg.Queue.Driver)
	for _, host := range []string{"/", "shop/pay"} {
		s.RabbitMQ = &RabbitInput{Addr: "rabbitmq:5671", Username: "user@shop", Password: "a:/#%?", VHost: host, TLS: true}
		require.NoError(t, s.Apply(cfg))
		require.NoError(t, config.Save(cfg))
		loaded, _, err := config.Load(path)
		require.NoError(t, err)
		require.Equal(t, "https://pay.example.com:8443/api", loaded.Plugin.PaymentConfig.ApiHost)
		require.Equal(t, "https://shop.example.com", loaded.Plugin.PaymentConfig.WebHost)
		require.Equal(t, config.Redis{Enable: true, Addr: "redis:6379", DB: 2, Password: "auth#123"}, loaded.Redis)
		require.Equal(t, "rabbitmq", loaded.Queue.Driver)
		require.True(t, loaded.RabbitMQ.Explicit)
		u, err := amqp.ParseURI(loaded.RabbitMQ.URL)
		require.NoError(t, err)
		require.Equal(t, host, u.Vhost)
		require.Equal(t, "user@shop", u.Username)
		require.Equal(t, "a:/#%?", u.Password)
		require.Equal(t, "amqps", u.Scheme)
	}
}

func TestInvalidServiceSettings(t *testing.T) {
	for _, url := range []string{"", "ftp://pay", "https://user:pass@pay", "https://pay?token=x", "http://pay:99999"} {
		s := Services{APIHost: url, Redis: RedisInput{Addr: "redis:6379"}}
		require.Error(t, s.Apply(&config.Config{}))
	}
	s := Services{APIHost: "https://pay", Redis: RedisInput{Addr: "redis:0"}}
	require.Error(t, s.Apply(&config.Config{}))
	s.Redis.Addr = "redis:6379"
	s.RabbitMQ = &RabbitInput{Addr: "bad", Password: "private"}
	err := s.Apply(&config.Config{})
	require.Error(t, err)
	require.NotContains(t, err.Error(), "private")
}
