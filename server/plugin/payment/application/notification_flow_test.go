package application

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lihongsheng/pay-gateway/internal/testkit"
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

type deliveryLog struct {
	*retryRecorder
	record *model.NotifyRecord
	status enum.NotifyStatus
}

func (d *deliveryLog) Get(context.Context, string, string, enum.NotifyType, string) (*model.NotifyRecord, error) {
	if d.record == nil {
		return nil, repo.ErrNotFound
	}
	return d.record, nil
}

func (d *deliveryLog) Save(_ context.Context, r *model.NotifyRecord) error {
	r.ID = 9
	d.record = r
	return nil
}

func (d *deliveryLog) Claim(_ context.Context, id int64, kind enum.NotifyType, count int, m, a, no string) (bool, error) {
	return id == 9 && m == "m" && a == "a" && no == "no" && count == enum.NotifyRetryMax && int64(kind) == d.record.NotifyType, nil
}

func (d *deliveryLog) UpdateStatus(_ context.Context, id int64, status enum.NotifyStatus, _ string) error {
	if id != 9 {
		return repo.ErrNotFound
	}
	d.status = status
	return nil
}

type deliveryOrder struct {
	repo.PaymentOrderRepo
	order     *entity.PaymentOrder
	confirmed enum.NotifyStatus
	expire    *model.PaymentExpireRecord
	timeout   bool
}

func (s *deliveryOrder) GetOrderWithCache(context.Context, public.QueryPaymentRequest) (*entity.PaymentOrder, error) {
	return s.order, nil
}

func (s *deliveryOrder) ConfirmNotifyStatus(_ context.Context, _, _ string, _ int64, status enum.NotifyStatus) error {
	s.confirmed = status
	return nil
}

func (s *deliveryOrder) SavePaymentExpireRecord(_ context.Context, row *model.PaymentExpireRecord) error {
	s.expire = row
	return nil
}

func (s *deliveryOrder) UpdateStatus(_ context.Context, _ *entity.PaymentOrder, old payment.Status, changes map[string]any) error {
	s.timeout = old == payment.Status_Pending && changes["status"] == payment.Status_TimeOut
	return nil
}

type deliveryRefund struct {
	repo.RefundRepo
	row       *model.RefundOrder
	confirmed enum.NotifyStatus
}

func (s *deliveryRefund) GetFromCache(context.Context, public.RefundQueryRequest) (*model.RefundOrder, error) {
	return s.row, nil
}

func (s *deliveryRefund) ConfirmNotifyStatus(_ context.Context, _, _ string, _ int64, status enum.NotifyStatus) error {
	s.confirmed = status
	return nil
}

// 支付和退款共用重试规则。重复投递不能重复发请求，最后一次失败后必须停止调度。
func TestNotificationDeduplicationAndFinalAttempt(t *testing.T) {
	for _, kind := range []string{"payment", "refund"} {
		for _, scenario := range []string{"delivered", "network failure", "last retry"} {
			t.Run(kind+"/"+scenario, func(t *testing.T) {
				client, redis := testkit.Redis(t)
				locks := infrastructure.Locker{Client: client}
				retry := &retryRecorder{}
				log := &deliveryLog{retryRecorder: retry}
				calls := 0
				send := func(_ context.Context, url string, payload any) (int, error) {
					calls++
					require.Equal(t, "https://example.invalid", url)
					require.NotNil(t, payload)
					switch scenario {
					case "network failure":
						return 0, context.DeadlineExceeded
					case "last retry":
						return http.StatusBadGateway, nil
					}
					return http.StatusOK, nil
				}
				orders := &deliveryOrder{order: &entity.PaymentOrder{OrderNo: "no", AppNo: "a", MchNo: "m", NotifyURL: "https://example.invalid"}}
				refunds := &deliveryRefund{row: &model.RefundOrder{RefundNo: "no", AppNo: "a", MchNo: "m", NotifyURL: "https://example.invalid"}}
				ctx := t.Context()
				var initial, final func() error
				var confirmed *enum.NotifyStatus
				switch kind {
				case "payment":
					p := &paymentService{sendCallback: send, paymentOrderRepo: orders, locks: locks, notifyRepo: log, event: retry}
					confirmed = &orders.confirmed
					initial = func() error {
						return p.GenNotifyHandler(ctx, event.PaymentOrderStatusEvent{
							AppNo: "a", MchNo: "m", OrderNo: "no", NewStatus: payment.Status_Success,
						})
					}
					final = func() error {
						return p.NotifyHandler(ctx, event.PaymentNotifyRetryEvent{
							NotifyID: 9, NotifyCount: enum.NotifyRetryMax, AppNo: "a", MchNo: "m", OrderNo: "no",
						})
					}
				case "refund":
					r := &refundService{sendCallback: send, refundRepo: refunds, locks: locks, notifyRepo: log, event: retry}
					confirmed = &refunds.confirmed
					initial = func() error {
						return r.GenNotifyHandler(ctx, event.RefundOrderStatusEvent{
							AppNo: "a", MchNo: "m", RefundNo: "no", NewStatus: refund.Status_Success,
						})
					}
					final = func() error {
						return r.NotifyHandler(ctx, event.RefundNotifyRetryEvent{
							NotifyID: 9, NotifyCount: enum.NotifyRetryMax, AppNo: "a", MchNo: "m", RefundNo: "no",
						})
					}
				}
				require.NoError(t, initial())
				require.NoError(t, initial())
				require.Empty(t, redis.Keys())
				require.Equal(t, 1, calls)
				require.Equal(t, "no", log.record.OutNo)
				if scenario == "delivered" {
					require.Equal(t, enum.NotifyStatus_Success, *confirmed)
					require.Nil(t, retry.message)
				} else {
					require.Zero(t, *confirmed)
					require.Equal(t, 2*enum.NotifyRetryStep, retry.delay)
					retry.message = nil
					require.NoError(t, final())
					require.Equal(t, 2, calls)
					require.Nil(t, retry.message)
					require.Equal(t, enum.NotifyStatus_Fail, *confirmed)
				}
				require.Equal(t, *confirmed, log.status)
			})
		}
	}
}

// 未过期的订单写入到期记录，已过期的订单立即进入超时处理。
func TestPaymentExpiryScheduling(t *testing.T) {
	ctx := t.Context()
	orders := &deliveryOrder{order: &entity.PaymentOrder{OrderNo: "order", Status: payment.Status_Pending, TimeExpire: time.Now().Unix() + 3600}}
	svc := &paymentService{paymentOrderRepo: orders}
	evt := event.PaymentOrderStatusEvent{OrderNo: "order", NewStatus: payment.Status_Pending}
	require.NoError(t, svc.GenPaymentExpireRecord(ctx, evt))
	require.Equal(t, orders.order.TimeExpire, orders.expire.ExpireTime.Unix())
	require.False(t, orders.timeout)
	orders.expire = nil
	orders.order.TimeExpire = time.Now().Unix() - 3600
	require.NoError(t, svc.GenPaymentExpireRecord(ctx, evt))
	require.True(t, orders.timeout)
	require.Nil(t, orders.expire)
}

type callbackPublisher struct {
	repo.Event
	body []byte
	err  error
}

func (p *callbackPublisher) Publish(_ context.Context, msg event.Event, _ string) error {
	switch v := msg.(type) {
	case *event.PaymentCallbackEvent:
		p.body = v.Body
	case *event.RefundCallbackEvent:
		p.body = v.Body
	}
	return p.err
}

// 模拟消息投递成功和失败，检查原始回调报文是否保留、投递错误是否传回调用方。
func TestQueuedCallbackAcknowledgement(t *testing.T) {
	ctx := t.Context()
	pub := &callbackPublisher{}
	p := &paymentService{event: pub, channels: infrastructure.Channels{}}
	r := &refundService{event: pub, channels: infrastructure.Channels{}}
	for _, kind := range []string{"payment", "refund"} {
		for _, failure := range []error{nil, context.Canceled} {
			pub.body = nil
			pub.err = failure
			req := httptest.NewRequest(http.MethodPost, "/callback", strings.NewReader("payload"))
			var err error
			if kind == "payment" {
				_, err = p.PublishCallback(ctx, req, "Alipay", "m", "a", "o", false)
			} else {
				_, err = r.PublishCallback(ctx, req, "Alipay", "m", "a", "r")
			}
			require.ErrorIs(t, err, failure)
			require.Equal(t, "payload", string(pub.body))
		}
	}
}
