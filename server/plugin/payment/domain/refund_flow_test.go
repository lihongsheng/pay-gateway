package domain

import (
	"context"
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/driver/dto"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/lihongsheng/payment-sdk/enum/refund"
	"github.com/stretchr/testify/require"
)

type refundStore struct {
	repo.RefundRepo
	stored, saved                 *model.RefundOrder
	readErr, reserveErr, writeErr error
	duplicate                     bool
}

func (s *refundStore) GetFromCache(context.Context, public.RefundQueryRequest) (*model.RefundOrder, error) {
	if s.readErr != nil {
		return nil, s.readErr
	}
	copy := *s.stored
	return &copy, nil
}

func (s *refundStore) Reserve(_ context.Context, m *model.RefundOrder) (bool, error) {
	if s.duplicate {
		*m = *s.stored
	}
	return !s.duplicate && s.reserveErr == nil, s.reserveErr
}

func (s *refundStore) Save(_ context.Context, m *model.RefundOrder) error {
	copy := *m
	s.saved = &copy
	return s.writeErr
}

func refundFixture() (*paymentStore, *refundStore, *refundDriver, Dependencies) {
	paid := pendingOrder()
	paid.Status = payment.Status_Success
	paid.OutMchTradeNo = "external"
	orders := &paymentStore{order: paid}
	refunds := &refundStore{stored: &model.RefundOrder{
		MchNo: "merchant", AppNo: "app", TradeNo: "trade", OrderNo: "order",
		RefundNo: "refund", RefundTradeNo: "rt", RefundAmount: 200, Status: int64(refund.Status_Pending),
	}}
	driver := &refundDriver{
		response: &dto.RefundDetail{Status: refund.Status_Success, TradeRefundNo: "external-refund"},
		callback: &dto.CallbackRefundDetail{
			Status: refund.Status_Success, RefundNo: "rt", TradeNo: "external", TradeRefundNo: "external-refund",
			Amount: dto.Amount{Total: 200, Currency: "CNY"},
		},
	}
	deps := Dependencies{
		PaymentOrderRepo: orders, RefundRepo: refunds, PaymentAccountRepo: accountPort{account: testAccount()},
		Channels: channelPort{refund: driver},
	}
	deps.Config.ApiHost = "https://gateway.invalid"
	return orders, refunds, driver, deps
}

// 将退款占额、请求渠道和保存结果分开断言，防止重复退款或提前确认。
func TestRefundSubmission(t *testing.T) {
	for _, tc := range []struct {
		name, message string
		sent          bool
	}{
		{"success", "", true}, {"duplicate", "", false},
		{"missing order", "订单不存在", false}, {"read", "系统异常", false}, {"account", "系统异常", false},
		{"limit", "退款总金额", false}, {"reservation failure", "退款占额失败", false},
		{"driver config", "未确认", false}, {"bad host", "未确认", false},
		{"timeout", "未确认", true}, {"empty", "未确认", true}, {"conflict", "状态已变化", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			orders, refunds, d, deps := refundFixture()
			switch tc.name {
			case "missing order":
				orders.order = nil
			case "read":
				orders.readErr = context.Canceled
			case "account":
				deps.PaymentAccountRepo = accountPort{err: context.Canceled}
			case "limit":
				refunds.reserveErr = repo.ErrRefundLimit
			case "reservation failure":
				refunds.reserveErr = context.Canceled
			case "duplicate":
				refunds.duplicate = true
			case "driver config":
				deps.Channels = channelPort{err: context.Canceled}
			case "bad host":
				deps.Config.ApiHost = "://bad"
			case "timeout":
				d.err = context.DeadlineExceeded
			case "empty":
				d.response = nil
			case "conflict":
				refunds.writeErr = repo.ErrOrderChanged
			}
			req := &public.RefundRequest{
				MchNo: "merchant", AppNo: "app", OrderNo: "order", RefundNo: "refund", Amount: public.Amount{Total: 200},
			}
			got, err := NewRefundService(deps).Refund(t.Context(), req, testApp())
			require.Equal(t, tc.sent, d.request != nil)
			if tc.sent {
				require.Equal(t, "trade", d.request.OrderNo)
				require.Equal(t, "CNY", d.request.Amount.Currency)
				require.EqualValues(t, 500, d.request.OrderAmount.Total)
				require.EqualValues(t, 200, d.request.Amount.Total)
				require.Contains(t, d.request.NotifyUrl, d.request.RefundNo)
			}
			if tc.message != "" {
				require.ErrorContains(t, err, tc.message)
				require.Nil(t, got)
			} else {
				require.NoError(t, err)
				if tc.name == "duplicate" {
					require.Equal(t, "rt", got.RefundTradeNo)
				} else {
					require.Equal(t, "external-refund", got.OutMchTradeNo)
					require.EqualValues(t, refund.Status_Success, got.Status)
				}
			}
			require.Equal(t, tc.name == "success" || tc.name == "conflict", refunds.saved != nil)
		})
	}
}

// 退款结果可能来自查单或回调。确认失败时不能提前更新原支付单。
func TestRefundConfirmation(t *testing.T) {
	for _, source := range []string{"callback", "query"} {
		for _, scenario := range []string{"success", "unchanged", "missing refund", "read error", "missing payment", "payment read", "account", "driver config", "channel error", "save failure"} {
			t.Run(source+"/"+scenario, func(t *testing.T) {
				orders, refunds, d, deps := refundFixture()
				switch scenario {
				case "unchanged":
					d.response.Status = refund.Status_Pending
					d.callback.Status = refund.Status_Pending
				case "missing refund":
					refunds.readErr = repo.ErrNotFound
				case "read error":
					refunds.readErr = context.Canceled
				case "missing payment":
					orders.order = nil
				case "payment read":
					orders.readErr = context.Canceled
				case "account":
					deps.PaymentAccountRepo = accountPort{err: context.Canceled}
				case "driver config":
					deps.Channels = channelPort{err: context.Canceled}
				case "channel error":
					d.err = context.Canceled
				case "save failure":
					refunds.writeErr = repo.ErrOrderChanged
				}
				svc := NewRefundService(deps)
				var got *model.RefundOrder
				var err error
				if source == "callback" {
					_, got, err = svc.Callback(t.Context(), nil, "rt", testApp(), nil, nil)
				} else {
					got, err = svc.Query(t.Context(), &public.RefundQueryRequest{RefundTradeNo: "rt"}, testApp())
				}
				switch scenario {
				case "success":
					require.NoError(t, err)
					require.EqualValues(t, refund.Status_Success, got.Status)
					require.Equal(t, "external-refund", refunds.saved.OutMchTradeNo)
					if source == "callback" {
						require.False(t, got.SuccessTime.IsZero())
						require.Equal(t, payment.Status_Refund, orders.changes["status"])
					}
				case "unchanged":
					require.NoError(t, err)
					require.Nil(t, refunds.saved)
					require.Zero(t, orders.updates)
				default:
					require.Error(t, err)
					require.Nil(t, got)
					require.Zero(t, orders.updates)
					require.Equal(t, scenario == "save failure", refunds.saved != nil)
				}
			})
		}
	}
}

// 渠道已确认退款且退款单已保存时，原支付单更新冲突不会撤销已确认的退款结果。
func TestRefundCallbackAfterPaymentUpdateConflict(t *testing.T) {
	orders, refunds, _, deps := refundFixture()
	orders.updateErr = repo.ErrOrderChanged
	svc := NewRefundService(deps)
	_, err := svc.Refund(t.Context(), &public.RefundRequest{}, testApp())
	require.ErrorContains(t, err, "app_no")
	require.Nil(t, refunds.saved)

	_, got, err := svc.Callback(t.Context(), nil, "rt", testApp(), nil, nil)
	require.NoError(t, err)
	require.EqualValues(t, refund.Status_Success, got.Status)
	require.Equal(t, got.Status, refunds.saved.Status)
	require.Equal(t, 1, orders.updates)
}

// 退款号、原交易号和金额都必须与本地记录一致，校验失败时两张单据都不能更新。
func TestRefundCallbackRejectsMismatchedReferences(t *testing.T) {
	for _, change := range []func(*dto.CallbackRefundDetail){
		func(c *dto.CallbackRefundDetail) { c.RefundNo = "other" },
		func(c *dto.CallbackRefundDetail) { c.TradeNo = "other" },
		func(c *dto.CallbackRefundDetail) { c.Amount.Total++ },
	} {
		orders, refunds, d, deps := refundFixture()
		change(d.callback)
		_, _, err := NewRefundService(deps).Callback(t.Context(), nil, "rt", testApp(), nil, nil)
		require.Error(t, err)
		require.Nil(t, refunds.saved)
		require.Zero(t, orders.updates)
	}
}
