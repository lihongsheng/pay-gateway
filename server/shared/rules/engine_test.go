package rules

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

const sample = `{"schemaVersion":1,"scene":"routing","engine":"builtin","engineVersion":"v1","rules":{"condition":"AND","rules":[{"id":"currency","operator":"in","value":["CNY","USD"]},{"id":"order_amount_minor","operator":"greater_or_equal","value":10000},{"condition":"OR","rules":[{"id":"account.[].day_order","operator":"equal","value":0},{"fn":"ratio_bps","args":["account.[].day_success","account.[].day_order"],"operator":"greater_or_equal","value":9500}]}]},"action":{"type":"select_matches"}}`

func known(v int64) Optional[int64] { return Optional[int64]{v, true} }
func TestEngineParity(t *testing.T) {
	for _, engine := range []string{"builtin", "expr", "grule"} {
		p, err := Engines().Compile("R1", []byte(strings.Replace(sample, "builtin", engine, 1)))
		if err != nil {
			t.Fatal(err)
		}
		f := Facts{Order: Order{Currency: Optional[string]{"CNY", true}, AmountMinor: known(10000)}, Account: Candidate{Number: "a", DaySuccess: known(19), DayOrder: known(20)}}
		check := func(expected Status) {
			t.Helper()
			result, err := p.Evaluate(context.Background(), f)
			if err != nil || result.Status != expected || result.Engine != engine || result.RuleNo != "R1" || result.Candidate != "a" || (result.Action != nil) != (expected == Hit) {
				t.Fatalf("%+v %v", result, err)
			}
			if expected == Unknown && len(result.Missing) == 0 {
				t.Fatal("missing field not reported")
			}
			if _, err := json.Marshal(result); err != nil {
				t.Fatal(err)
			}
		}
		check(Hit)
		f.Account.DaySuccess = known(18)
		check(Miss)
		f.Account.DayOrder = known(0)
		check(Hit)
		f.Order.AmountMinor = Optional[int64]{}
		check(Unknown)
		f.Order.Currency.Value = "EUR"
		check(Miss)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		got, err := p.Evaluate(ctx, f)
		if err == nil || got.Status != Failed || got.ErrorCode != "cancelled" || got.Action != nil {
			t.Fatal(got, err)
		}
	}
}
func TestInvalidDefinitions(t *testing.T) {
	for _, pair := range [][2]string{{"builtin", "lua"}, {"v1", "v2"}, {"10000", "1.2"}, {"order_amount_minor", "unknown_field"}, {"ratio_bps", "other"}, {"select_matches", "deny"}} {
		if _, err := Engines().Compile("bad", []byte(strings.Replace(sample, pair[0], pair[1], 1))); err == nil {
			t.Fatal(pair)
		}
	}
}
func TestRiskPrecedence(t *testing.T) {
	var programs []*Program
	for _, action := range []string{"review", "deny", "review"} {
		raw := `{"schemaVersion":1,"scene":"risk","engine":"expr","engineVersion":"v1","rules":{"condition":"AND","rules":[{"id":"risk.failed_10m","operator":"greater_or_equal","value":5}]},"action":{"type":"` + action + `","reason":"HIGH_FAILURE_COUNT"}}`
		p, err := Engines().Compile(action, []byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		programs = append(programs, p)
	}
	got, err := RiskDecision(context.Background(), programs, Facts{})
	if err != nil || got.Status != Unknown || got.Action != nil {
		t.Fatal(got, err)
	}
	got, err = RiskDecision(context.Background(), programs, Facts{Risk: Risk{Failed10m: known(5)}})
	if err != nil || got.Status != Hit || got.Action.Type != "deny" || len(got.Results) != 3 {
		t.Fatal(got, err)
	}
}
