package application

import (
	"context"
	"github.com/lihongsheng/pay-gateway/plugin/routing/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/routing/dto"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"testing"
)

type active []*entity.Rule

func (a active) Active(context.Context, string, string) ([]*entity.Rule, error) { return a, nil }
func TestRouteDecisions(t *testing.T) {
	row := &entity.Rule{MchNo: "m", AppNo: "a", RuleNo: "R1", RuleAttribute: "single_merchant", RuleAttributeValue: `{"account":["b"]}`, Engine: "builtin", EngineVersion: "v1", SchemaVersion: 1, RuleJSON: `{"condition":"AND","rules":[{"id":"order_amount_minor","operator":"greater_or_equal","value":10000}]}`}
	router := Router{Source: active{row}}
	q := rules.RouteRequest{Merchant: "m", App: "a", Candidates: []rules.Candidate{{Number: "a"}, {Number: "b"}}, Preview: true}
	ctx := context.Background()
	d, err := router.Decide(ctx, q)
	if err != nil || d.Status != rules.Unknown {
		t.Fatal(d, err)
	}
	q.Preview = false
	if d, err = router.Decide(ctx, q); err == nil || d.Status != rules.Unknown {
		t.Fatal(d, err)
	}
	q.Order.AmountMinor = rules.Optional[int64]{Value: 10000, Known: true}
	for _, engine := range []string{"builtin", "expr", "grule"} {
		row.Engine = engine
		d, err = router.Decide(ctx, q)
		if err != nil || d.Status != rules.Hit || len(d.Accounts) != 1 || d.Accounts[0] != "b" || d.Results[0].Engine != engine {
			t.Fatal(d, err)
		}
	}
	q.Candidates = q.Candidates[:1]
	if d, err = router.Decide(ctx, q); err == nil || d.Status != rules.Failed {
		t.Fatal("unavailable target", d, err)
	}
	q.Order.AmountMinor.Value = 9999
	if d, err = router.Decide(ctx, q); err != nil || d.Status != rules.Miss {
		t.Fatal(d, err)
	}
	q.Merchant = "other"
	if _, err = router.Decide(ctx, q); err == nil {
		t.Fatal("foreign rule accepted")
	}
}

func TestRuleEditorContract(t *testing.T) {
	svc := NewRoutingRuleService(&readerStub{}, rulesStub{}).(*routingRuleService)
	leaf := map[string]any{"id": "order_amount_minor", "operator": "greater_or_equal", "value": float64(10000)}
	req := &dto.RoutingRuleCreateRequest{MchNo: "m", AppNo: "a", RuleName: "threshold", RuleAttribute: "single_merchant", Actions: []dto.RuleAction{{PaypalAccountNo: "allowed"}}, Rules: map[string]any{"condition": "AND", "rules": []any{leaf}}}
	ctx := context.Background()
	if err := svc.validateRule(ctx, req); err != nil || req.Engine != "builtin" || req.SchemaVersion != 1 || req.EngineVersion != "v1" {
		t.Fatal(req, err)
	}
	req.Engine = "expr"
	if err := svc.validateRule(ctx, req); err != nil {
		t.Fatal(err)
	}
	leaf["id"] = "order_amount"
	if err := svc.validateRule(ctx, req); err == nil {
		t.Fatal("legacy amount silently converted")
	}
	leaf["id"] = "order_amount_minor"
	req.Engine = "lua"
	if err := svc.validateRule(ctx, req); err == nil {
		t.Fatal("unregistered engine accepted")
	}
}
