package queue

import (
	"context"
	"fmt"
	amqp "github.com/rabbitmq/amqp091-go"
	"net/url"
	"os"
	"testing"
	"time"
)

type receiver chan string

func (r receiver) Message(_ context.Context, msg string) error { r <- msg; return nil }
func (receiver) NotifyClose()                                  {}

// Run in an isolated test broker, or inside the compose rabbitmq container.
func TestDelivery(t *testing.T) {
	addr := os.Getenv("RABBITMQ_TEST_URL")
	if addr == "" && os.Getenv("RABBITMQ_DEFAULT_PASS") != "" {
		u := url.URL{Scheme: "amqp", Host: "127.0.0.1", Path: "/", User: url.UserPassword(os.Getenv("RABBITMQ_DEFAULT_USER"), os.Getenv("RABBITMQ_DEFAULT_PASS"))}
		addr = u.String()
	}
	if addr == "" {
		t.Skip("set RABBITMQ_TEST_URL")
	}
	first, second := make(receiver, 4), make(receiver, 4)
	b, err := openRabbit(addr, fmt.Sprintf("test%d", time.Now().UnixNano()), []Binding{{"payment", "one", first}, {"payment", "two", second}})
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		b.Close()
		conn, err := amqp.Dial(addr)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		ch, err := conn.Channel()
		if err != nil {
			t.Error(err)
			return
		}
		defer ch.Close()
		for _, sub := range b.bindings {
			for _, suffix := range []string{"", ".failed"} {
				if _, err := ch.QueueDelete(b.queueName(sub)+suffix, false, false, false); err != nil {
					t.Error(err)
				}
			}
		}
		if _, err := ch.QueueDelete(b.exchange+".delay.payment.700", false, false, false); err != nil {
			t.Error(err)
		}
		if err := ch.ExchangeDelete(b.exchange, false, false); err != nil {
			t.Error(err)
		}
	}()
	if err := b.Start(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	start := time.Now()
	if err := b.Publish(ctx, "payment", "1", []byte("later"), 700*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if err := b.Publish(ctx, "payment", "2", []byte("now"), 0); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"now", "later"} {
		for _, c := range []receiver{first, second} {
			select {
			case msg := <-c:
				if msg != expected {
					t.Fatalf("expected %s, got %s", expected, msg)
				}
				if msg == "later" && time.Since(start) < 690*time.Millisecond {
					t.Fatal("premature delivery")
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		}
	}
	if err := b.Publish(ctx, "unknown", "3", nil, 0); err == nil {
		t.Fatal("unroutable message was accepted")
	}
}
