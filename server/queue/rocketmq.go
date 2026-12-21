package queue

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	rocket "github.com/apache/rocketmq-client-go/v2"
	"github.com/apache/rocketmq-client-go/v2/consumer"
	"github.com/apache/rocketmq-client-go/v2/primitive"
	"github.com/apache/rocketmq-client-go/v2/producer"
)

type RocketOptions struct {
	NameServers          []string
	AccessKey, SecretKey string
}

type rocketBroker struct {
	prefix          string
	producer        rocket.Producer
	bindings        []Binding
	consumers       []rocket.PushConsumer
	mu              sync.Mutex
	started, closed bool
}

// The remoting SDK expects IP addresses, while Compose supplies service names.
func rocketAddresses(names []string) (primitive.NamesrvAddr, error) {
	if len(names) == 0 {
		return nil, errors.New("missing RocketMQ nameservers")
	}
	var addrs primitive.NamesrvAddr
	for _, name := range names {
		addr, err := net.ResolveTCPAddr("tcp", strings.TrimSpace(name))
		if err != nil || addr.IP == nil || addr.Port == 0 {
			return nil, fmt.Errorf("invalid RocketMQ nameserver %q", name)
		}
		addrs = append(addrs, addr.String())
	}
	return addrs, nil
}

func openRocket(opts RocketOptions, namespace string, bindings []Binding) (*rocketBroker, error) {
	// Reject ambiguous mappings before creating any SDK resources.
	topics := make(map[string]string)
	groups := make(map[string]bool)
	for _, sub := range bindings {
		topic := rocketName(sub.Topic)
		group := topic + "_" + rocketName(sub.Group)
		if original, ok := topics[topic]; ok && original != sub.Topic {
			return nil, fmt.Errorf("RocketMQ topic name collision: %s and %s", original, sub.Topic)
		}
		if groups[group] {
			return nil, fmt.Errorf("RocketMQ group name collision: %s", group)
		}
		topics[topic], groups[group] = sub.Topic, true
	}
	addrs, err := rocketAddresses(opts.NameServers)
	if err != nil {
		return nil, err
	}
	if (opts.AccessKey == "") != (opts.SecretKey == "") {
		return nil, errors.New("RocketMQ requires both access and secret keys")
	}
	b := &rocketBroker{prefix: "gateway_" + rocketName(namespace) + "_", bindings: bindings}
	po := []producer.Option{producer.WithNameServer(addrs), producer.WithGroupName(b.prefix + "publisher"), producer.WithRetry(2), producer.WithSendMsgTimeout(5 * time.Second)}
	co := []consumer.Option{consumer.WithNameServer(addrs), consumer.WithConsumerModel(consumer.Clustering),
		consumer.WithConsumeFromWhere(consumer.ConsumeFromFirstOffset), consumer.WithConsumeMessageBatchMaxSize(1),
		consumer.WithConsumeGoroutineNums(1), consumer.WithMaxReconsumeTimes(1)}
	if opts.AccessKey != "" {
		creds := primitive.Credentials{AccessKey: opts.AccessKey, SecretKey: opts.SecretKey}
		po = append(po, producer.WithCredentials(creds))
		co = append(co, consumer.WithCredentials(creds))
	}
	b.producer, err = rocket.NewProducer(po...)
	if err != nil {
		return nil, err
	}
	if err = b.producer.Start(); err != nil {
		b.producer.Shutdown()
		return nil, err
	}
	for _, sub := range bindings {
		// Group names alone are not unique across payment and refund topics.
		topic := b.prefix + rocketName(sub.Topic)
		c, err := rocket.NewPushConsumer(append(co, consumer.WithGroupName(topic+"_"+rocketName(sub.Group)))...)
		if err != nil {
			b.Close()
			return nil, err
		}
		b.consumers = append(b.consumers, c)
		if err = c.Subscribe(topic, consumer.MessageSelector{}, rocketHandler(sub)); err != nil {
			b.Close()
			return nil, err
		}
	}
	return b, nil
}

func rocketHandler(sub Binding) func(context.Context, ...*primitive.MessageExt) (consumer.ConsumeResult, error) {
	return func(ctx context.Context, msgs ...*primitive.MessageExt) (consumer.ConsumeResult, error) {
		for _, msg := range msgs {
			if err := handle(ctx, sub.Handler, msg.Body); err != nil {
				log.Printf("RocketMQ handler %s: %v", sub.Group, err)
				return consumer.ConsumeRetryLater, nil
			}
		}
		return consumer.ConsumeSuccess, nil
	}
}

func (b *rocketBroker) Start() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return errors.New("RocketMQ closed")
	}
	if b.started {
		return nil
	}
	for i, c := range b.consumers {
		if err := c.Start(); err != nil {
			b.shutdown()
			return fmt.Errorf("RocketMQ group %s: %w", b.bindings[i].Group, err)
		}
	}
	b.started = true
	return nil
}
func (b *rocketBroker) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.closed {
		b.shutdown()
	}
}
func (b *rocketBroker) shutdown() {
	b.closed = true
	for _, c := range b.consumers {
		c.Shutdown()
	}
	b.producer.Shutdown()
	for _, sub := range b.bindings {
		sub.Handler.NotifyClose()
	}
}

func rocketMessage(topic, key string, body []byte, delay time.Duration) *primitive.Message {
	msg := primitive.NewMessage(topic, body)
	if key != "" {
		msg.WithKeys([]string{key})
	}
	if delay > 0 {
		// RocketMQ 5 timer wheel, relative to broker time. Round up to whole seconds.
		seconds := 1 + (delay-1)/time.Second
		msg.WithProperty("TIMER_DELAY_SEC", strconv.FormatInt(int64(seconds), 10))
	}
	return msg
}

func (b *rocketBroker) Publish(ctx context.Context, topic, key string, body []byte, delay time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if topic == "" || delay < 0 {
		return errors.New("invalid RocketMQ topic or delay")
	}
	msg := rocketMessage(b.prefix+rocketName(topic), key, body, delay)
	res, err := b.producer.SendSync(ctx, msg)
	if err != nil {
		return err
	}
	if res == nil || res.Status != primitive.SendOK {
		return errors.New("RocketMQ publish not confirmed")
	}
	return nil
}

func rocketName(s string) string { return strings.ReplaceAll(s, ".", "_") }
