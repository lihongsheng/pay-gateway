package application_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin/routing/application"
	"github.com/lihongsheng/pay-gateway/plugin/routing/dto"
	"github.com/lihongsheng/pay-gateway/plugin/routing/infrastructure/persistence"
	"github.com/lihongsheng/pay-gateway/plugin/routing/infrastructure/persistence/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestSwitchEngineKeepsEditorJSON(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&model.PayRoutingRule{}); err != nil {
		t.Fatal(err)
	}
	repo := persistence.NewRoutingRuleRepo(db)
	svc := application.NewRoutingRuleService(nil, repo)
	ctx := context.Background()
	req := &dto.RoutingRuleCreateRequest{MchNo: "m", AppNo: "a", RuleName: "currency", Engine: "grule", RuleAttribute: "multi_merchant", Rules: map[string]any{"condition": "AND", "rules": []any{map[string]any{"id": "currency", "operator": "in", "value": []string{"USD"}}}}}
	if _, err = svc.Create(ctx, req); err != nil {
		t.Fatal(err)
	}
	// SQLite only auto-generates INTEGER PRIMARY KEY, while MySQL uses BIGINT here.
	if err = db.Exec("UPDATE pay_routing_rule SET id = rowid WHERE id IS NULL").Error; err != nil {
		t.Fatal(err)
	}
	var row model.PayRoutingRule
	if err = db.First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if !json.Valid([]byte(row.RuleDSL)) || !strings.Contains(row.RuleDSL, "Fns.In") || !strings.Contains(row.RuleJSON, "USD") {
		t.Fatalf("bad stored rule %+v", row)
	}
	req.ID = row.ID
	req.Engine = "expr"
	if _, err = svc.Update(ctx, req); err != nil {
		t.Fatal(err)
	}
	next, err := repo.GetByID(ctx, row.ID)
	if err != nil || next.Engine != "expr" || next.RuleJSON != row.RuleJSON || !strings.HasPrefix(next.RuleDSL, "Fns.In(") {
		t.Fatalf("bad update %+v: %v", next, err)
	}
}
