package application

import (
	"context"
	"testing"

	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/routing/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/routing/dto"
	"github.com/lihongsheng/pay-gateway/plugin/routing/infrastructure/persistence"
	"github.com/lihongsheng/pay-gateway/plugin/routing/repo/model"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"github.com/stretchr/testify/require"
)

type unavailableAccounts struct{}

func (unavailableAccounts) Available(context.Context, string, string, int64) ([]dto.AvailableAccount, error) {
	return nil, context.Canceled
}

type cancelAfterLoad struct {
	active
	cancel context.CancelFunc
}

func (s cancelAfterLoad) Active(ctx context.Context, merchant, app string) ([]*entity.Rule, error) {
	rows, err := s.active.Active(ctx, merchant, app)
	s.cancel()
	return rows, err
}

// 相同规则编号下的内容发生变化时，不能继续使用上一次编译出的可用策略。
func TestRouterRejectsCorruptOrCanceledPolicy(t *testing.T) {
	row := &entity.Rule{MchNo: "m", AppNo: "a", RuleNo: "R1", Engine: "expr", EngineVersion: "v1", SchemaVersion: 1,
		ThenJSON: `{"mode":"SPECIFY_ACCOUNT","accounts":["one"]}`,
		RuleJSON: `{"condition":"AND","rules":[{"id":"currency","operator":"equal","value":"CNY"}]}`}
	source := active{row}
	router := Router{Source: source}
	q := rules.RouteRequest{Merchant: "m", App: "a", Candidates: []rules.Candidate{{Number: "one"}}}
	q.Order.Currency = rules.Text("CNY")
	d, err := router.Decide(t.Context(), q)
	require.NoError(t, err)
	require.Equal(t, rules.Hit, d.Status)
	valid := row.RuleJSON
	row.RuleJSON = "{"
	d, err = router.Decide(t.Context(), q)
	require.Error(t, err)
	require.Equal(t, rules.Failed, d.Status)
	require.Empty(t, d.Accounts)
	row.RuleJSON = valid
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	router.Source = cancelAfterLoad{active: source, cancel: cancel}
	d, err = router.Decide(ctx, q)
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, rules.Failed, d.Status)
	require.Nil(t, d.Action)
	require.Empty(t, d.Accounts)
}

// 指定账号时必须验证可用性。损坏的动作配置既不能激活，也不能被列表静默忽略。
func TestRuleReadAndWriteFailures(t *testing.T) {
	ctx := t.Context()
	db := testkit.SQLite(t, &model.PayRoutingRule{})
	r := persistence.NewRoutingRuleRepo(db)
	svc := NewRoutingRuleService(unavailableAccounts{}, r)
	req := &dto.RoutingRuleCreateRequest{
		AppNo: "app", MchNo: "m", RuleName: "currency",
		Rules: map[string]any{"condition": "AND", "rules": []any{map[string]any{"id": "currency", "operator": "equal", "value": "USD"}}},
		Then:  entity.ThenAction{Mode: entity.ModeAccount, Accounts: []string{"acct"}},
	}
	_, err := svc.Create(ctx, req)
	require.ErrorIs(t, err, context.Canceled)
	req.Then = entity.ThenAction{Mode: entity.ModeMethod, PaymentMethods: []string{"Wechat"}}
	_, err = svc.Create(ctx, req)
	require.NoError(t, err)
	query := &dto.RoutingRuleQueryRequest{RuleName: "curr", RuleStatus: "inactive", OrderBy: "ruleName", OrderDir: "desc"}
	page, err := svc.Page(ctx, query)
	require.NoError(t, err)
	require.Len(t, page.Rows, 1)
	id := page.Rows[0].ID
	req.ID = id
	req.Engine = ""
	_, err = svc.Update(ctx, req)
	require.ErrorContains(t, err, "引擎")
	bad := &dto.RoutingRuleStatusRequest{ID: 99, RuleStatus: "active"}
	require.Error(t, svc.ToggleStatus(ctx, bad, "m"))
	_, err = svc.GetByID(ctx, 99, "m")
	require.Error(t, err)
	_, err = svc.ListAvailableAccounts(ctx, 99, "m", "app")
	require.Error(t, err)
	require.NoError(t, db.Model(&model.PayRoutingRule{}).Where("id=?", id).Update("then_action", "{").Error)
	require.Error(t, svc.ToggleStatus(ctx, &dto.RoutingRuleStatusRequest{ID: id, RuleStatus: "active"}, "m"))
	_, err = svc.Page(ctx, query)
	require.Error(t, err)
	require.NoError(t, db.Migrator().DropTable(&model.PayRoutingRule{}))
	_, err = svc.Page(ctx, query)
	require.Error(t, err)
	_, err = r.Summary(ctx, query)
	require.Error(t, err)
	_, err = svc.Create(ctx, req)
	require.Error(t, err)
}
