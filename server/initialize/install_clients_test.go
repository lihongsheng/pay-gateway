package initialize

import (
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/lihongsheng/pay-gateway/config"
	"github.com/stretchr/testify/require"
)

func TestInstallRedisConnection(t *testing.T) {
	srv := miniredis.RunT(t)
	srv.RequireAuth("test-password")
	cfg := config.Redis{Enable: true, Addr: srv.Addr(), DB: 3, Password: "test-password"}
	client, err := openRedis(t.Context(), cfg)
	require.NoError(t, err)
	defer client.Close()
	require.NoError(t, client.Set(t.Context(), "check", "value", 0).Err())
	value, err := srv.DB(3).Get("check")
	require.NoError(t, err)
	require.Equal(t, "value", value)
	cfg.Password = "invalid"
	failed, err := openRedis(t.Context(), cfg)
	require.Error(t, err)
	require.Nil(t, failed)
}
