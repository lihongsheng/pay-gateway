package rules

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

const sample = `{"schemaVersion":1,"scene":"routing","engine":"builtin","engineVersion":"v1","rules":{"condition":"AND","rules":[{"id":"currency","operator":"in","value":["CNY","USD"]},{"id":"order_amount_minor","operator":"greater_or_equal","value":10000},{"condition":"OR","rules":[{"id":"order_amount_minor","operator":"equal","value":12345},{"fn":"ratio_bps","operator":"greater_or_equal","value":9500}]}]},"action":{"type":"select_matches"}}`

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
		check(Unknown)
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
	for _, pair := range [][2]string{{"order_amount_minor", "account.[].day_order"}, {"builtin", "lua"}, {"v1", "v2"}, {"10000", "1.2"}, {"order_amount_minor", "unknown_field"}, {"ratio_bps", "other"}, {"select_matches", "deny"}} {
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

func TestMembershipAcrossEngines(t *testing.T) {
	facts := Facts{Order: Order{Currency: Optional[string]{"USD", true}, AmountMinor: known(42)}, Account: Candidate{DayOrder: known(4), DaySuccess: known(3)}, Risk: Risk{Failed10m: known(0)}}
	for _, engine := range []string{"builtin", "expr", "grule"} {
		for _, tc := range []struct {
			id, choices string
			match       bool
		}{
			{"currency", `["USD","CNY"]`, true},
			{"order_amount_minor", "[0,42]", true},
			{"order_amount_minor", "[0,43]", false},
			{"account.[].success_bps", "[7500]", true},
			{"ratio_bps", "[7500]", true},
			{"risk.failed_10m", "[0,2]", true},
		} {
			for _, op := range []string{"in", "not_in"} {
				t.Run(engine+"/"+tc.id+"/"+op, func(t *testing.T) {
					n := Node{ID: tc.id, Operator: op, Value: json.RawMessage(tc.choices)}
					if tc.id == "ratio_bps" {
						n.ID = ""
						n.Fn = tc.id
					}
					def := Definition{SchemaVersion: 1, Scene: "routing", Engine: engine, EngineVersion: "v1", Rules: Node{Condition: "AND", Rules: []Node{n}}, Action: Action{Type: "select_matches"}}
					if tc.id == "risk.failed_10m" {
						def.Scene = "risk"
						def.Action = Action{Type: "review", Reason: "test"}
					}
					raw, err := json.Marshal(def)
					if err != nil {
						t.Fatal(err)
					}
					p, err := Engines().Compile("test", raw)
					if err != nil {
						t.Fatal(err)
					}
					want := Miss
					if tc.match == (op == "in") {
						want = Hit
					}
					result, err := p.Evaluate(context.Background(), facts)
					if err != nil || result.Status != want {
						t.Fatalf("want %s, got %+v %v", want, result, err)
					}
					missing, err := p.Evaluate(context.Background(), Facts{})
					if err != nil || missing.Status != Unknown || len(missing.Missing) == 0 {
						t.Fatalf("missing field: %+v %v", missing, err)
					}
				})
			}
		}
	}
}

func TestInvalidIntegerChoices(t *testing.T) {
	for _, v := range []string{`["42"]`, `[]`, `[42,42]`, `[1.2]`, `[-1]`, `42`, `[null]`} {
		raw := strings.Replace(sample, `"greater_or_equal","value":10000`, `"in","value":`+v, 1)
		if _, err := Engines().Compile("test", []byte(raw)); err == nil {
			t.Errorf("accepted %s", v)
		}
	}
}

func TestCheckoutFields(t *testing.T) {
	for _, engine := range []string{"builtin", "grule", "expr"} {
		for _, scene := range []string{"routing", "risk"} {
			t.Run(engine+"/"+scene, func(t *testing.T) {
				nodes := []Node{
					{ID: "country", Operator: "in", Value: json.RawMessage(`["CN","US","CA"]`)},
					{ID: "device", Operator: "equal", Value: json.RawMessage(`"H5"`)},
				}
				method := Node{ID: "payment_method", Operator: "not_in", Value: json.RawMessage(`["Alipay"]`)}
				action := Action{Type: "review", Reason: "test"}
				if scene == "routing" {
					nodes = append(nodes, method)
					action = Action{Type: "select_matches"}
				}
				compile := func(nodes []Node) (*Program, error) {
					raw, err := json.Marshal(Definition{SchemaVersion: 1, Engine: engine, EngineVersion: "v1", Scene: scene, Rules: Node{Condition: "AND", Rules: nodes}, Action: action})
					if err != nil {
						t.Fatal(err)
					}
					return Engines().Compile("fields", raw)
				}
				prog, err := compile(nodes)
				if err != nil {
					t.Fatal(err)
				}
				f := Facts{Order: Order{Country: Text("CA"), Device: Text("H5"), PaymentMethod: Text("Wechat")}}
				check := func(want Status) {
					t.Helper()
					res, err := prog.Evaluate(context.Background(), f)
					if err != nil || res.Status != want {
						t.Fatalf("want %s, got %+v %v", want, res, err)
					}
				}
				check(Hit)
				f.Order.Device = Text("")
				check(Unknown)
				f.Order.Device = Text("PC")
				check(Miss)
				f.Order.Device = Text("H5")
				f.Order.PaymentMethod = Text("Alipay")
				if scene == "routing" {
					check(Miss)
					f.Order.PaymentMethod = Text("")
					check(Unknown)
				} else {
					check(Hit)
					if _, err := compile([]Node{method}); err == nil {
						t.Fatal("payment method accepted in risk")
					}
				}
				for _, id := range []string{"country", "device", "payment_method"} {
					if _, err := compile([]Node{{ID: id, Operator: "equal", Value: json.RawMessage(`"ZZ"`)}}); err == nil {
						t.Fatal("invalid enum accepted", id)
					}
				}
			})
		}
	}
}
