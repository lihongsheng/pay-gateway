package application

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/lihongsheng/pay-gateway/config"
	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/infrastructure/persistence"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/enum/channel"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/lihongsheng/payment-sdk/enum/refund"
	"github.com/stretchr/testify/require"
)

func TestAggregateLinksAndTokenScope(t *testing.T) {
	var cfg config.Config
	cfg.Plugin.PaymentConfig.WebHost = "https://shop.example"
	cfg.Plugin.PaymentConfig.Salt = strings.Repeat("x", 32)
	svc := NewAggregateService(appLookup{merchant: "m"}, nil, nil, nil, nil, nil, nil, cfg)
	ctx := t.Context()
	link, err := svc.GenQrCode(ctx, "app")
	require.NoError(t, err)
	u, err := url.Parse(link)
	require.NoError(t, err)
	require.Equal(t, "shop.example", u.Host)
	app, err := svc.GetApplication(ctx, u.Query().Get("action_token"))
	require.NoError(t, err)
	require.Equal(t, "app", app.AppNo)
	testLink, no, err := svc.GenTestQrCode(ctx, "app", "acc&1")
	require.NoError(t, err)
	u, err = url.Parse(testLink)
	require.NoError(t, err)
	require.NotEmpty(t, no)
	require.Equal(t, no, u.Query().Get("order_no"))
	require.Equal(t, "acc&1", u.Query().Get("account_no"))
	_, err = svc.Query(ctx, "invalid", no)
	require.ErrorContains(t, err, "token")
	_, err = svc.GetUserOpenID(ctx, public.AggregateUserOpenIDRequest{})
	require.Error(t, err)
	_, err = svc.GetRedirectUrl(ctx, &public.AggregateRedirectUrlRequest{}, "")
	require.Error(t, err)
	_, err = svc.Payment(ctx, &public.AggregateOrder{}, "")
	require.ErrorContains(t, err, "token")
}

func TestPublicServicesRejectInvalidOrdersAndUnknownApps(t *testing.T) {
	ctx := t.Context()
	apps := appLookup{merchant: "m"}
	p := &paymentService{appRepo: apps}
	r := &refundService{appRepo: apps}
	_, err := p.Payment(ctx, &public.PaymentOrder{}, "request")
	require.ErrorContains(t, err, "payment_method")
	_, err = p.Query(ctx, &public.QueryPaymentRequest{})
	require.ErrorContains(t, err, "order_no")
	require.ErrorContains(t, p.Close(ctx, &public.QueryPaymentRequest{}), "order_no")
	_, err = r.Refund(ctx, &public.RefundRequest{AppNo: "app", OrderNo: "o", RefundNo: "r"})
	require.ErrorContains(t, err, "amount")
	_, err = r.Query(ctx, &public.RefundQueryRequest{})
	require.ErrorContains(t, err, "app_no")
	req := httptest.NewRequest("POST", "/callback", nil)
	_, err = p.Callback(ctx, req, "missing", "o", false)
	require.ErrorContains(t, err, "应用不存在")
	_, err = p.PublishCallback(ctx, req, channel.Channel_Citic.String(), "m", "missing", "o", false)
	require.ErrorContains(t, err, "应用不存在")
	_, err = r.Callback(ctx, req, "missing", "r")
	require.ErrorContains(t, err, "应用不存在")
	_, err = r.PublishCallback(ctx, req, channel.Channel_Citic.String(), "m", "app", "r")
	require.ErrorContains(t, err, "查询确认")
}

// No downstream dependency may be invoked for stale deliveries or non-eligible events.
func TestIgnoreStaleNotifications(t *testing.T) {
	ctx := t.Context()
	store := persistence.NewNotifyRepo(testkit.SQLite(t, &model.NotifyRecord{}))
	p := &paymentService{notifyRepo: store}
	r := &refundService{notifyRepo: store}
	require.NoError(t, p.NotifyHandler(ctx, event.PaymentNotifyRetryEvent{NotifyID: 19}))
	require.NoError(t, r.NotifyHandler(ctx, event.RefundNotifyRetryEvent{NotifyID: 21}))
	require.NoError(t, p.GenNotifyHandler(ctx, event.PaymentOrderStatusEvent{NewStatus: payment.Status_Pending}))
	require.NoError(t, r.GenNotifyHandler(ctx, event.RefundOrderStatusEvent{NewStatus: refund.Status_Pending}))
	require.NoError(t, p.GenPaymentExpireRecord(ctx, event.PaymentOrderStatusEvent{NewStatus: payment.Status_Success}))
}
