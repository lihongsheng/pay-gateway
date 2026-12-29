package domain

import (
	"context"
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin/payment/config"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/stretchr/testify/require"
)

// 已占单后无法获取渠道驱动时，订单保持待确认，避免误写终态。
func TestPaymentDriverUnavailableAfterReservation(t *testing.T) {
	orders := &paymentStore{}
	deps := Dependencies{PaymentAccountRepo: accountPort{account: testAccount()}, Channels: channelPort{err: context.Canceled}, Risk: testGate{action: "approved"}, PaymentOrderRepo: orders}
	svc := NewPaymentService(deps, accountPort{account: testAccount()})
	_, order, err := svc.Payment(t.Context(), createdOrder(), paymentRequest(), testApp(), callbackURL)
	require.ErrorIs(t, err, context.Canceled)
	require.True(t, order.IsPending())
	require.Zero(t, orders.updates)
	// 仓储读失败时不能继续访问渠道，否则会用不完整的订单信息发起查单。
	orders.readErr = context.DeadlineExceeded
	missing, err := svc.Query(t.Context(), &public.QueryPaymentRequest{}, testApp())
	require.Error(t, err)
	require.Nil(t, missing)
	orders.readErr = nil
	orders.order = pendingOrder()
	_, err = svc.Query(t.Context(), &public.QueryPaymentRequest{}, testApp())
	require.ErrorIs(t, err, context.Canceled)
}

// 商户启用独立域名时，通知地址应使用该域名并拼接代理前缀。
func TestNotifyHostSelection(t *testing.T) {
	cfg := config.Config{ApiHost: "https://example.invalid", ProxyNotifyPrefix: "proxy"}
	app := &model.Application{IsCustomerDomain: 1, CustomerDomain: "https://merchant.invalid"}
	u, err := getNotifyUrl(app, cfg)
	require.NoError(t, err)
	require.Equal(t, "https://merchant.invalid/proxy", u.String())
	app.CustomerDomain = "://bad"
	_, err = getNotifyUrl(app, cfg)
	require.Error(t, err)
}
