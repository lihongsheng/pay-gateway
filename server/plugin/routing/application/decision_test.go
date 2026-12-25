package application

import (
	"context"
	"strings"
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin/routing/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/routing/dto"
	"github.com/lihongsheng/pay-gateway/shared/rules"
)

type active []*entity.Rule

func (a active) Active(context.Context, string, string) ([]*entity.Rule, error) { return a, nil }
func TestRouteDecisions(t *testing.T) {
	row := &entity.Rule{MchNo: "m", AppNo: "a", RuleNo: "R1", ThenJSON: `{"mode":"SPECIFY_ACCOUNT","accounts":["b"]}`, Engine: "builtin", EngineVersion: "v1", SchemaVersion: 1, RuleJSON: `{"condition":"AND","rules":[{"id":"order_amount_minor","operator":"greater_or_equal","value":10000}]}`}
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
	for _, engine := range []string{"builtin", "expr"} {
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
	req := &dto.RoutingRuleCreateRequest{MchNo: "m", AppNo: "a", RuleName: "threshold", Then: entity.ThenAction{Mode: entity.ModeAccount, Accounts: []string{"allowed"}}, Rules: map[string]any{"condition": "AND", "rules": []any{leaf}}}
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
	for _, engine := range []string{"builtin", "expr"} {
		req := &dto.RoutingRuleCreateRequest{Engine: engine, Then: entity.ThenAction{Mode: entity.ModeMethod, PaymentMethods: []string{"Wechat"}}, Rules: map[string]any{"condition": "OR", "rules": []any{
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
		row := &entity.Rule{Engine: engine, EngineVersion: "v1", SchemaVersion: 1, ThenJSON: `{"mode":"SPECIFY_METHOD","payment_methods":["Wechat"]}`, RuleDSL: dsl, RuleJSON: `{"condition":"OR","rules":[{"id":"currency","operator":"in","value":["CNY","EUR"]},{"id":"order_amount_minor","operator":"not_in","value":[0,500]}]}`}
		p, err := compileRule(row)
		if err != nil {
			t.Fatal(engine, err)
		}
		f := rules.InputCtx{}
		f.String("currency", "USD")
		f.Int("order_amount_minor", 500)
		for _, want := range []rules.Status{rules.Miss, rules.Hit} {
			got, err := p.Evaluate(context.Background(), f)
			if err != nil || got.Status != want {
				t.Fatalf("%s: %+v %v", engine, got, err)
			}
			f.Int("order_amount_minor", 501)
		}
		row.RuleDSL = "true"
		if _, err = compileRule(row); err == nil {
			t.Fatal("unexpected DSL accepted")
		}
	}
}

func TestScoreAndFilter(t *testing.T) {
	row := &entity.Rule{MchNo: "m", AppNo: "a", RuleNo: "R1", Engine: "expr", EngineVersion: "v1", SchemaVersion: 1,
		RuleJSON: `{"condition":"AND","rules":[{"id":"currency","operator":"equal","value":"USD"}]}`,
		ThenJSON: `{"payment_methods":["Wechat"],"mode":"SPECIFY_METHOD_CHANNEL","channels":["Wechat","Fuiou"],"base_weights":{"Fuiou":80},"enable_dynamic_score":true,"score_expr":"clamp(base_weight + success_rate/100, 0, 200)"}`}
	router := Router{Source: active{row}}
	q := rules.RouteRequest{Merchant: "m", App: "a", Order: rules.Order{Currency: rules.Text("USD"), PaymentMethod: rules.Text("Wechat")}, Candidates: []rules.Candidate{{Number: "a", Channel: "Wechat"}, {Number: "b", Channel: "Fuiou"}, {Number: "c", Channel: "Citic"}}}
	ctx := context.Background()
	d, err := router.Decide(ctx, q)
	if err != nil || d.Status != rules.Hit || strings.Join(d.Accounts, ",") != "b,a" || d.Scores["b"] != 175 || d.Scores["a"] != 145 {
		t.Fatal(d, err)
	}
	q.Order.PaymentMethod = rules.Text("Alipay")
	if d, err = router.Decide(ctx, q); err == nil || d.Status != rules.Failed {
		t.Fatal(d, err)
	}
	for _, expr := range []string{"risk_score", "base_weight.foo", "len([1])", "clamp(1,0,100) || true"} {
		invalid := *row
		invalid.ThenJSON = strings.Replace(row.ThenJSON, "clamp(base_weight + success_rate/100, 0, 200)", expr, 1)
		if _, err := compileRule(&invalid); err == nil {
			t.Errorf("accepted %q", expr)
		}
	}
}

func TestDefaultRankingWhenNoRuleMatches(t *testing.T) {
	router := Router{Source: active{}}
	q := rules.RouteRequest{Merchant: "m", App: "a", Candidates: []rules.Candidate{
		{Number: "low", DayOrder: rules.Optional[int64]{Known: true, Value: 100}, DaySuccess: rules.Optional[int64]{Known: true, Value: 40}},
		{Number: "new"},
		{Number: "high", DayOrder: rules.Optional[int64]{Known: true, Value: 100}, DaySuccess: rules.Optional[int64]{Known: true, Value: 98}},
	}}
	d, err := router.Decide(context.Background(), q)
	if err != nil || d.Status != rules.Miss || d.Action != nil || strings.Join(d.Accounts, ",") != "high,new,low" {
		t.Fatal(d, err)
	}
}

func TestSpecifiedAccountPriority(t *testing.T) {
	for _, engine := range []string{"builtin", "expr"} {
		t.Run(engine, func(t *testing.T) {
			row := &entity.Rule{MchNo: "m", AppNo: "a", Engine: engine, EngineVersion: "v1", SchemaVersion: 1,
				RuleJSON: `{"condition":"AND","rules":[{"id":"currency","operator":"equal","value":"USD"}]}`,
				ThenJSON: `{"mode":"SPECIFY_ACCOUNT","accounts":["unavailable","three","two"]}`}
			router := Router{Source: active{row}}
			q := rules.RouteRequest{Merchant: "m", App: "a", Order: rules.Order{Currency: rules.Text("USD"), PaymentMethod: rules.Text("Wechat")}, Candidates: []rules.Candidate{
				{Number: "one", Channel: "Citic"}, {Number: "other", Channel: "Fuiou"}, {Number: "two", Channel: "Wechat"}, {Number: "three", Channel: "Fuiou"},
			}}
			d, err := router.Decide(t.Context(), q)
			if err != nil || strings.Join(d.Accounts, ",") != "three,two" || d.Action.Type != "require_accounts" {
				t.Fatal(d, err)
			}
			q.Candidates = q.Candidates[:2]
			if d, err = router.Decide(t.Context(), q); err == nil || d.Status != rules.Failed || len(d.Accounts) != 0 {
				t.Fatal("specified accounts bypassed", d, err)
			}
		})
	}
}

func TestThenValidation(t *testing.T) {
	svc := NewRoutingRuleService(&readerStub{}, rulesStub{}).(*routingRuleService)
	req := &dto.RoutingRuleCreateRequest{MchNo: "m", AppNo: "a", RuleName: "test", Rules: map[string]any{"condition": "AND", "rules": []any{map[string]any{"id": "currency", "operator": "equal", "value": "USD"}}}}
	for _, a := range []entity.ThenAction{
		{}, {Mode: entity.ModeAccount}, {Mode: entity.ModeAccount, Accounts: []string{"allowed", "outside"}},
		{Mode: entity.ModeAccount, Accounts: []string{"allowed", "allowed"}}, {Accounts: []string{"allowed"}},
		{Mode: entity.ModeChannel}, {Mode: entity.ModeAuto, Channels: []string{"Fuiou"}}, {Mode: entity.ModeMethod, PaymentMethods: []string{"unknown"}},
		{Mode: entity.ModeAuto, BaseWeights: map[string]int64{"Fuiou": 0}}, {Mode: entity.ModeAuto, EnableDynamicScore: true}, {Mode: entity.ModeAuto, ScoreExpr: "total_requests"},
		{Mode: entity.ModeAccount, Accounts: []string{"allowed"}, Channels: []string{"Wechat"}},
		{Mode: entity.ModeAccount, Accounts: []string{"allowed"}, PaymentMethods: []string{"Wechat"}},
		{Mode: entity.ModeAccount, Accounts: []string{"allowed"}, BaseWeights: map[string]int64{"Fuiou": 10}},
		{Mode: entity.ModeMethod}, {Mode: entity.ModeMethodChannel, PaymentMethods: []string{"Wechat"}}, {Mode: entity.ModeMethodChannel, Channels: []string{"Wechat"}},
		{Mode: entity.ModeChannel, Channels: []string{"Wechat"}, BaseWeights: map[string]int64{"Fuiou": 10}},
		{Mode: entity.ModeAuto, Dispatch: "UNKNOWN"}, {Mode: entity.ModeAuto, BaseWeights: map[string]int64{"Fuiou": 10001}},
	} {
		req.Then = a
		if _, err := svc.validateRule(t.Context(), req); err == nil {
			t.Errorf("accepted invalid action %+v", a)
		}
	}
	for _, a := range []entity.ThenAction{
		{Mode: entity.ModeAccount, Accounts: []string{"allowed"}}, {Mode: entity.ModeMethod, PaymentMethods: []string{"Wechat"}},
		{Mode: entity.ModeChannel, Channels: []string{"Fuiou"}}, {Mode: entity.ModeAuto, BaseWeights: map[string]int64{"Fuiou": 1}},
		{Mode: entity.ModeAuto, EnableDynamicScore: true, ScoreExpr: "total_requests"},
		{Mode: entity.ModeAuto}, {Mode: entity.ModeMethodChannel, Channels: []string{"Fuiou"}, PaymentMethods: []string{"Wechat"}, Dispatch: entity.DispatchWeighted},
	} {
		req.Then = a
		if _, err := svc.validateRule(t.Context(), req); err != nil {
			t.Errorf("rejected %+v: %v", a, err)
		}
	}
}

func TestWeightedChannelSelection(t *testing.T) {
	// One channel gets one entry even when it owns two accounts.
	order := []string{"a", "b", "c"}
	channels := map[string]string{"a": "Wechat", "b": "Wechat", "c": "Fuiou"}
	cfg := entity.ThenAction{Mode: entity.ModeAuto, Dispatch: entity.DispatchWeighted}
	check := func(draw float64, scores map[string]float64, want int) {
		t.Helper()
		if i := pickChannel(order, channels, scores, cfg, draw); i != want {
			t.Fatalf("draw %v got %d want %d", draw, i, want)
		}
	}
	check(.499, nil, 0)
	check(.5, nil, 2)
	cfg.BaseWeights = map[string]int64{"Wechat": 70, "Fuiou": 30}
	check(.699, nil, 0)
	check(.70, nil, 2)
	cfg.EnableDynamicScore = true
	check(.001, map[string]float64{"a": 0, "b": 0, "c": 80}, 2)
	check(.8, map[string]float64{"a": -1, "b": -2, "c": 0}, 2)
	check(.1, map[string]float64{"a": -1, "b": -2, "c": 0}, 0)
}

func TestWeightedDispatchDoesNotShuffleDisplay(t *testing.T) {
	cfg := entity.ThenAction{Mode: entity.ModeAuto, Dispatch: entity.DispatchWeighted, EnableDynamicScore: true, ScoreExpr: "base_weight"}
	program, err := newRouteProgram(nil, rules.Action{}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	candidates := []rules.Candidate{{Number: "first", Channel: "Wechat"}, {Number: "second", Channel: "Fuiou"}}
	for _, dispatch := range []bool{false, true} {
		order, scores, err := program.rank(rules.Order{}, candidates, dispatch)
		if err != nil || len(order) != 2 || scores["first"] != 50 || scores["second"] != 50 || (!dispatch && order[0] != "first") {
			t.Fatal(order, scores, err)
		}
	}
}
