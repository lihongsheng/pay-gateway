package application

import (
	"context"
	"net/url"
	"strings"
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
	"github.com/lihongsheng/payment-sdk/enum/channel"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/stretchr/testify/require"
)

// winner 模拟另一请求已写入订单，本次保存遇到唯一键冲突后可回读该订单。
type walletOrders struct {
	repo.PaymentOrderRepo
	row    *entity.PaymentOrder
	saves  int
	winner *model.PaymentOrder
}

func (s *walletOrders) GetOrderWithCache(context.Context, public.QueryPaymentRequest) (*entity.PaymentOrder, error) {
	if s.row == nil {
		return nil, repo.ErrNotFound
	}
	return s.row, nil
}

func (s *walletOrders) Save(_ context.Context, o *entity.PaymentOrder) error {
	s.saves++
	if s.winner != nil {
		return repo.ErrOrderChanged
	}
	o.ID = 1
	s.row = o
	return nil
}

func (s *walletOrders) GetModel(context.Context, public.QueryPaymentRequest, []payment.Status) (*model.PaymentOrder, error) {
	return s.winner, nil
}

type walletPayments struct {
	domain.PaymentService
	request  *public.PaymentOrder
	callback string
}

func (p *walletPayments) Payment(_ context.Context, o *entity.PaymentOrder, q *public.PaymentOrder, _ *model.Application, callback func(*entity.PaymentAccount) (string, error)) (*public.PaymentOrderResponse, *entity.PaymentOrder, error) {
	p.request = q
	var err error
	p.callback, err = callback(&entity.PaymentAccount{AccountNo: "acct", Channel: "Wechat"})
	if err != nil {
		return nil, nil, err
	}
	return &public.PaymentOrderResponse{OrderNo: q.Order.OrderNo, Status: payment.Status_Pending}, o, nil
}

func (p *walletPayments) Query(_ context.Context, q *public.QueryPaymentRequest, _ *model.Application) (*entity.PaymentOrder, error) {
	return &entity.PaymentOrder{OrderNo: q.OrderNo, Status: payment.Status_Success, PaymentAmount: 500}, nil
}

type walletAccounts struct {
	repo.PaymentAccountRepo
	domain.Router
	app  string
	opts domain.RouteOptions
}

func (a *walletAccounts) GetByAccountNoFormCache(_ context.Context, no string) (*entity.PaymentAccount, error) {
	if no != "acct" {
		return nil, repo.ErrNotFound
	}
	return &entity.PaymentAccount{AccountNo: no, AppNo: a.app, Channel: "Wechat"}, nil
}

func (a *walletAccounts) Select(ctx context.Context, _ *model.Application, _ public.QueryCheckoutPaymentMethod, opts domain.RouteOptions) (*entity.PaymentAccount, error) {
	a.opts = opts
	return a.GetByAccountNoFormCache(ctx, "acct")
}

func (a *walletAccounts) GetAvailablePayment(ctx context.Context, _ *public.QueryCheckoutPaymentMethod, _ *model.Application) ([]*entity.PaymentAccount, error) {
	acct, err := a.GetByAccountNoFormCache(ctx, "acct")
	return []*entity.PaymentAccount{acct}, err
}

type walletAdapter struct{}

func (walletAdapter) RedirectUrl(_ context.Context, redirect string, _ *entity.PaymentAccount, _ payment.Payment) (string, error) {
	return redirect, nil
}

func (walletAdapter) GetUserOpenID(_ context.Context, code string, _ *entity.PaymentAccount, _ *model.Application, _ payment.Payment) (string, error) {
	if code != "valid" {
		return "", context.Canceled
	}
	return "user", nil
}

func walletConfig() config.Config {
	var cfg config.Config
	cfg.Plugin.PaymentConfig.WebHost = "https://web.invalid"
	cfg.Plugin.PaymentConfig.ApiHost = "https://api.invalid"
	cfg.Plugin.PaymentConfig.Salt = strings.Repeat("a", 32)
	return cfg
}

// 沿用同一笔订单完成创建、查询和付款，核对重复请求、过期订单和已支付订单的处理。
func TestHostedCheckoutLifecycle(t *testing.T) {
	ctx := t.Context()
	cfg := walletConfig().Plugin.PaymentConfig
	orders := &walletOrders{}
	pay := &walletPayments{}
	adapters := map[channel.Channel]repo.AggregateUser{channel.Channel_Wechat: walletAdapter{}}
	svc := NewCheckoutService(checkoutApps{}, nil, orders, adapters, pay, cfg)
	order := public.Order{
		OrderNo: "order", Country: "CN", Subject: "book", Amount: public.Amount{Total: 500, Currency: "CNY"},
		Goods: []public.Goods{{Name: "book", Quantity: 1, Price: 500}},
	}
	create := &public.CashierCreateOrder{AppNo: "a", Order: order}
	created, err := svc.Create(ctx, create)
	require.NoError(t, err)
	require.Len(t, orders.row.PaymentOrderProducts, 1)
	require.NotEmpty(t, created.TradeNo)
	again, err := svc.Create(ctx, create)
	require.NoError(t, err)
	require.Equal(t, created.TradeNo, again.TradeNo)
	require.Equal(t, 1, orders.saves)
	create.Order.Amount.Total++
	_, err = svc.Create(ctx, create)
	require.ErrorContains(t, err, "不匹配")
	u, err := url.Parse(created.OpenURL)
	require.NoError(t, err)
	token := u.Query().Get("action_token")
	detail, err := svc.Query(ctx, &public.CashierQueryOrder{OrderNo: "order", Token: token})
	require.NoError(t, err)
	require.EqualValues(t, 500, detail.Order.Amount.Total)
	req := &public.CashierPaymentOrder{
		OrderNo: "order", Token: token, OpenId: "user", AccountNo: "acct",
		PaymentMethod: payment.Payment_Wechat, PaymentProduct: payment.PaymentProduct_JSAPI,
		SceneInfo: &public.SceneInfo{Device: "APP"},
	}
	resp, err := svc.Payment(ctx, req)
	require.NoError(t, err)
	require.Equal(t, payment.Status_Pending, resp.Status)
	require.Equal(t, "CN", pay.request.Order.Country)
	require.EqualValues(t, "Wechat", pay.request.SceneInfo.Device)
	require.Contains(t, pay.callback, "https://api.invalid/")
	require.EqualValues(t, "APP", req.SceneInfo.Device)
	orders.row.TimeExpire = time.Now().Unix() - 60
	_, err = svc.Payment(ctx, req)
	require.ErrorContains(t, err, "过期")
	orders.row.Status = payment.Status_Success
	pay.request = nil
	resp, err = svc.Payment(ctx, req)
	require.NoError(t, err)
	require.Equal(t, payment.Status_Success, resp.Status)
	require.Nil(t, pay.request)
}

// 模拟并发创建时另一请求先写入，只有金额、币种和账单国家一致才能复用该订单。
func TestCheckoutConcurrentWinnerMustMatchOrder(t *testing.T) {
	orders := &walletOrders{winner: &model.PaymentOrder{TradeNo: "winner", PaymentAmount: 500, Currency: "CNY", Country: "CN"}}
	svc := NewCheckoutService(checkoutApps{}, nil, orders, nil, nil, walletConfig().Plugin.PaymentConfig)
	req := &public.CashierCreateOrder{AppNo: "a", Order: public.Order{
		OrderNo: "order", Subject: "book", Country: "CN", Amount: public.Amount{Total: 500, Currency: "CNY"},
	}}
	got, err := svc.Create(t.Context(), req)
	require.NoError(t, err)
	require.Equal(t, "winner", got.TradeNo)
	orders.winner.Country = "US"
	_, err = svc.Create(t.Context(), req)
	require.ErrorIs(t, err, repo.ErrOrderChanged)
}

// 应用级令牌用于发起聚合支付，订单级令牌只能查询绑定的订单。
func TestAggregateWalletBoundary(t *testing.T) {
	ctx := t.Context()
	cfg := walletConfig()
	accounts := &walletAccounts{app: "a"}
	pay := &walletPayments{}
	orders := &walletOrders{row: &entity.PaymentOrder{
		ID:      1,
		OrderNo: "order", AppNo: "a", MchNo: "m", Country: "CN", Currency: "CNY", PaymentAmount: 500,
		TimeExpire: time.Now().Unix() + 600, Status: payment.Status_Created,
	}}
	adapters := map[channel.Channel]repo.AggregateUser{channel.Channel_Wechat: walletAdapter{}}
	svc := NewAggregateService(checkoutApps{}, orders, accounts, adapters, nil, pay, accounts, cfg)
	token, err := genAggregateToken(dto.AggregateToken{AppNo: "a"}, cfg.Plugin.PaymentConfig)
	require.NoError(t, err)
	bound, err := genAggregateToken(dto.AggregateToken{AppNo: "a", OrderNo: "order"}, cfg.Plugin.PaymentConfig)
	require.NoError(t, err)
	redirect := &public.AggregateRedirectUrlRequest{
		Token: token, PaymentMethod: payment.Payment_Wechat, PaymentProduct: payment.PaymentProduct_JSAPI,
		AccountNo: "acct", FilterAccountNo: "skip1,skip2", OrderNo: "order", Country: "US",
	}
	raw, err := svc.GetRedirectUrl(ctx, redirect, "/wallet")
	require.NoError(t, err)
	u, err := url.Parse(raw)
	require.NoError(t, err)
	require.Equal(t, "US", u.Query().Get("country"))
	require.Equal(t, []string{"skip1", "skip2"}, accounts.opts.Excluded)
	require.Equal(t, "acct", accounts.opts.Pinned)
	redirect.Token = bound
	_, err = svc.GetRedirectUrl(ctx, redirect, enum.CashierPayment)
	require.NoError(t, err)
	require.EqualValues(t, 500, accounts.opts.Amount.Total)
	require.Equal(t, "CN", redirect.Country)
	orders.row.Status = payment.Status_Success
	_, err = svc.GetRedirectUrl(ctx, redirect, enum.CashierPayment)
	require.ErrorContains(t, err, "不可支付")

	auth := public.AggregateUserOpenIDRequest{Token: token, PaymentMethod: payment.Payment_Wechat, AccountNo: "acct", AuthCode: "valid"}
	id, err := svc.GetUserOpenID(ctx, auth)
	require.NoError(t, err)
	require.Equal(t, "user", id)
	auth.AuthCode = "invalid"
	_, err = svc.GetUserOpenID(ctx, auth)
	require.ErrorIs(t, err, context.Canceled)
	accounts.app = "other"
	_, err = svc.GetUserOpenID(ctx, auth)
	require.ErrorContains(t, err, "无效应用")
	accounts.app = "a"
	req := &public.AggregateOrder{
		Token: token, OrderNo: "order", AccountNo: "acct", OpenID: "user", Amount: 500,
		PaymentMethod: payment.Payment_Wechat, PaymentProduct: payment.PaymentProduct_JSAPI,
	}
	_, err = svc.Payment(ctx, req, "")
	require.NoError(t, err)
	require.Equal(t, "m", pay.request.MchNo)
	require.EqualValues(t, 500, pay.request.Order.Amount.Total)
	require.Contains(t, pay.request.RedirectUrl, "order_no=order")
	detail, err := svc.Query(ctx, bound, "order")
	require.NoError(t, err)
	require.Equal(t, payment.Status_Success, detail.Status)
	_, err = svc.Query(ctx, bound, "another")
	require.Error(t, err)
	req.Token = bound
	_, err = svc.Payment(ctx, req, "")
	require.Error(t, err)
}
