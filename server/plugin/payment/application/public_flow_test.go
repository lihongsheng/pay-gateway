package application

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin/payment/contextkey"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	local "github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/driver/dto"
	"github.com/lihongsheng/payment-sdk/enum"
	"github.com/lihongsheng/payment-sdk/enum/channel"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/stretchr/testify/require"
)

// 复用收银台的支付模拟实现，按需注入渠道错误或同步回调内容。
type publicPayments struct {
	walletPayments
	err    error
	detail *dto.CallbackPayDetail
}

func (p *publicPayments) Close(context.Context, public.QueryPaymentRequest, *model.Application) error {
	return p.err
}

func (p *publicPayments) Query(context.Context, *public.QueryPaymentRequest, *model.Application) (*entity.PaymentOrder, error) {
	return &entity.PaymentOrder{OrderNo: "o", PaymentOrderProducts: []entity.Product{{Sku: "book"}}}, p.err
}

func (p *publicPayments) Payment(c context.Context, o *entity.PaymentOrder, q *public.PaymentOrder, a *model.Application, cb func(*entity.PaymentAccount) (string, error)) (*public.PaymentOrderResponse, *entity.PaymentOrder, error) {
	if p.err != nil {
		return nil, nil, p.err
	}
	return p.walletPayments.Payment(c, o, q, a, cb)
}

func (p *publicPayments) Callback(context.Context, *http.Request, *model.Application, string) (*dto.CallbackPayDetail, *entity.PaymentOrder, *entity.PaymentAccount, error) {
	return p.detail, &entity.PaymentOrder{OrderNo: "o"}, &entity.PaymentAccount{AccountNo: "acct"}, p.err
}

type publicRefunds struct {
	domain.RefundService
	err        error
	row        model.RefundOrder
	callbackNo string
}

func (r *publicRefunds) Refund(_ context.Context, q *public.RefundRequest, _ *model.Application) (*model.RefundOrder, error) {
	r.row.RefundNo = q.RefundNo
	r.row.RefundAmount = q.Amount.Total
	return &r.row, r.err
}

func (r *publicRefunds) Query(context.Context, *public.RefundQueryRequest, *model.Application) (*model.RefundOrder, error) {
	return &r.row, r.err
}

func (r *publicRefunds) Callback(_ context.Context, _ *http.Request, no string, _ *model.Application, _ *entity.PaymentOrder, _ *entity.PaymentAccount) (*dto.CallbackRefundDetail, *model.RefundOrder, error) {
	r.callbackNo = no
	return &dto.CallbackRefundDetail{Response: "ack"}, &r.row, r.err
}

// 测试账号验证标记写入失败时，渠道仍应收到已经处理成功的支付回执。
type accountVerification struct {
	repo.PaymentAccountRepo
	verified string
}

func (a *accountVerification) SetPayValidateSuccess(_ context.Context, no string) error {
	a.verified = no
	return context.Canceled
}

func validOrder(app string) *public.PaymentOrder {
	return &public.PaymentOrder{AppNo: app, PaymentMethod: payment.Payment_Wechat, PaymentProduct: payment.PaymentProduct_JSAPI, Payer: public.Payer{OpenID: "user"}, Order: public.Order{OrderNo: "o", Subject: "book", Amount: public.Amount{Total: 500, Currency: "CNY"}}}
}

// 请求中的应用号必须与上下文一致，商户号由已验证的应用提供。
func TestPublicPaymentAndRefundScope(t *testing.T) {
	for _, tc := range []struct {
		name, app string
		failure   error
	}{{"accepted", "app", nil}, {"wrong app", "other", nil}, {"channel failure", "app", context.DeadlineExceeded}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := contextkey.WithAppInfo(t.Context(), &model.Application{AppNo: "app", MchNo: "m"})
			pay := &publicPayments{err: tc.failure}
			ref := &publicRefunds{err: tc.failure}
			group := &domain.ServiceGroup{PaymentService: pay, RefundService: ref}
			orders := &walletOrders{}
			p := paymentService{domain: group, paymentOrderRepo: orders, config: walletConfig().Plugin.PaymentConfig}
			r := refundService{domain: group}
			check := func(err error) {
				t.Helper()
				if tc.app != "app" {
					require.ErrorContains(t, err, "应用不存在")
				} else {
					require.ErrorIs(t, err, tc.failure)
				}
			}
			q := validOrder(tc.app)
			result, err := p.Payment(ctx, q, "req")
			check(err)
			if tc.app == "app" {
				require.Equal(t, 1, orders.saves)
				require.NotZero(t, orders.row.ID)
				require.Equal(t, "m", orders.row.MchNo)
			} else {
				require.Zero(t, orders.saves)
			}
			query := &public.QueryPaymentRequest{AppNo: tc.app, OrderNo: "o"}
			check(p.Close(ctx, query))
			detail, err := p.Query(ctx, query)
			check(err)
			request := &public.RefundRequest{AppNo: tc.app, OrderNo: "o", RefundNo: "r", Amount: public.Amount{Total: 120}}
			rr, err := r.Refund(ctx, request)
			check(err)
			got, err := r.Query(ctx, &public.RefundQueryRequest{AppNo: tc.app, RefundNo: "r"})
			check(err)
			if tc.app != "app" {
				require.Empty(t, query.MchNo)
				require.Nil(t, pay.request)
				return
			}
			require.Equal(t, "m", query.MchNo)
			require.Equal(t, "m", request.MchNo)
			require.Equal(t, "req", q.RequestID)
			if tc.failure != nil {
				return
			}
			require.Equal(t, "o", result.OrderNo)
			require.NotEmpty(t, pay.callback)
			require.Len(t, detail.Order.Goods, 1)
			require.Equal(t, "r", rr.RefundNo)
			require.EqualValues(t, 120, got.Amount.Total)
		})
	}
	ctx := contextkey.WithAppInfo(t.Context(), &model.Application{AppNo: "app", MchNo: "m", MultiChannel: local.MultiChannel_Enable})
	_, err := (&paymentService{}).Payment(ctx, validOrder("app"), "req")
	require.ErrorContains(t, err, "请指定支付渠道")
}

// 同步回调要保留渠道签名头。支付回调携带退款事件时，退款处理失败也要返回错误。
func TestDirectCallbackAcknowledgements(t *testing.T) {
	ctx := t.Context()
	apps := appLookup{merchant: "m"}
	pay := &publicPayments{detail: &dto.CallbackPayDetail{Response: "signed", ResponseHeaders: http.Header{"Signature": {"value"}}, Status: payment.Status_Success}}
	ref := &publicRefunds{}
	group := &domain.ServiceGroup{PaymentService: pay, RefundService: ref}
	accounts := &accountVerification{}
	p := paymentService{appRepo: apps, domain: group, paymentAccountRepo: accounts}
	r := refundService{appRepo: apps, domain: group}
	req := func() *http.Request { return httptest.NewRequest(http.MethodPost, "/callback", nil) }
	_, err := p.Callback(ctx, req(), "unknown", "o", false)
	require.Error(t, err)
	_, err = r.Callback(ctx, req(), "unknown", "r")
	require.Error(t, err)
	reply, err := p.PublishCallback(ctx, req(), channel.Channel_Citic.String(), "m", "app", "o", true)
	require.NoError(t, err)
	require.Equal(t, "signed", reply.Body)
	require.Equal(t, "value", reply.Headers.Get("Signature"))
	require.Equal(t, "acct", accounts.verified)
	ack, err := r.PublishCallback(ctx, req(), channel.Channel_Chengxinfu.String(), "m", "app", "r")
	require.NoError(t, err)
	require.Equal(t, "ack", ack)
	pay.detail.EventAction = enum.Event_REFUND
	pay.detail.EventRefund = &dto.EventRefundActionParams{RefundNo: "forwarded"}
	for _, failure := range []error{nil, context.Canceled} {
		ref.err = failure
		_, err = p.Callback(ctx, req(), "app", "o", false)
		require.ErrorIs(t, err, failure)
		require.Equal(t, "forwarded", ref.callbackNo)
		_, err = r.Callback(ctx, req(), "app", "r")
		require.ErrorIs(t, err, failure)
	}
	pay.err = context.DeadlineExceeded
	_, err = p.Callback(ctx, req(), "app", "o", false)
	require.ErrorIs(t, err, pay.err)
}
