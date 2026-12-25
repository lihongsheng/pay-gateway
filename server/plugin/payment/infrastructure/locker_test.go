package infrastructure

import (
	"context"
	"testing"
	"time"

	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/stretchr/testify/require"
)

func TestLockerOwnershipAndExpiry(t *testing.T) {
	client, server := testkit.Redis(t)
	locker := Locker{Client: client}
	const key = "payment:m:a:order"
	ctx := t.Context()
	release, ok, err := locker.Acquire(ctx, key, 10*time.Second)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, 10*time.Second, server.TTL(key))
	other, ok, err := locker.Acquire(ctx, key, time.Minute)
	require.NoError(t, err)
	require.False(t, ok)
	require.Nil(t, other)
	require.Equal(t, 10*time.Second, server.TTL(key))

	server.FastForward(11 * time.Second)
	nextCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	next, ok, err := locker.Acquire(nextCtx, key, time.Minute)
	require.NoError(t, err)
	require.True(t, ok)
	release()
	require.True(t, server.Exists(key), "stale release must not delete the current lease")
	cancel()
	next()
	require.False(t, server.Exists(key), "release should survive cancellation of the payment request")
	next()
	require.False(t, server.Exists(key))
}

func TestLockerRedisFailure(t *testing.T) {
	client, server := testkit.Redis(t)
	server.SetError("ERR mock unavailable")
	release, ok, err := (Locker{Client: client}).Acquire(t.Context(), "pay", time.Minute)
	require.Error(t, err)
	require.False(t, ok)
	require.Nil(t, release)
}
