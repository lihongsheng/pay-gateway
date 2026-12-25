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
	Snapshot(context.Context, *CheckoutQuery, bool) (*checkout.Snapshot, error)
	Query(context.Context, *CheckoutQuery) (*public.PaymentOrderDetail, error)
	Payment(context.Context, *CheckoutPayment) (*public.PaymentOrderResponse, error)
	Redirect(context.Context, *CheckoutRedirect) (string, error)
}
