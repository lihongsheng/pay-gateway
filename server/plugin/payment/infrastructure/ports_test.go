package infrastructure

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/payment-sdk/enum/channel"
	"github.com/stretchr/testify/require"
)

type recordingPublisher struct {
	topic, key string
	data       []byte
	delay      time.Duration
	err        error
}

func (p *recordingPublisher) Publish(_ context.Context, topic, key string, data []byte, delay time.Duration) error {
	p.topic, p.key, p.data, p.delay = topic, key, data, delay
	return p.err
}

func TestPublishOrderEvent(t *testing.T) {
	ctx := t.Context()
	p := &recordingPublisher{}
	bus := NewEvent(p)
	e := event.PaymentOrderStatusEvent{MchNo: "m", AppNo: "a", OrderNo: "o"}
	require.NoError(t, bus.Publish(ctx, e, "payment"))
	require.Equal(t, "payment", p.topic)
	require.Equal(t, "mao", p.key)
	require.Zero(t, p.delay)
	require.Contains(t, string(p.data), `"order_no":"o"`)
	p.err = errors.New("broker down")
	require.ErrorIs(t, bus.PublishAfter(ctx, e, "retry", time.Minute), p.err)
	require.Equal(t, time.Minute, p.delay)
	require.Equal(t, "retry", p.topic)
	require.Error(t, NewEvent(nil).Publish(ctx, e, "payment"))
}

func TestUnknownChannel(t *testing.T) {
	var channels repo.Channels = Channels{}
	unknown := channel.Channel(-1)
	require.NotEmpty(t, channels.ChannelOptions())
	require.Error(t, channels.ValidateConfig(unknown, "{}"))
	_, err := channels.GetPaymentDriver(unknown)
	require.Error(t, err)
	_, err = channels.GetRefundDriver(unknown)
	require.Error(t, err)
	_, err = channels.Payment(unknown)
	require.Error(t, err)
	_, err = channels.Refund(unknown)
	require.Error(t, err)
}
