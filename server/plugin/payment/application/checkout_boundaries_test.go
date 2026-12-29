package application

import (
	"context"
	"testing"
	"time"

	"github.com/lihongsheng/pay-gateway/config"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/pay-gateway/plugin/payment/utils"
	"github.com/lihongsheng/payment-sdk/enum/channel"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/stretchr/testify/require"
)

// 创建失败时不应保存半成品订单。每次只破坏一项配置或依赖，确保验证的是对应错误。
func TestCheckoutCreateFailureStages(t *testing.T) {
	for _, tc := range []struct{ stage, want string }{
		{"empty order", "order_no"}, {"unknown app", "not found"}, {"read", "查询订单失败"},
		{"salt", "token无效"}, {"web", "生成支付连接失败"}, {"api", "创建订单失败"},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			cfg := walletConfig().Plugin.PaymentConfig
			orders := &walletOrders{}
			var store repo.PaymentOrderRepo = orders
			req := &public.CashierCreateOrder{AppNo: "app", Order: validOrder("app").Order}
			switch tc.stage {
			case "empty order":
				req.Order.OrderNo = ""
			case "unknown app":
				req.AppNo = "unknown"
			case "read":
				store = &failingOrderRead{err: context.DeadlineExceeded}
			case "salt":
				cfg.Salt = "bad"
			case "web":
				cfg.WebHost = "://bad"
			case "api":
				cfg.ApiHost = "://bad"
			}
			svc := NewCheckoutService(appLookup{merchant: "m"}, nil, store, nil, nil, cfg)
			got, err := svc.Create(t.Context(), req)
			require.ErrorContains(t, err, tc.want)
			require.Nil(t, got)
			require.Zero(t, orders.saves)
		})
	}
}

// 将令牌、商户、应用和订单号分别错配，任何一个不匹配都不能展示或支付该订单。
func TestCheckoutOrderScopeAndWallet(t *testing.T) {
	ctx := t.Context()
	cfg := walletConfig().Plugin.PaymentConfig
	token, err := genAggregateToken(dto.AggregateToken{AppNo: "a", OrderNo: "o"}, cfg)
	require.NoError(t, err)
	_, _, err = loadCashierOrder(ctx, token, "o", cfg, appLookup{}, nil)
	require.ErrorContains(t, err, "应用无效")
	_, _, err = loadCashierOrder(ctx, token, "o", cfg, checkoutApps{}, &failingOrderRead{err: context.Canceled})
	require.ErrorIs(t, err, context.Canceled)
	for _, row := range []*entity.PaymentOrder{
		nil, {AppNo: "b", MchNo: "m", OrderNo: "o"}, {AppNo: "a", MchNo: "other", OrderNo: "o"}, {AppNo: "a", MchNo: "m", OrderNo: "other"},
	} {
		_, _, err = loadCashierOrder(ctx, token, "o", cfg, checkoutApps{}, &walletOrders{row: row})
		require.ErrorContains(t, err, "订单不存在")
	}
	orders := &walletOrders{row: &entity.PaymentOrder{OrderNo: "o", AppNo: "a", MchNo: "m", Status: payment.Status_Created, TimeExpire: time.Now().Add(time.Hour).Unix()}}
	pay := &walletPayments{}
	svc := NewCheckoutService(checkoutApps{}, nil, orders, nil, pay, cfg)
	_, err = svc.Payment(ctx, &public.CashierPaymentOrder{})
	require.ErrorContains(t, err, "payment_method")
	req := &public.CashierPaymentOrder{OrderNo: "o", Token: "invalid", PaymentMethod: payment.Payment_Wechat, PaymentProduct: payment.PaymentProduct_JSAPI, OpenId: "user", AccountNo: "acct"}
	_, err = svc.Payment(ctx, req)
	require.ErrorContains(t, err, "收银台链接无效")
	req.Token = token
	req.PaymentProduct = payment.PaymentProduct_APP
	_, err = svc.Payment(ctx, req)
	require.ErrorContains(t, err, "不支持的支付方式")
	require.Nil(t, pay.request)
	req.PaymentProduct = payment.PaymentProduct_JSAPI
	_, err = svc.Payment(ctx, req)
	require.ErrorContains(t, err, "不支持的支付渠道")
	require.Empty(t, pay.callback)
	require.Empty(t, cashierDevice(0))
	_, err = cashierAccount(ctx, nil, nil, nil, public.QueryCheckoutPaymentMethod{PaymentProduct: payment.PaymentProduct_JSAPI}, domain.RouteOptions{})
	require.ErrorContains(t, err, "不支持的支付方式")
}

// 只有已支付订单才允许返回商户地址，限制协议、主机和用户信息，避免跳回收银台自身。
func TestCheckoutReturnURLBoundaries(t *testing.T) {
	cfg := walletConfig().Plugin.PaymentConfig
	token, err := genAggregateToken(dto.AggregateToken{AppNo: "a", OrderNo: "o"}, cfg)
	require.NoError(t, err)
	row := &entity.PaymentOrder{OrderNo: "o", MchNo: "m", AppNo: "a", Status: payment.Status_Success}
	svc := NewCheckoutService(checkoutApps{}, nil, &walletOrders{row: row}, nil, nil, cfg)
	for _, tc := range []struct {
		url     string
		allowed bool
	}{
		{"https://merchant.invalid/ok", true}, {"http://merchant.invalid/return", true},
		{"https://merchant.invalid" + enum.PaymentSuccessPath, false}, {"https://user@merchant.invalid", false},
		{"https:///missing-host", false}, {"ftp://merchant.invalid", false}, {"://bad", false},
	} {
		row.RedirectURL = tc.url
		snap, err := svc.Snapshot(t.Context(), &public.CashierQueryOrder{Token: token, OrderNo: "o"}, true)
		require.NoError(t, err)
		if tc.allowed {
			require.Equal(t, tc.url, snap.ReturnURL)
		} else {
			require.Empty(t, snap.ReturnURL)
		}
	}
}

type rejectedRoute struct{ domain.Router }

func (rejectedRoute) Select(context.Context, *model.Application, public.QueryCheckoutPaymentMethod, domain.RouteOptions) (*entity.PaymentAccount, error) {
	return nil, context.Canceled
}

// 已解密不代表令牌有效，错误 JSON、空对象和缺少应用号的载荷都必须拒绝。
func TestAggregateTokenContentsAndRedirectErrors(t *testing.T) {
	ctx := t.Context()
	cfg := walletConfig()
	for _, raw := range []string{"{", "null", "{}"} {
		token, err := utils.AesGCMEncryptHex([]byte(raw), []byte(cfg.Plugin.PaymentConfig.Salt))
		require.NoError(t, err)
		_, err = getAggregateToken(token, cfg.Plugin.PaymentConfig)
		require.ErrorContains(t, err, "token无效")
	}
	token, err := genAggregateToken(dto.AggregateToken{AppNo: "a"}, cfg.Plugin.PaymentConfig)
	require.NoError(t, err)
	accounts := &walletAccounts{app: "a"}
	svc := &aggregateService{appRepo: checkoutApps{}, config: cfg, domainRouter: accounts}
	q := &public.AggregateRedirectUrlRequest{Token: token, PaymentMethod: payment.Payment_Wechat, PaymentProduct: payment.PaymentProduct_JSAPI}
	_, err = svc.GetRedirectUrl(ctx, q, enum.CashierPayment)
	require.ErrorContains(t, err, "收银台链接无效")
	_, err = svc.GetRedirectUrl(ctx, q, "/wallet")
	require.ErrorContains(t, err, "不支持的支付渠道")
	svc.config.Plugin.PaymentConfig.WebHost = "://bad"
	_, err = svc.GetRedirectUrl(ctx, q, "/wallet")
	require.ErrorContains(t, err, "web域名格式错误")
	svc.domainRouter = rejectedRoute{}
	_, err = svc.GetRedirectUrl(ctx, q, "/wallet")
	require.ErrorIs(t, err, context.Canceled)
	q.Token = "bad"
	_, err = svc.GetRedirectUrl(ctx, q, "/wallet")
	require.ErrorContains(t, err, "token无效")
	svc.config.Plugin.PaymentConfig.ApiHost = "://bad"
	_, err = svc.Payment(ctx, &public.AggregateOrder{OrderNo: "o", OpenID: "user", AccountNo: "acct", Token: token, Amount: 100, PaymentMethod: payment.Payment_Wechat, PaymentProduct: payment.PaymentProduct_JSAPI}, "")
	require.ErrorContains(t, err, "回调地址")
}

// 聚合支付只排除调用方指定的账号，测试环境和生产环境遵循相同规则。
func TestAggregateExplicitAccountFilter(t *testing.T) {
	cfg := walletConfig()
	token, err := genAggregateToken(dto.AggregateToken{AppNo: "a"}, cfg.Plugin.PaymentConfig)
	require.NoError(t, err)
	adapters := map[channel.Channel]repo.AggregateUser{channel.Channel_Wechat: walletAdapter{}}
	for _, tc := range []struct {
		env        config.Env
		no, filter string
		want       []string
	}{
		{config.EnvTest, "order-a", "", nil},
		{config.EnvTest, "order-b", "first,second", []string{"first", "second"}},
		{config.EnvProd, "order-a", "manual", []string{"manual"}},
		{config.EnvProd, "order-b", "", nil},
	} {
		cfg.Env = tc.env
		accounts := &walletAccounts{app: "a"}
		svc := NewAggregateService(checkoutApps{}, nil, accounts, adapters, nil, nil, accounts, cfg)
		q := &public.AggregateRedirectUrlRequest{Token: token, OrderNo: tc.no, FilterAccountNo: tc.filter, PaymentMethod: payment.Payment_Wechat, PaymentProduct: payment.PaymentProduct_JSAPI}
		_, err := svc.GetRedirectUrl(t.Context(), q, "/wallet")
		require.NoError(t, err)
		require.Equal(t, tc.filter, q.FilterAccountNo)
		require.Equal(t, tc.want, accounts.opts.Excluded)
	}
}
