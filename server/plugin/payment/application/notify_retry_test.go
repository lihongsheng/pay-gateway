package application

import (
	"context"
	"github.com/lihongsheng/pay-gateway/plugin/payment/infrastructure"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/config"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"

	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"go.uber.org/zap"
)

type retryRecorder struct {
	repo.NotifyRepo
	repo.Event
	id      int64
	due     time.Time
	topic   string
	delay   time.Duration
	message event.Event
}

func (r *retryRecorder) Retry(_ context.Context, id int64, due time.Time) error {
	r.id, r.due = id, due
	return nil
}

func (r *retryRecorder) PublishAfter(_ context.Context, msg event.Event, topic string, delay time.Duration) error {
	r.message, r.topic, r.delay = msg, topic, delay
	return nil
}

func TestNotifyDelay(t *testing.T) {
	callback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer callback.Close()
	cfg := config.Config{Topic: config.Topic{PaymentNotifyRetry: "pay", RefundNotifyRetry: "refund"}}
	for _, kind := range []string{"pay", "refund"} {
		for attempt := 1; attempt < 5; attempt++ {
			rec := new(retryRecorder)
			start := time.Now()
			if kind == "pay" {
				svc := paymentService{sendCallback: infrastructure.Notify, config: cfg, notifyRepo: rec, event: rec}
				if err := svc.notify(context.Background(), zap.NewNop(), &entity.PaymentOrder{NotifyURL: callback.URL, OrderNo: "order"}, attempt, 42); err != nil {
					t.Fatal(err)
				}
				msg, ok := rec.message.(*event.PaymentNotifyRetryEvent)
				if !ok || msg.NotifyID != 42 || msg.NotifyCount != attempt+1 || msg.OrderNo != "order" {
					t.Fatal("invalid payment retry")
				}
			} else {
				svc := refundService{sendCallback: infrastructure.Notify, config: cfg, notifyRepo: rec, event: rec}
				if err := svc.notify(context.Background(), zap.NewNop(), &model.RefundOrder{NotifyURL: callback.URL, RefundNo: "refund"}, attempt, 42); err != nil {
					t.Fatal(err)
				}
				msg, ok := rec.message.(*event.RefundNotifyRetryEvent)
				if !ok || msg.NotifyID != 42 || msg.NotifyCount != attempt+1 || msg.RefundNo != "refund" {
					t.Fatal("invalid refund retry")
				}
			}
			want := time.Duration(attempt+1) * 5 * time.Second
			if rec.id != 42 || rec.topic != kind || rec.delay != want || rec.due.Before(start.Add(want-time.Second)) {
				t.Fatalf("%s attempt %d failed", kind, attempt)
			}
		}
	}
}
