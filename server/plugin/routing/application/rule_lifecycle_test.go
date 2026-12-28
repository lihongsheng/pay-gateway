package application_test

import (
	"testing"

	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/routing/application"
	"github.com/lihongsheng/pay-gateway/plugin/routing/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/routing/dto"
	"github.com/lihongsheng/pay-gateway/plugin/routing/infrastructure/persistence"
	"github.com/lihongsheng/pay-gateway/plugin/routing/repo/model"
	"github.com/stretchr/testify/require"
)

func TestScopedRuleLifecycle(t *testing.T) {
	ctx := t.Context()
	store := persistence.NewRoutingRuleRepo(testkit.SQLite(t, &model.PayRoutingRule{}))
	svc := application.NewRoutingRuleService(nil, store)
	req := &dto.RoutingRuleCreateRequest{
		MchNo:    "m",
		AppNo:    "a",
		RuleName: "USD",
		Engine:   "builtin",
		Then:     entity.ThenAction{Mode: entity.ModeMethod, PaymentMethods: []string{"Wechat"}},
		Rules:    map[string]any{"condition": "AND", "rules": []any{map[string]any{"id": "currency", "operator": "equal", "value": "USD"}}},
	}
	_, err := svc.Create(ctx, req)
	require.NoError(t, err)
	query := &dto.RoutingRuleQueryRequest{MchNo: "m", AppNo: "a"}
	page, err := svc.Page(ctx, query)
	require.NoError(t, err)
	require.Len(t, page.Rows, 1)
	require.EqualValues(t, 1, page.Summary.Inactive)
	id := page.Rows[0].ID
	_, err = svc.GetByID(ctx, id, "other")
	require.Error(t, err)
	toggle := &dto.RoutingRuleStatusRequest{ID: id, RuleStatus: "active"}
	require.Error(t, svc.ToggleStatus(ctx, toggle, "other"))
	require.NoError(t, svc.ToggleStatus(ctx, toggle, "m"))
	require.NoError(t, svc.ToggleStatus(ctx, toggle, "m"))
	req.ID = id
	_, err = svc.Update(ctx, req)
	require.ErrorContains(t, err, "激活")
	page, err = svc.Page(ctx, query)
	require.NoError(t, err)
	require.EqualValues(t, 1, page.Summary.Active)
	require.Zero(t, page.Summary.Inactive)
	other, err := svc.Page(ctx, &dto.RoutingRuleQueryRequest{MchNo: "other", AppNo: "a"})
	require.NoError(t, err)
	require.Empty(t, other.Rows)
	require.Zero(t, other.Summary.Total)
}
