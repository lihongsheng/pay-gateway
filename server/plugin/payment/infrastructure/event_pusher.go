package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/queue"
)

type Event interface {
	Publish(context.Context, event.Event, string) error
	PublishAfter(context.Context, event.Event, string, time.Duration) error
}

type eventImpl struct{ producer queue.Publisher }

func NewEvent(producer queue.Publisher) Event { return &eventImpl{producer: producer} }
func (e *eventImpl) Publish(ctx context.Context, evt event.Event, topic string) error {
	return e.PublishAfter(ctx, evt, topic, 0)
}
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
