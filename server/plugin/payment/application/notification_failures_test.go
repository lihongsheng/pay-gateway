package application

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/infrastructure"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/lihongsheng/payment-sdk/enum/refund"
	"github.com/stretchr/testify/require"
)

// 只在成功取得锁时允许释放。提前返回和失败路径同样需要释放锁。
type notifyLock struct {
	busy     bool
	err      error
	releases int
}

func (l *notifyLock) Acquire(context.Context, string, time.Duration) (func(), bool, error) {
	if l.err != nil || l.busy {
		return nil, false, l.err
	}
	return func() { l.releases++ }, true, nil
}

type failedNotification struct {
	repo.NotifyRepo
	lookupErr, saveErr, claimErr error
}

func (s failedNotification) Get(context.Context, string, string, enum.NotifyType, string) (*model.NotifyRecord, error) {
	return nil, s.lookupErr
}

func (s failedNotification) Save(context.Context, *model.NotifyRecord) error { return s.saveErr }
func (s failedNotification) Claim(context.Context, int64, enum.NotifyType, int, string, string, string) (bool, error) {
	return s.claimErr == nil, s.claimErr
}

func (s failedNotification) Retry(context.Context, int64, time.Time) error {
	return context.DeadlineExceeded
}

type failingOrderRead struct {
	repo.PaymentOrderRepo
	err          error
	order        *entity.PaymentOrder
	expiryWrites int
}

func (o *failingOrderRead) GetOrderWithCache(context.Context, public.QueryPaymentRequest) (*entity.PaymentOrder, error) {
	return o.order, o.err
}

func (o *failingOrderRead) UpdateStatus(context.Context, *entity.PaymentOrder, payment.Status, map[string]any) error {
	return repo.ErrOrderChanged
}

func (o *failingOrderRead) SavePaymentExpireRecord(context.Context, *model.PaymentExpireRecord) error {
	o.expiryWrites++
	return context.DeadlineExceeded
}

type failingRefundRead struct {
	repo.RefundRepo
	err error
	row *model.RefundOrder
}

func (r failingRefundRead) GetFromCache(context.Context, public.RefundQueryRequest) (*model.RefundOrder, error) {
	return r.row, r.err
}

// 相同故障分别经过支付和退款入口。记录未落库时不能发送回调，重试时间未写入时不能发队列消息。
func TestNotifyFailureBoundaries(t *testing.T) {
	ctx := t.Context()
	timeout := context.DeadlineExceeded
	for _, kind := range []string{"payment", "refund"} {
		for _, tc := range []struct {
			name            string
			retry           bool
			releases, sends int
		}{
			{"lock error", false, 0, 0}, {"busy", false, 0, 0}, {"order read", false, 1, 0},
			{"no callback", false, 1, 0}, {"lookup", false, 1, 0}, {"save", false, 1, 0},
			{"retry write", false, 1, 1}, {"claim", true, 0, 0}, {"order read", true, 0, 0},
		} {
			path := "initial"
			if tc.retry {
				path = "retry"
			}
			t.Run(kind+"/"+path+"/"+tc.name, func(t *testing.T) {
				lock := &notifyLock{}
				log := failedNotification{}
				url := "https://merchant.invalid"
				var readErr error
				switch tc.name {
				case "lock error":
					lock.err = timeout
				case "busy":
					lock.busy = true
				case "order read":
					readErr = timeout
				case "no callback":
					url = ""
				case "lookup":
					log.lookupErr = timeout
				case "save":
					log.saveErr = timeout
				case "claim":
					log.claimErr = timeout
				}
				calls := 0
				send := func(context.Context, string, any) (int, error) { calls++; return http.StatusBadGateway, nil }
				orders := &failingOrderRead{err: readErr, order: &entity.PaymentOrder{NotifyURL: url}}
				refunds := failingRefundRead{err: readErr, row: &model.RefundOrder{NotifyURL: url}}
				cfg := walletConfig().Plugin.PaymentConfig
				var err error
				if kind == "payment" {
					svc := NewPaymentService(send, lock, nil, orders, nil, nil, log, nil, nil, cfg)
					if tc.retry {
						err = svc.NotifyHandler(ctx, event.PaymentNotifyRetryEvent{NotifyID: 1, NotifyCount: 2})
					} else {
						err = svc.GenNotifyHandler(ctx, event.PaymentOrderStatusEvent{NewStatus: payment.Status_Success})
					}
				} else {
					svc := NewRefundService(send, lock, nil, orders, refunds, nil, log, nil, nil, cfg)
					if tc.retry {
						err = svc.NotifyHandler(ctx, event.RefundNotifyRetryEvent{NotifyID: 1, NotifyCount: 2})
					} else {
						err = svc.GenNotifyHandler(ctx, event.RefundOrderStatusEvent{NewStatus: refund.Status_Success})
					}
				}
				switch tc.name {
				case "busy":
					require.ErrorContains(t, err, "通知处理中")
				case "no callback":
					require.NoError(t, err)
				default:
					require.ErrorIs(t, err, timeout)
				}
				require.Equal(t, tc.sends, calls)
				require.Equal(t, tc.releases, lock.releases)
			})
		}
	}
}

// 过期更新遇到并发冲突时返回仓储错误。当前调度逻辑对新增过期记录失败只记日志。
func TestExpiryWriteFailures(t *testing.T) {
	ctx := t.Context()
	orders := &failingOrderRead{err: context.Canceled, order: &entity.PaymentOrder{Status: payment.Status_TempFailed}}
	svc := paymentService{paymentOrderRepo: orders}
	e := event.PaymentOrderStatusEvent{NewStatus: payment.Status_TempFailed}
	require.ErrorIs(t, svc.GenPaymentExpireRecord(ctx, e), context.Canceled)
	orders.err = nil
	require.ErrorIs(t, svc.GenPaymentExpireRecord(ctx, e), repo.ErrOrderChanged)
	require.Zero(t, orders.expiryWrites)
	orders.order.TimeExpire = time.Now().Add(time.Hour).Unix()
	require.NoError(t, svc.GenPaymentExpireRecord(ctx, e))
	require.Equal(t, 1, orders.expiryWrites)
}

// 未注册的渠道不应收到成功确认，也不能向队列发布未识别的回调。
func TestUnknownChannelCallback(t *testing.T) {
	ctx := t.Context()
	p := paymentService{channels: infrastructure.Channels{}}
	r := refundService{channels: infrastructure.Channels{}}
	request := func() *http.Request { return httptest.NewRequest(http.MethodPost, "/callback", nil) }
	result, err := p.PublishCallback(ctx, request(), "unknown", "m", "a", "o", false)
	require.Error(t, err)
	require.Empty(t, result.Body)
	ack, err := r.PublishCallback(ctx, request(), "unknown", "m", "a", "r")
	require.Error(t, err)
	require.Empty(t, ack)
}
