package application

import (
	"context"
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/errors"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/enum/channel"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/stretchr/testify/require"
)

// 自定义域名应保留代理前缀。域名、应用或密钥配置无效时，不应生成支付链接。
func TestWalletDomainAndCallbackURLs(t *testing.T) {
	ctx := t.Context()
	cfg := walletConfig()
	cfg.Plugin.PaymentConfig.ProxyNotifyPrefix = "/proxy"
	app := &model.Application{AppNo: "app", MchNo: "m", CustomerDomain: "https://shop.invalid", IsCustomerDomain: enum.CustomerDomainStatus_Enable}
	account := &entity.PaymentAccount{Channel: "Wechat"}
	web, err := getWebBaseUrl(app, cfg.Plugin.PaymentConfig)
	require.NoError(t, err)
	require.Equal(t, "https://shop.invalid/proxy", web.String())
	notify, err := getSelfCallbackUrl(app, account, "order", "", cfg.Plugin.PaymentConfig)
	require.NoError(t, err)
	require.Contains(t, notify, "https://shop.invalid/proxy/")
	app.CustomerDomain = "://bad"
	_, err = getSelfCallbackUrl(app, account, "order", "", cfg.Plugin.PaymentConfig)
	require.Error(t, err)
	_, err = getWebBaseUrl(app, cfg.Plugin.PaymentConfig)
	require.Error(t, err)
	cfg.Plugin.PaymentConfig.ApiHost = "://bad"
	_, err = getSelfCallbackUrl(&model.Application{}, account, "order", "", cfg.Plugin.PaymentConfig)
	require.Error(t, err)
	for _, tc := range []struct{ app, web, salt string }{
		{"missing", cfg.Plugin.PaymentConfig.WebHost, cfg.Plugin.PaymentConfig.Salt},
		{"app", "", cfg.Plugin.PaymentConfig.Salt},
		{"app", "://bad", cfg.Plugin.PaymentConfig.Salt},
		{"app", cfg.Plugin.PaymentConfig.WebHost, "short"},
	} {
		c := cfg
		c.Plugin.PaymentConfig.WebHost = tc.web
		c.Plugin.PaymentConfig.Salt = tc.salt
		svc := NewAggregateService(appLookup{merchant: "m"}, nil, nil, nil, nil, nil, nil, c)
		link, err := svc.GenQrCode(ctx, tc.app)
		require.Error(t, err)
		require.Empty(t, link)
		link, no, err := svc.GenTestQrCode(ctx, tc.app, "acct")
		require.Error(t, err)
		require.Empty(t, link)
		require.Empty(t, no)
	}
}

type limitedWallet struct{ walletAdapter }

func (limitedWallet) GetUserOpenID(context.Context, string, *entity.PaymentAccount, *model.Application, payment.Payment) (string, error) {
	return "", errors.NewError(errors.ErrUserLimit, "limited")
}

// 记录限制事件后模拟队列超时，检查上层能否保留原始登录限制错误。
type limitPublisher struct {
	repo.Event
	limit *event.UserLoginLimitEvent
}

func (p *limitPublisher) Publish(_ context.Context, msg event.Event, _ string) error {
	p.limit = msg.(*event.UserLoginLimitEvent)
	return context.DeadlineExceeded
}

// 登录受限时记录对应账户。即使事件发布失败，也要向调用方保留原始渠道错误。
func TestWalletAuthorizationAndFailedChannel(t *testing.T) {
	ctx := t.Context()
	cfg := walletConfig()
	accounts := &walletAccounts{app: "app"}
	publisher := &limitPublisher{}
	adapters := map[channel.Channel]repo.AggregateUser{}
	pay := &publicPayments{err: context.Canceled}
	orders := &walletOrders{}
	svc := NewAggregateService(appLookup{merchant: "m"}, orders, accounts, adapters, publisher, pay, accounts, cfg)
	token := func(app string) string {
		v, err := genAggregateToken(dto.AggregateToken{AppNo: app}, cfg.Plugin.PaymentConfig)
		require.NoError(t, err)
		return v
	}
	auth := public.AggregateUserOpenIDRequest{PaymentMethod: payment.Payment_Wechat, AccountNo: "acct", AuthCode: "code", Token: "invalid"}
	_, err := svc.GetUserOpenID(ctx, auth)
	require.ErrorContains(t, err, "token无效")
	auth.Token = token("missing")
	accounts.app = "missing"
	_, err = svc.GetUserOpenID(ctx, auth)
	require.ErrorContains(t, err, "无效应用")
	_, err = svc.GetApplication(ctx, auth.Token)
	require.ErrorContains(t, err, "无效应用")
	_, err = svc.Query(ctx, auth.Token, "order")
	require.Error(t, err)
	req := &public.AggregateOrder{Token: auth.Token, OrderNo: "order", AccountNo: "acct", OpenID: "user", Amount: 500, PaymentMethod: payment.Payment_Wechat, PaymentProduct: payment.PaymentProduct_JSAPI}
	_, err = svc.Payment(ctx, req, "")
	require.ErrorContains(t, err, "token无效")
	accounts.app = "app"
	auth.Token = token("app")
	auth.AccountNo = "missing"
	_, err = svc.GetUserOpenID(ctx, auth)
	require.ErrorContains(t, err, "无效支付账号")
	auth.AccountNo = "acct"
	_, err = svc.GetUserOpenID(ctx, auth)
	require.ErrorContains(t, err, "不支持的支付渠道")
	require.Nil(t, publisher.limit)
	adapters[channel.Channel_Wechat] = limitedWallet{}
	_, err = svc.GetUserOpenID(ctx, auth)
	require.True(t, errors.IsUserLimitError(err))
	require.NotNil(t, publisher.limit)
	require.Equal(t, "acct", publisher.limit.AccountNo)
	require.True(t, publisher.limit.UserLimit)
	req.Token = auth.Token
	_, err = svc.Payment(ctx, req, "")
	require.Equal(t, 1, orders.saves)
	require.NotZero(t, orders.row.ID)
	require.ErrorIs(t, err, context.Canceled)
	_, err = svc.Query(ctx, req.Token, "order")
	require.ErrorIs(t, err, context.Canceled)
}
