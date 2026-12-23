package rules

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
)

func TestGruleOperators(t *testing.T) {
	for _, op := range []string{"equal", "not_equal", "in", "not_in", "greater", "greater_or_equal", "less", "less_or_equal"} {
		n := Node{ID: "order_amount_minor", Operator: op, Value: json.RawMessage("42")}
		if op == "in" || op == "not_in" {
			n.ID = "currency"
			n.Value = json.RawMessage(`["USD"]`)
		}
		for _, field := range []string{n.ID, "currency"} {
			if field == "currency" && op != "equal" && op != "not_equal" && op != "in" && op != "not_in" {
				continue
			}
			if field == "currency" && n.ID != "currency" {
				n.ID = field
				n.Value = json.RawMessage(`"USD"`)
			}
			pred, err := compileGrule(n)
			if err != nil {
				t.Fatal(err)
			}
			builtin, err := compileBuiltin(n)
			if err != nil {
				t.Fatal(err)
			}
			var wg sync.WaitGroup
			for i := 0; i < 6; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					f := Facts{Order: Order{Currency: Optional[string]{[]string{"CNY", "USD"}[i%2], true}, AmountMinor: known(int64(41 + i%3))}}
					want, _, _ := builtin(context.Background(), f)
					got, _, err := pred(context.Background(), f)
					if err != nil || got != want {
						t.Errorf("%s %s expected %s, got %s %v", field, op, want, got, err)
					}
				}()
			}
			wg.Wait()
		}
	}
}
