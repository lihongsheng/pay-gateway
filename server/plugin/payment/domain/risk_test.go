package domain

import (
	"context"
	"testing"

	"github.com/lihongsheng/pay-gateway/shared/rules"
)

type testGate struct{ action string }

func (g testGate) Check(context.Context, rules.RiskRequest) (rules.Decision, error) {
	return rules.Decision{Status: rules.Hit, Action: &rules.Action{Type: g.action}}, nil
}

func TestRiskBlocksBeforeRouting(t *testing.T) {
	for _, action := range []string{"review", "deny", "invalid"} {
		svc := NewPaymentService(Dependencies{Risk: testGate{action}}, nil)
		_, _, err := svc.Payment(context.Background(), createdOrder(), paymentRequest(), testApp(), nil)
		if err == nil {
			t.Fatal("payment accepted", action)
		}
	}
}

type gateCapture struct{ request rules.RiskRequest }

func (g *gateCapture) Check(_ context.Context, q rules.RiskRequest) (rules.Decision, error) {
	g.request = q
	return rules.Decision{Status: rules.Hit, Action: &rules.Action{Type: "deny"}}, nil
}
func TestRiskContext(t *testing.T) {
	gate := &gateCapture{}
	svc := NewPaymentService(Dependencies{Risk: gate}, nil)
	req := paymentRequest()
	order := createdOrder()
	req.Order.Country = "US"
	order.Country = req.Order.Country
	_, _, err := svc.Payment(context.Background(), order, req, testApp(), nil)
	if err == nil || gate.request.Country != "US" || gate.request.Device != "APP" {
		t.Fatal(gate.request, err)
	}
}
