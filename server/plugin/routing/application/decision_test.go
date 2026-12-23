package application

import (
	"context"
	"github.com/lihongsheng/pay-gateway/plugin/routing/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/routing/dto"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"strings"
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
	if _, err := svc.validateRule(ctx, req); err != nil || req.Engine != "builtin" || req.SchemaVersion != 1 || req.EngineVersion != "v1" {
		t.Fatal(req, err)
	}
	req.Engine = "expr"
	if _, err := svc.validateRule(ctx, req); err != nil {
		t.Fatal(err)
	}
	leaf["id"] = "order_amount"
	if _, err := svc.validateRule(ctx, req); err == nil {
		t.Fatal("legacy amount silently converted")
	}
	leaf["id"] = "order_amount_minor"
	req.Engine = "lua"
	if _, err := svc.validateRule(ctx, req); err == nil {
		t.Fatal("unregistered engine accepted")
	}
}

func TestStoredRouteDSL(t *testing.T) {
	for _, engine := range []string{"builtin", "expr", "grule"} {
		req := &dto.RoutingRuleCreateRequest{Engine: engine, RuleAttribute: "multi_merchant", Rules: map[string]any{"condition": "OR", "rules": []any{
			map[string]any{"id": "currency", "operator": "in", "value": []string{"CNY", "EUR"}},
			map[string]any{"id": "order_amount_minor", "operator": "not_in", "value": []int{0, 500}},
		}}}
		dsl, err := validateEngine(req)
		if err != nil || dsl == "" {
			t.Fatalf("%s: %v", engine, err)
		}
		if engine != "builtin" && (!strings.Contains(dsl, "Fns.In") || !strings.Contains(dsl, "Fns.NotIn")) {
			t.Fatal(dsl)
		}
		row := &entity.Rule{Engine: engine, EngineVersion: "v1", SchemaVersion: 1, RuleAttribute: "multi_merchant", RuleDSL: dsl, RuleJSON: `{"condition":"OR","rules":[{"id":"currency","operator":"in","value":["CNY","EUR"]},{"id":"order_amount_minor","operator":"not_in","value":[0,500]}]}`}
		p, err := compileRule(row)
		if err != nil {
			t.Fatal(engine, err)
		}
		f := rules.Facts{Order: rules.Order{Currency: rules.Optional[string]{Known: true, Value: "USD"}, AmountMinor: rules.Optional[int64]{Known: true, Value: 500}}}
		for _, want := range []rules.Status{rules.Miss, rules.Hit} {
			got, err := p.Evaluate(context.Background(), f)
			if err != nil || got.Status != want {
				t.Fatalf("%s: %+v %v", engine, got, err)
			}
			f.Order.AmountMinor.Value = 501
		}
		row.RuleDSL = "true"
		if _, err = compileRule(row); err == nil {
			t.Fatal("unexpected DSL accepted")
		}
	}
}
