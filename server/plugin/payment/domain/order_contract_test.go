package domain

import (
	"context"
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/lihongsheng/payment-sdk/enum/refund"
	"github.com/stretchr/testify/require"
)

type orderLookup struct {
	repo.PaymentOrderRepo
	query public.QueryPaymentRequest
	order *entity.PaymentOrder
}

func (r *orderLookup) GetOrderWithCache(_ context.Context, q public.QueryPaymentRequest) (*entity.PaymentOrder, error) {
	r.query = q
	if r.order == nil {
		return nil, repo.ErrNotFound
	}
	return r.order, nil
}

type refundLookup struct {
	repo.RefundRepo
	query public.RefundQueryRequest
	order *model.RefundOrder
}

func (r *refundLookup) GetFromCache(_ context.Context, q public.RefundQueryRequest) (*model.RefundOrder, error) {
	r.query = q
	if r.order == nil {
		return nil, repo.ErrNotFound
	}
	return r.order, nil
}

func TestPaymentTerminalStateAndScope(t *testing.T) {
	ctx := t.Context()
	orders := &orderLookup{order: &entity.PaymentOrder{Status: payment.Status_Success, PaymentAmount: 500}}
	svc := NewPaymentService(Dependencies{PaymentOrderRepo: orders}, nil)
	app := &model.Application{MchNo: "m", AppNo: "a"}
	q := public.QueryPaymentRequest{MchNo: "m", AppNo: "a", OrderNo: "o"}
	got, err := svc.Query(ctx, &q, app)
	require.NoError(t, err)
	require.Same(t, orders.order, got)
	require.ErrorContains(t, svc.Close(ctx, q, app), "支付中")
	_, _, err = svc.Payment(ctx, nil, &public.PaymentOrder{MchNo: "other", AppNo: "a"}, app, nil)
	require.ErrorContains(t, err, "不匹配")
	orders.order = nil
	_, _, _, err = svc.Callback(ctx, nil, app, "callback-order")
	require.ErrorIs(t, err, repo.ErrNotFound)
	require.Equal(t, public.QueryPaymentRequest{MchNo: "m", AppNo: "a", OrderNo: "callback-order"}, orders.query)
}

func TestRefundChecksBeforeChannelCall(t *testing.T) {
	ctx := t.Context()
	orders := &orderLookup{order: &entity.PaymentOrder{Status: payment.Status_Pending, PaymentAmount: 500}}
	refunds := &refundLookup{order: &model.RefundOrder{Status: int64(refund.Status_Success)}}
	svc := NewRefundService(Dependencies{PaymentOrderRepo: orders, RefundRepo: refunds})
	app := &model.Application{MchNo: "m", AppNo: "a"}
	req := &public.RefundRequest{MchNo: "m", AppNo: "a", OrderNo: "o", RefundNo: "r", Amount: public.Amount{Total: 501}}
	_, err := svc.Refund(ctx, req, app)
	require.ErrorContains(t, err, "未完成支付")
	orders.order.Status = payment.Status_Success
	_, err = svc.Refund(ctx, req, app)
	require.ErrorContains(t, err, "退款金额大于支付金额")
	got, err := svc.Query(ctx, &public.RefundQueryRequest{RefundNo: "r"}, app)
	require.NoError(t, err)
	require.Same(t, refunds.order, got)
	require.Equal(t, public.RefundQueryRequest{MchNo: "m", AppNo: "a", RefundNo: "r"}, refunds.query)
	refunds.order = nil
	_, _, err = svc.Callback(ctx, nil, "trade", app, nil, nil)
	require.ErrorContains(t, err, "订单不存在")
	require.Equal(t, public.RefundQueryRequest{MchNo: "m", AppNo: "a", RefundTradeNo: "trade"}, refunds.query)
}

func TestRandomAccountSelection(t *testing.T) {
	router := NewRouterService(nil, nil, nil, nil)
	_, err := router.Rand(nil)
	require.Error(t, err)
	only := &entity.PaymentAccount{AccountNo: "one"}
	got, err := router.Rand([]*entity.PaymentAccount{only})
	require.NoError(t, err)
	require.Same(t, only, got)
}
