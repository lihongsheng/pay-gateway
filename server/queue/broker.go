package queue

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

type Binding struct {
	Topic, Group string
	Handler      Handler
}

type Publisher interface {
	Publish(context.Context, string, string, []byte, time.Duration) error
}

// Broker separates connection setup from consumption, which requires initialized services.
type Broker interface {
	Publisher
	Start() error
	Close()
}

type Options struct {
	Driver    string
	Namespace string
	RabbitURL string
	Rocket    RocketOptions
}

func Open(opts Options, bindings []Binding) (Broker, error) {
	seen := make(map[[2]string]bool)
	for _, sub := range bindings {
		key := [2]string{sub.Topic, sub.Group}
		if sub.Topic == "" || sub.Group == "" || sub.Handler == nil || seen[key] {
			return nil, fmt.Errorf("invalid or duplicate queue binding %q/%q", sub.Topic, sub.Group)
		}
		seen[key] = true
	}
	switch strings.ToLower(strings.TrimSpace(opts.Driver)) {
	case "rabbitmq":
		if opts.RabbitURL == "" {
			return nil, errors.New("missing RabbitMQ URL")
		}
		return openRabbit(opts.RabbitURL, opts.Namespace, bindings)
	case "rocketmq":
		return openRocket(opts.Rocket, opts.Namespace, bindings)
	default:
		return nil, fmt.Errorf("unknown queue driver %q", opts.Driver)
	}
}

func handle(ctx context.Context, h Handler, data []byte) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("handler panic")
		}
	}()
	return h.Message(ctx, string(data))
}
