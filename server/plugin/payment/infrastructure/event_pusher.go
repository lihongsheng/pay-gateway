package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/queue"
)

type Event = repo.Event

type eventImpl struct{ producer queue.Publisher }

func NewEvent(producer queue.Publisher) Event { return &eventImpl{producer: producer} }
func (e *eventImpl) Publish(ctx context.Context, evt event.Event, topic string) error {
	return e.PublishAfter(ctx, evt, topic, 0)
}

// PublishAfter 统一序列化事件并传递事件键，具体延迟机制交给队列适配器实现。
func (e *eventImpl) PublishAfter(ctx context.Context, evt event.Event, topic string, delay time.Duration) error {
	if e.producer == nil {
		return errors.New("queue publisher unavailable")
	}
	data, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	return e.producer.Publish(ctx, topic, evt.GetEventKey(), data, delay)
}
