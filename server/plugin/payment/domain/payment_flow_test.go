package domain

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/driver/dto"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	sdkerr "github.com/lihongsheng/payment-sdk/errors"
	"github.com/stretchr/testify/require"
)

func createdOrder() *entity.PaymentOrder {
	o := pendingOrder()
	o.ID = 1
	o.OrderSubject = "book"
	o.TimeExpire = time.Now().Add(time.Hour).Unix()
	o.Status = payment.Status_Created
	o.PaymentAccountNo = ""
	o.Retry = enum.MaxRetryPaymentDefault
	return o
}

func paymentRequest() *public.PaymentOrder {
	return &public.PaymentOrder{
		MchNo: "merchant", AppNo: "app", PaymentMethod: payment.Payment_Wechat, PaymentProduct: payment.PaymentProduct_JSAPI,
		Order: public.Order{
			OrderNo: "order", Subject: "book", Amount: public.Amount{Total: 500, Currency: "CNY"},
			Goods: []public.Goods{{Name: "book", Price: 500, Quantity: 1}},
		},
		SceneInfo: &public.SceneInfo{Device: "APP", ApplicationInfo: &public.ApplicationInfo{AppName: "Shop"}},
	}
}

func makePayment(store *paymentStore, d *paymentDriver) PaymentService {
	port := accountPort{account: testAccount()}
	return NewPaymentService(Dependencies{
		PaymentOrderRepo: store, PaymentAccountRepo: port, Channels: channelPort{pay: d}, Risk: testGate{action: "approved"},
	}, port)
}

func callbackURL(*entity.PaymentAccount) (string, error) {
	return "https://example.invalid/callback", nil
}

// 同时核对发往渠道的参数和落库状态，区分已确认结果与仍需查单的情况。
func TestPaymentChannelOutcomes(t *testing.T) {
	limited := sdkerr.ErrorPaymentLimited("limit")
	for _, tc := range []struct {
		name                string
		response            *dto.PayResponse
		driverErr, writeErr error
		retry               int64
		want                payment.Status
		message             string
	}{
		{name: "success", response: &dto.PayResponse{Status: payment.Status_Success, TradeNo: "external"}, want: payment.Status_Success},
		{name: "pending", response: &dto.PayResponse{Status: payment.Status_Pending}},
		{name: "empty", message: "未确认"},
		{name: "timeout", driverErr: context.DeadlineExceeded, message: "未确认"},
		{name: "retryable refusal", driverErr: limited, want: payment.Status_TempFailed, message: "正在重试"},
		{name: "retry exhausted", driverErr: limited, retry: enum.MaxRetryPaymentLimit, want: payment.Status_Failed, message: "支付失败"},
		{name: "concurrent update", response: &dto.PayResponse{Status: payment.Status_Success}, writeErr: repo.ErrOrderChanged, want: payment.Status_Success, message: "状态已变化"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &paymentStore{updateErr: tc.writeErr}
			d := &paymentDriver{response: tc.response, err: tc.driverErr}
			store.order = createdOrder()
			if tc.retry != 0 {
				store.order.Status = payment.Status_TempFailed
				store.order.Retry = tc.retry
			}
			resp, order, err := makePayment(store, d).Payment(t.Context(), store.order, paymentRequest(), testApp(), callbackURL)
			if tc.message != "" {
				require.ErrorContains(t, err, tc.message)
				require.Nil(t, resp)
			} else {
				require.NoError(t, err)
				require.Equal(t, tc.response.Status, resp.Status)
				require.Equal(t, tc.response.TradeNo, resp.OutTradeNo)
			}
			require.Equal(t, 1, store.reservations)
			require.NotNil(t, d.request)
			require.Equal(t, order.TradeNo, d.request.Order.OrderNo)
			require.Equal(t, "https://example.invalid/callback", d.request.NotifyUrl)
			require.EqualValues(t, 500, d.request.Order.Amount.Total)
			require.Len(t, d.request.Order.Goods, 1)
			if tc.want == 0 {
				require.Zero(t, store.updates)
				require.Equal(t, payment.Status_Pending, order.Status)
			} else {
				require.Equal(t, 1, store.updates)
				require.Equal(t, payment.Status_Pending, store.previous)
				require.Equal(t, tc.want, store.changes["status"])
			}
		})
	}
}

// 并发占单冲突后只能复用匹配的已有订单，不能再次调用渠道扣款。
func TestPaymentReservationConflict(t *testing.T) {
	for _, tc := range []struct {
		name   string
		amount int64
		err    error
		reuse  bool
	}{
		{"winner", 500, repo.ErrOrderChanged, true},
		{"different amount", 501, repo.ErrOrderChanged, false},
		{"winner unavailable", 0, repo.ErrOrderChanged, false},
		{"storage failure", 0, context.Canceled, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &paymentStore{reserveErr: tc.err}
			if tc.amount != 0 {
				s.winner = &model.PaymentOrder{OrderNo: "order", TradeNo: "winner", PaymentAmount: tc.amount, Currency: "CNY"}
			}
			d := &paymentDriver{}
			res, _, err := makePayment(s, d).Payment(t.Context(), createdOrder(), paymentRequest(), testApp(), callbackURL)
			require.Nil(t, d.request)
			if tc.reuse {
				require.NoError(t, err)
				require.Equal(t, "winner", res.TradeNo)
			} else {
				require.ErrorIs(t, err, tc.err)
				require.Nil(t, res)
			}
		})
	}
}

// 验证重复下单时的订单复用条件和参数校验，防止复用内容不符的订单。
func TestPaymentReplayAndValidation(t *testing.T) {
	svc := NewPaymentService(Dependencies{}, nil)
	order := pendingOrder()
	order.ID = 1
	res, _, err := svc.Payment(t.Context(), order, paymentRequest(), testApp(), nil)
	require.NoError(t, err)
	require.Equal(t, "trade", res.TradeNo)
	for _, change := range []func(*public.PaymentOrder){
		func(q *public.PaymentOrder) { q.Order.Amount.Total++ },
		func(q *public.PaymentOrder) { q.Order.Amount.Currency = "USD" },
		func(q *public.PaymentOrder) { q.Order.Country = "US" },
		func(q *public.PaymentOrder) { q.Order.OrderNo = "different" },
	} {
		q := paymentRequest()
		change(q)
		_, _, err := svc.Payment(t.Context(), order, q, testApp(), nil)
		require.Error(t, err)
	}
	for _, missing := range []*entity.PaymentOrder{nil, {}} {
		_, _, err = svc.Payment(t.Context(), missing, paymentRequest(), testApp(), nil)
		require.ErrorContains(t, err, "订单不存在")
	}
}

// 仅在渠道关单成功后更新本地状态，并用原状态限制更新范围。
func TestCloseGuardsAndStatusWrite(t *testing.T) {
	failure := errors.New("driver failed")
	for _, tc := range []struct {
		name                                string
		read, account, build, close, update error
		wantErr                             string
		write                               bool
	}{
		{name: "missing", read: repo.ErrNotFound, wantErr: "订单不存在"},
		{name: "storage", read: failure, wantErr: "系统异常"},
		{name: "account", account: failure, wantErr: "账户失败"},
		{name: "driver config", build: failure, wantErr: "构建"},
		{name: "refused", close: failure, wantErr: "关闭订单失败"},
		{name: "unsupported", close: sdkerr.ErrorNoSupport("unsupported"), write: true},
		{name: "closed", write: true},
		{name: "changed", update: repo.ErrOrderChanged, write: true, wantErr: repo.ErrOrderChanged.Error()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &paymentStore{order: pendingOrder(), readErr: tc.read, updateErr: tc.update}
			driver := &paymentDriver{err: tc.close}
			svc := NewPaymentService(Dependencies{
				PaymentOrderRepo: store, PaymentAccountRepo: accountPort{account: testAccount(), err: tc.account},
				Channels: channelPort{pay: driver, err: tc.build},
			}, nil)
			err := svc.Close(t.Context(), public.QueryPaymentRequest{OrderNo: "order"}, testApp())
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			if tc.write {
				require.Equal(t, "trade", driver.closed)
				require.Equal(t, 1, store.updates)
				require.Equal(t, payment.Status_Pending, store.previous)
				require.Equal(t, payment.Status_Close, store.changes["status"])
				require.Equal(t, "apiClose", store.changes["status_from"])
			} else {
				require.Zero(t, store.updates)
			}
		})
	}
}

// 查询与回调都能确认支付，复用相同场景检查两条路径的状态更新和异常处理。
func TestPaymentConfirmation(t *testing.T) {
	for _, source := range []string{"query", "callback"} {
		for _, scenario := range []string{"success", "driver error", "lost update", "unchanged", "account error", "driver config"} {
			t.Run(source+"/"+scenario, func(t *testing.T) {
				store := &paymentStore{order: pendingOrder()}
				driver := &paymentDriver{
					query:    &dto.PayDetail{Status: payment.Status_Success, TradeNo: "ext"},
					callback: &dto.CallbackPayDetail{OrderNo: "trade", TradeNo: "ext", Status: payment.Status_Success, PayAmount: dto.Amount{Currency: "CNY", Total: 500}},
				}
				account := accountPort{account: testAccount()}
				ch := channelPort{pay: driver}
				switch scenario {
				case "driver error":
					driver.err = context.Canceled
				case "lost update":
					store.updateErr = context.Canceled
				case "account error":
					account.err = context.Canceled
				case "driver config":
					ch.err = context.Canceled
				case "unchanged":
					if source == "query" {
						driver.query = &dto.PayDetail{Status: payment.Status_Pending}
					} else {
						store.order.Status = payment.Status_Success
					}
				}
				svc := NewPaymentService(Dependencies{PaymentOrderRepo: store, PaymentAccountRepo: account, Channels: ch}, nil)
				var order *entity.PaymentOrder
				var err error
				if source == "query" {
					order, err = svc.Query(t.Context(), &public.QueryPaymentRequest{OrderNo: "order"}, testApp())
				} else {
					_, order, _, err = svc.Callback(t.Context(), httptest.NewRequest("POST", "/", nil), testApp(), "order")
				}
				switch scenario {
				case "success":
					require.NoError(t, err)
					require.Equal(t, payment.Status_Success, order.Status)
					require.Equal(t, "ext", order.OutMchTradeNo)
					require.Equal(t, payment.Status_Pending, store.previous)
					require.Equal(t, "ext", store.changes["out_mch_trade_no"])
				case "unchanged":
					require.NoError(t, err)
					require.Zero(t, store.updates)
				default:
					require.ErrorIs(t, err, context.Canceled)
					require.Equal(t, scenario == "lost update", store.updates == 1)
				}
			})
		}
	}
}
