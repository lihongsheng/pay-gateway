package application_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin/routing/application"
	"github.com/lihongsheng/pay-gateway/plugin/routing/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/routing/dto"
	"github.com/lihongsheng/pay-gateway/plugin/routing/infrastructure/persistence"
	"github.com/lihongsheng/pay-gateway/plugin/routing/repo/model"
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
	req := &dto.RoutingRuleCreateRequest{MchNo: "m", AppNo: "a", RuleName: "currency", Engine: "builtin", Then: entity.ThenAction{Mode: entity.ModeMethod, PaymentMethods: []string{"Wechat"}}, Rules: map[string]any{"condition": "AND", "rules": []any{map[string]any{"id": "currency", "operator": "in", "value": []string{"USD"}}}}}
	if _, err = svc.Create(ctx, req); err != nil {
		t.Fatal(err)
	}
	if !db.Migrator().HasIndex(&model.PayRoutingRule{}, "idx_route_active") {
		t.Fatal("missing route selection index")
	}
	var row model.PayRoutingRule
	if err = db.First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if !json.Valid([]byte(row.RuleDSL)) || !strings.Contains(row.RuleDSL, "currency") || !strings.Contains(row.RuleJSON, "USD") {
		t.Fatalf("bad stored rule %+v", row)
	}
	if row.ID == 0 || !strings.Contains(row.ThenJSON, "Wechat") {
		t.Fatal("missing saved action", row)
	}
	req.Then = entity.ThenAction{Mode: entity.ModeChannel, Channels: []string{"Fuiou"}, BaseWeights: map[string]int64{"Fuiou": 20}}
	req.ID = row.ID
	req.Engine = "expr"
	if _, err = svc.Update(ctx, req); err != nil {
		t.Fatal(err)
	}
	detail, err := svc.GetByID(ctx, row.ID, "m")
	if err != nil || detail.Then.BaseWeights["Fuiou"] != 20 || detail.Then.Mode != entity.ModeChannel {
		t.Fatal(detail, err)
	}
	next, err := repo.GetByID(ctx, row.ID)
	if err != nil || next.Engine != "expr" || next.RuleJSON != row.RuleJSON || !strings.HasPrefix(next.RuleDSL, "Fns.In(") {
		t.Fatalf("bad update %+v: %v", next, err)
	}
}
