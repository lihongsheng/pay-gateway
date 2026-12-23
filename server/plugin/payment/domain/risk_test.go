package domain

import (
	"context"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"testing"
)

type testGate struct{ action string }

func (g testGate) Check(context.Context, rules.RiskRequest) (rules.Decision, error) {
	return rules.Decision{Status: rules.Hit, Action: &rules.Action{Type: g.action}}, nil
}

type newOrder struct{ repo.PaymentOrderRepo }

func (newOrder) GetOrderWithCache(context.Context, public.QueryPaymentRequest) (*entity.PaymentOrder, error) {
	return nil, repo.ErrNotFound
}
func TestRiskBlocksBeforeRouting(t *testing.T) {
	for _, action := range []string{"review", "deny", "invalid"} {
		svc := NewPaymentService(Dependencies{PaymentOrderRepo: newOrder{}, Risk: testGate{action}}, nil)
		_, _, err := svc.Payment(context.Background(), nil, &public.PaymentOrder{AppNo: "a", MchNo: "m"}, &model.Application{AppNo: "a", MchNo: "m"}, nil)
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
	svc := NewPaymentService(Dependencies{PaymentOrderRepo: newOrder{}, Risk: gate}, nil)
	req := &public.PaymentOrder{AppNo: "a", MchNo: "m", Order: public.Order{Country: "US"}, SceneInfo: &public.SceneInfo{Device: "APP"}}
	_, _, err := svc.Payment(context.Background(), nil, req, &model.Application{AppNo: "a", MchNo: "m"}, nil)
	if err == nil || gate.request.Country != "US" || gate.request.Device != "APP" {
		t.Fatal(gate.request, err)
	}
}
