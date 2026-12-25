package application

import (
	"context"
	"testing"

	"github.com/lihongsheng/pay-gateway/shared/rules"
)

func TestRiskPrecedence(t *testing.T) {
	var programs []*riskProgram
	for _, action := range []string{"review", "deny", "review"} {
		raw := `{"schemaVersion":1,"scene":"risk","engine":"expr","engineVersion":"v1","rules":{"condition":"AND","rules":[{"id":"risk.failed_10m","operator":"greater_or_equal","value":5}]},"action":{"type":"` + action + `","reason":"HIGH_FAILURE_COUNT"}}`
		p, err := rules.Engines().Compile(action, []byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		programs = append(programs, &riskProgram{Program: p, action: rules.Action{Type: action}})
	}
	got, err := riskDecision(context.Background(), programs, rules.InputCtx{})
	if err != nil || got.Status != rules.Unknown || got.Action != nil {
		t.Fatal(got, err)
	}
	got, err = riskDecision(context.Background(), programs, rules.InputCtx{"risk.failed_10m": {Type: rules.IntegerValue, Value: int64(5)}})
	if err != nil || got.Status != rules.Hit || got.Action.Type != "deny" || len(got.Results) != 3 {
		t.Fatal(got, err)
	}
}
