package queue

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type rabbitBroker struct {
	url, exchange string
	bindings      []Binding
	conn          atomic.Pointer[amqp.Connection]
	start         chan struct{}
	once          sync.Once
	cancel        context.CancelFunc
	done          chan struct{}
}

func openRabbit(url, namespace string, bindings []Binding) (*rabbitBroker, error) {
	b := &rabbitBroker{url: url, exchange: "gateway." + namespace, bindings: bindings, start: make(chan struct{}), done: make(chan struct{})}
	if err := b.connect(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	b.cancel = cancel
	go b.run(ctx)
	return b, nil
}

func (b *rabbitBroker) queueName(sub Binding) string {
	return b.exchange + "." + sub.Topic + "." + sub.Group
}

func (b *rabbitBroker) connect() error {
	conn, err := amqp.DialConfig(b.url, amqp.Config{Dial: amqp.DefaultDial(5 * time.Second)})
	if err != nil {
		return err
	}
	ch, err := conn.Channel()
	if err == nil {
		defer ch.Close()
		err = b.declare(ch)
	}
	if err != nil {
		conn.Close()
		return err
	}
	b.conn.Store(conn)
	return nil
}

func (b *rabbitBroker) declare(ch *amqp.Channel) error {
	if err := ch.ExchangeDeclare(b.exchange, "direct", true, false, false, false, nil); err != nil {
		return err
	}
	for _, sub := range b.bindings {
		name := b.queueName(sub)
		if _, err := ch.QueueDeclare(name+".failed", true, false, false, false, nil); err != nil {
			return err
		}
		args := amqp.Table{"x-dead-letter-exchange": "", "x-dead-letter-routing-key": name + ".failed"}
		if _, err := ch.QueueDeclare(name, true, false, false, false, args); err != nil {
			return err
		}
		if err := ch.QueueBind(name, sub.Topic, b.exchange, false, nil); err != nil {
			return err
		}
	}
	return nil
}

// Start only after the database and all payment services are ready.
func (b *rabbitBroker) Start() error {
	if b != nil {
		b.once.Do(func() { close(b.start) })
	}
	return nil
}
func (b *rabbitBroker) Close() {
	if b == nil {
		return
	}
	b.cancel()
	<-b.done
}

func (b *rabbitBroker) run(ctx context.Context) {
	defer close(b.done)
	defer func() {
		for _, sub := range b.bindings {
			sub.Handler.NotifyClose()
		}
	}()
	for {
		conn := b.conn.Load()
		closed := conn.NotifyClose(make(chan *amqp.Error, 1))
		var workers sync.WaitGroup
		select {
		case <-ctx.Done():
		case <-closed:
		case <-b.start:
			for _, sub := range b.bindings {
				workers.Add(1)
				go func() {
					defer workers.Done()
					if err := b.consume(ctx, conn, sub); err != nil && ctx.Err() == nil {
						log.Printf("RabbitMQ consumer %s stopped: %v", sub.Group, err)
						conn.Close()
					}
				}()
			}
			select {
			case <-ctx.Done():
			case <-closed:
			}
		}
		conn.Close()
		workers.Wait()
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
			if err := b.connect(); err == nil {
				break
			}
			log.Print("RabbitMQ reconnect failed, retrying")
		}
	}
}

func (b *rabbitBroker) consume(ctx context.Context, conn *amqp.Connection, sub Binding) error {
	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	defer ch.Close()
	if err = ch.Qos(1, 0, false); err != nil {
		return err
	}
	deliveries, err := ch.ConsumeWithContext(ctx, b.queueName(sub), "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	for d := range deliveries {
		if ctx.Err() != nil {
			return nil
		}
		if err := handle(ctx, sub.Handler, d.Body); err != nil {
			log.Printf("RabbitMQ handler %s: %v", sub.Group, err)
			// One redelivery for transient failures, then park for inspection.
			if err = d.Nack(false, !d.Redelivered); err != nil {
				return err
			}
		} else if err = d.Ack(false); err != nil {
			return err
		}
	}
	return errors.New("delivery channel closed")
}

// A separate TTL queue per routing key and interval prevents long delays blocking shorter ones.
func (b *rabbitBroker) Publish(ctx context.Context, topic, key string, body []byte, delay time.Duration) error {
	if b == nil {
		return errors.New("RabbitMQ is not configured")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if topic == "" || delay < 0 {
		return errors.New("invalid RabbitMQ topic or delay")
	}
	ch, err := b.conn.Load().Channel()
	if err != nil {
		return err
	}
	defer ch.Close()
	exchange, route := b.exchange, topic
	if delay > 0 {
		exchange = ""
		route = fmt.Sprintf("%s.delay.%s.%d", b.exchange, topic, delay.Milliseconds())
		args := amqp.Table{"x-message-ttl": delay.Milliseconds(), "x-dead-letter-exchange": b.exchange, "x-dead-letter-routing-key": topic}
		if _, err = ch.QueueDeclare(route, true, false, false, false, args); err != nil {
			return err
		}
	}
	if err = ch.Confirm(false); err != nil {
		return err
	}
	returned := ch.NotifyReturn(make(chan amqp.Return, 1))
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	confirm, err := ch.PublishWithDeferredConfirmWithContext(ctx, exchange, route, true, false, amqp.Publishing{
		ContentType: "application/json", DeliveryMode: amqp.Persistent, MessageId: key, Body: body, Timestamp: time.Now(),
	})
	if err != nil {
		return err
	}
	ok, err := confirm.WaitContext(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("RabbitMQ publish not confirmed")
	}
	select {
	case <-returned:
		return fmt.Errorf("RabbitMQ unroutable topic %s", topic)
	default:
		return nil
	}
}
