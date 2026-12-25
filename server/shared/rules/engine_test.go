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
	for _, engine := range []string{"builtin", "expr"} {
		p, err := Engines().Compile("R1", []byte(strings.Replace(sample, "builtin", engine, 1)))
		if err != nil {
			t.Fatal(err)
		}
		f := InputCtx{}
		f.String("currency", "CNY")
		f.Int("order_amount_minor", 10000)
		f.Int("ratio_bps", 9500)
		check := func(expected Status) {
			t.Helper()
			result, err := p.Evaluate(context.Background(), f)
			if err != nil || result.Status != expected || result.Engine != engine || result.RuleNo != "R1" || result.Action != nil {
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
		f.Int("ratio_bps", 9000)
		check(Miss)
		delete(f, "ratio_bps")
		check(Unknown)
		delete(f, "order_amount_minor")
		check(Unknown)
		f.String("currency", "EUR")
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
	for _, pair := range [][2]string{{"order_amount_minor", "account.[].day_order"}, {"builtin", "lua"}, {"builtin", "grule"}, {"v1", "v2"}, {"10000", "1.2"}, {"order_amount_minor", "unknown_field"}, {"ratio_bps", "other"}, {"select_matches", "deny"}} {
		if _, err := Engines().Compile("bad", []byte(strings.Replace(sample, pair[0], pair[1], 1))); err == nil {
			t.Fatal(pair)
		}
	}
}
func TestMembershipAcrossEngines(t *testing.T) {
	facts := InputCtx{}
	facts.String("currency", "USD")
	facts.Int("order_amount_minor", 42)
	facts.Int("ratio_bps", 7500)
	facts.Int("account.[].success_bps", 7500)
	facts.Int("risk.failed_10m", 0)
	for _, engine := range []string{"builtin", "expr"} {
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
					missing, err := p.Evaluate(context.Background(), InputCtx{})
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
	for _, engine := range []string{"builtin", "expr"} {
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
				f := InputCtx{}
				f.String("country", "CA")
				f.String("device", "H5")
				f.String("payment_method", "Wechat")
				check := func(want Status) {
					t.Helper()
					res, err := prog.Evaluate(context.Background(), f)
					if err != nil || res.Status != want {
						t.Fatalf("want %s, got %+v %v", want, res, err)
					}
				}
				check(Hit)
				f.String("device", "")
				check(Unknown)
				f.String("device", "PC")
				check(Miss)
				f.String("device", "H5")
				f.String("payment_method", "Alipay")
				if scene == "routing" {
					check(Miss)
					f.String("payment_method", "")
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
