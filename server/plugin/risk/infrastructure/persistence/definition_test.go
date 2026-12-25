package persistence

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/lihongsheng/pay-gateway/shared/rules"
)

func TestStoredRiskRuleRecompiled(t *testing.T) {
	raw := json.RawMessage(`{"schemaVersion":1,"scene":"risk","engine":"grule","engineVersion":"v1","rules":{"condition":"AND","rules":[{"id":"risk.failed_10m","operator":"greater_or_equal","value":5}]},"action":{"type":"deny","reason":"HIGH_FAILURE_COUNT"}}`)
	migrated, err := policyDefinition(raw)
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.Engines().Compile("R", migrated)
	if err != nil {
		t.Fatal(err)
	}
	input := rules.InputCtx{}
	input.Int("risk.failed_10m", 5)
	result, err := program.Evaluate(context.Background(), input)
	var def rules.Definition
	if err != nil || result.Engine != "expr" || result.Status != rules.Hit || json.Unmarshal(migrated, &def) != nil || def.Action.Type != "deny" {
		t.Fatal(result, err)
	}
	if _, err := rules.Engines().Compile("R", raw); err == nil {
		t.Fatal("retired engine accepted")
	}
}
