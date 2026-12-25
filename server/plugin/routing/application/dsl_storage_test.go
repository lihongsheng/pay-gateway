package application_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin/routing/application"
	"github.com/lihongsheng/pay-gateway/plugin/routing/dto"
	"github.com/lihongsheng/pay-gateway/plugin/routing/enum"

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
	req := &dto.RoutingRuleCreateRequest{MchNo: "m", AppNo: "a", RuleName: "currency", Engine: "builtin", RuleAttribute: "multi_merchant", Rules: map[string]any{"condition": "AND", "rules": []any{map[string]any{"id": "currency", "operator": "in", "value": []string{"USD"}}}}}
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
	if !json.Valid([]byte(row.RuleDSL)) || !strings.Contains(row.RuleDSL, "currency") || !strings.Contains(row.RuleJSON, "USD") {
		t.Fatalf("bad stored rule %+v", row)
	}
	if err = db.Model(&row).Updates(map[string]any{"engine": "grule", "rule_dsl": "retired"}).Error; err != nil {
		t.Fatal(err)
	}
	migrated, err := repo.GetByID(ctx, row.ID)
	if err != nil || migrated.Engine != "expr" || migrated.RuleDSL != "" || migrated.RuleJSON != row.RuleJSON {
		t.Fatal(migrated, err)
	}
	req.Ranking = enum.Ranking{ChannelMode: "SPECIFY_CHANNEL", Channels: []string{"Fuiou"}, BaseWeights: map[string]int64{"Fuiou": 20}}
	req.ID = row.ID
	req.Engine = "expr"
	if _, err = svc.Update(ctx, req); err != nil {
		t.Fatal(err)
	}
	detail, err := svc.GetByID(ctx, row.ID, "m")
	if err != nil || detail.Ranking.BaseWeights["Fuiou"] != 20 || detail.Ranking.ChannelMode != "SPECIFY_CHANNEL" {
		t.Fatal(detail, err)
	}
	next, err := repo.GetByID(ctx, row.ID)
	if err != nil || next.Engine != "expr" || next.RuleJSON != row.RuleJSON || !strings.HasPrefix(next.RuleDSL, "Fns.In(") {
		t.Fatalf("bad update %+v: %v", next, err)
	}
}
