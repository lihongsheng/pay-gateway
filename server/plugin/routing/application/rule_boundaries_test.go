package application

import (
	"context"
	"math"
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin/routing/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/routing/dto"
	"github.com/lihongsheng/pay-gateway/plugin/routing/enum"
	"github.com/lihongsheng/pay-gateway/plugin/routing/repo"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"github.com/stretchr/testify/require"
)

// 仓储只在指定步骤失败，记录服务是否在校验失败后仍尝试写入。
type ruleFaultStore struct {
	repo.RoutingRuleRepo
	failNumber bool
	writes     int
}

func (s *ruleFaultStore) Page(context.Context, *dto.RoutingRuleQueryRequest) ([]*entity.Rule, int64, error) {
	return nil, 0, nil
}

func (s *ruleFaultStore) Summary(context.Context, *dto.RoutingRuleQueryRequest) (*dto.RoutingRuleSummary, error) {
	return nil, context.DeadlineExceeded
}

func (s *ruleFaultStore) NextRuleNo(context.Context) (string, error) {
	if s.failNumber {
		return "", context.Canceled
	}
	return "R1", nil
}

func (s *ruleFaultStore) GetByID(_ context.Context, id int64) (*entity.Rule, error) {
	if id != 1 {
		return nil, context.Canceled
	}
	return &entity.Rule{ID: 1, RuleNo: "R1", MchNo: "m", AppNo: "a", RuleStatus: enum.RuleStatusInactive, Engine: "builtin", EngineVersion: "v1", SchemaVersion: 1,
		RuleJSON: `{"condition":"AND","rules":[{"id":"currency","operator":"equal","value":"USD"}]}`,
		ThenJSON: `{"mode":"SPECIFY_ACCOUNT","accounts":["removed"]}`}, nil
}

func (s *ruleFaultStore) Create(context.Context, *entity.Rule) error {
	s.writes++
	return context.DeadlineExceeded
}

func (s *ruleFaultStore) Update(context.Context, *entity.Rule) error {
	s.writes++
	return context.DeadlineExceeded
}

func validRuleRequest() *dto.RoutingRuleCreateRequest {
	return &dto.RoutingRuleCreateRequest{MchNo: "m", AppNo: "a", RuleName: "currency", Engine: "builtin",
		Rules: map[string]any{"condition": "AND", "rules": []any{map[string]any{"id": "currency", "operator": "equal", "value": "USD"}}},
		Then:  entity.ThenAction{Mode: entity.ModeAuto}}
}

// 校验失败不能分配编号或修改规则。激活时需要重新检查原先选中的账户现在是否可用。
func TestRuleMetadataAndAccountScope(t *testing.T) {
	ctx := t.Context()
	svc := NewRoutingRuleService(nil, nil)
	for _, tc := range []struct {
		want   string
		change func(*dto.RoutingRuleCreateRequest)
	}{
		{"商户", func(r *dto.RoutingRuleCreateRequest) { r.MchNo = "" }},
		{"应用", func(r *dto.RoutingRuleCreateRequest) { r.AppNo = "" }},
		{"规则名称", func(r *dto.RoutingRuleCreateRequest) { r.RuleName = "" }},
		{"规则条件", func(r *dto.RoutingRuleCreateRequest) { r.Rules = nil }},
		{"收单账号不可用", func(r *dto.RoutingRuleCreateRequest) {
			r.Then = entity.ThenAction{Mode: entity.ModeAccount, Accounts: []string{"one"}}
		}},
		{"无效支付渠道", func(r *dto.RoutingRuleCreateRequest) {
			r.Then = entity.ThenAction{Mode: entity.ModeChannel, Channels: []string{"unknown"}}
		}},
		{"基础权重包含无效", func(r *dto.RoutingRuleCreateRequest) { r.Then.BaseWeights = map[string]int64{"unknown": 100} }},
		{"unsupported", func(r *dto.RoutingRuleCreateRequest) { r.Rules["invalid"] = math.Inf(1) }},
	} {
		t.Run(tc.want, func(t *testing.T) {
			r := validRuleRequest()
			tc.change(r)
			msg, err := svc.Create(ctx, r)
			require.ErrorContains(t, err, tc.want)
			require.Empty(t, msg)
		})
	}
	reader := &readerStub{}
	store := &ruleFaultStore{}
	svc = NewRoutingRuleService(reader, store)
	got, err := svc.ListAvailableAccounts(ctx, 1, "m", "")
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, "allowed", got[0].AccountNo)
	require.ErrorContains(t, svc.ToggleStatus(ctx, &dto.RoutingRuleStatusRequest{ID: 1, RuleStatus: "active"}, "m"), "账号不可用")
	require.Equal(t, 2, reader.calls)
	require.Zero(t, store.writes)
}

// 列表摘要、编号生成及实际写入独立失败时，服务均不能返回成功。
func TestRuleWriteAndSummaryErrors(t *testing.T) {
	ctx := t.Context()
	store := &ruleFaultStore{failNumber: true}
	svc := NewRoutingRuleService(nil, store)
	page, err := svc.Page(ctx, &dto.RoutingRuleQueryRequest{})
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Nil(t, page)
	r := validRuleRequest()
	_, err = svc.Create(ctx, r)
	require.ErrorIs(t, err, context.Canceled)
	_, err = svc.Update(ctx, r)
	require.ErrorContains(t, err, "规则ID")
	r.ID = 2
	_, err = svc.Update(ctx, r)
	require.ErrorContains(t, err, "规则不存在")
	require.Zero(t, store.writes)
	store.failNumber = false
	r.ID = 0
	msg, err := svc.Create(ctx, r)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Empty(t, msg)
	r.ID = 1
	msg, err = svc.Update(ctx, r)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Empty(t, msg)
	require.Equal(t, 2, store.writes)
}

// 缺少范围或候选集、请求取消、公式除零都不能触发兜底选路。
func TestDecisionInputAndScoreErrors(t *testing.T) {
	ctx := t.Context()
	candidates := []rules.Candidate{{Number: "one", Channel: "Wechat"}}
	router := Router{}
	for _, q := range []rules.RouteRequest{
		{App: "a", Candidates: candidates}, {Merchant: "m", Candidates: candidates}, {Merchant: "m", App: "a"},
	} {
		d, err := router.Decide(ctx, q)
		require.ErrorContains(t, err, "缺少路由范围")
		require.Equal(t, rules.Failed, d.Status)
		require.Empty(t, d.Accounts)
	}
	q := rules.RouteRequest{Merchant: "m", App: "a", Candidates: candidates, Order: rules.Order{Currency: rules.Text("USD")}}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	d, err := router.Decide(canceled, q)
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, rules.Failed, d.Status)
	for _, engine := range []string{"builtin", "expr"} {
		row, err := (&ruleFaultStore{}).GetByID(ctx, 1)
		require.NoError(t, err)
		row.Engine = engine
		row.ThenJSON = `{"mode":"AUTO_ASSIGN","enable_dynamic_score":true,"score_expr":"base_weight / total_requests"}`
		router.Source = active{row}
		d, err := router.Decide(ctx, q)
		require.ErrorContains(t, err, "评分结果无效")
		require.Equal(t, rules.Failed, d.Status)
		require.Empty(t, d.Accounts)
		require.Nil(t, d.Action)
	}
}

// 极小的正权重乘以接近 1 的抽样值可能舍入为总权重。此时应选最后一个有正权重的渠道。
func TestWeightedSelectionRoundingBoundary(t *testing.T) {
	cfg := entity.ThenAction{Mode: entity.ModeAuto, EnableDynamicScore: true, Dispatch: entity.DispatchWeighted}
	order := []string{"zero", "tiny"}
	channels := map[string]string{"zero": "Wechat", "tiny": "Fuiou"}
	scores := map[string]float64{"zero": 0, "tiny": math.SmallestNonzeroFloat64}
	require.Equal(t, 1, pickChannel(order, channels, scores, cfg, math.Nextafter(1, 0)))
}
