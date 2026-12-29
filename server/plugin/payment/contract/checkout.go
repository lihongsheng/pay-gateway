package contract

import (
	"context"

	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/errors"
	"github.com/lihongsheng/pay-gateway/shared/checkout"
)

type CheckoutQuery = public.CashierQueryOrder
type CheckoutPayment = public.CashierPaymentOrder
type CheckoutRedirect = public.AggregateRedirectUrlRequest
type PaymentError = errors.Error

const InvalidParam = errors.ErrCodeInvalidParam

// Checkout only exposes operations on an existing order. Creation requires merchant signing.
type Checkout interface {
	// Snapshot 校验收银台令牌并返回订单快照，第二个业务参数为真时仅查询状态。
	Snapshot(context.Context, *CheckoutQuery, bool) (*checkout.Snapshot, error)
	// Query 按令牌绑定的订单返回付款详情。
	Query(context.Context, *CheckoutQuery) (*public.PaymentOrderDetail, error)
	// Payment 向支付域提交所选钱包和付款参数，返回支付结果及后续动作。
	Payment(context.Context, *CheckoutPayment) (*public.PaymentOrderResponse, error)
	// Redirect 按订单和钱包配置生成付款人授权地址。
	Redirect(context.Context, *CheckoutRedirect) (string, error)
}
