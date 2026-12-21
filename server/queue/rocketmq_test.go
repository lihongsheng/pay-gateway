package queue

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/apache/rocketmq-client-go/v2/consumer"
	"github.com/apache/rocketmq-client-go/v2/primitive"
)

type failingHandler struct{ receiver }

func (f failingHandler) Message(context.Context, string) error { return fmt.Errorf("retry") }

func TestDrivers(t *testing.T) {
	h := make(receiver, 1)
	opts := Options{Driver: "rocketmq", Rocket: RocketOptions{NameServers: []string{"127.0.0.1:9876"}}}
	for _, bindings := range [][]Binding{
		{{"pay", "a", h}, {"pay", "a", h}},
		{{"pay.status", "a", h}, {"pay_status", "b", h}},
		{{"pay", "a.b", h}, {"pay", "a_b", h}},
	} {
		if _, err := Open(opts, bindings); err == nil {
			t.Fatal("ambiguous bindings accepted")
		}
	}
	for _, driver := range []string{"unknown", "rabbitmq", "rocketmq"} {
		if _, err := Open(Options{Driver: driver}, nil); err == nil {
			t.Fatal("invalid config accepted", driver)
		}
	}
	for _, sec := range []int{10, 15, 20, 25} {
		msg := rocketMessage("topic", "key", nil, time.Duration(sec)*time.Second)
		if msg.GetProperty("TIMER_DELAY_SEC") != fmt.Sprint(sec) || msg.GetKeys() != "key" {
			t.Fatal("incorrect message properties")
		}
	}
	result, _ := rocketHandler(Binding{Handler: failingHandler{}})(context.Background(), &primitive.MessageExt{})
	if result != consumer.ConsumeRetryLater {
		t.Fatal("failure acknowledged")
	}
}

// Use only with a disposable cluster and the gateway_local_payment_status test topic.
func TestRocketDelivery(t *testing.T) {
	ns := os.Getenv("ROCKETMQ_TEST_NAMESERVER")
	if ns == "" {
		t.Skip("requires disposable RocketMQ")
	}
	id := fmt.Sprint(time.Now().UnixNano())
	a, b := make(receiver, 128), make(receiver, 128)
	broker, err := Open(Options{Driver: "rocketmq", Namespace: "local", Rocket: RocketOptions{NameServers: []string{ns}}},
		[]Binding{{"payment.status", "a" + id, a}, {"payment.status", "b" + id, b}})
	if err != nil {
		t.Fatal(err)
	}
	defer broker.Close()
	if err = broker.Start(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	start := time.Now()
	for _, delay := range []time.Duration{5 * time.Second, 0} {
		if err = broker.Publish(ctx, "payment.status", id, []byte(id+delay.String()), delay); err != nil {
			t.Fatal(err)
		}
	}
	for _, delay := range []time.Duration{0, 5 * time.Second} {
		for _, r := range []receiver{a, b} {
			for {
				select {
				case msg := <-r:
					if len(msg) < len(id) || msg[:len(id)] != id {
						continue
					}
					if msg != id+delay.String() || time.Since(start) < delay-time.Second {
						t.Fatalf("unexpected %q at %s", msg, time.Since(start))
					}
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
				break
			}
		}
	}
}
