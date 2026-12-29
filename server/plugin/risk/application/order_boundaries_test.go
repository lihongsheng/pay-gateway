package application_test

import (
	"strings"
	"testing"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/risk/domain/entity"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"github.com/stretchr/testify/require"
)

// 逐个破坏订单事实，验证请求在查询历史交易、生成复核案件之前就会被拒绝。
func TestRiskOrderValidationBoundaries(t *testing.T) {
	svc, source, q := setup(t)
	add(t, svc, definition)
	for _, tc := range []struct {
		name   string
		change func(*rules.RiskRequest)
	}{
		{"merchant", func(v *rules.RiskRequest) { v.Merchant = "" }},
		{"application", func(v *rules.RiskRequest) { v.App = "" }},
		{"order", func(v *rules.RiskRequest) { v.OrderNo = "" }},
		{"negative amount", func(v *rules.RiskRequest) { v.AmountMinor = -1 }},
		{"timestamp", func(v *rules.RiskRequest) { v.At = time.Time{} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := q
			tc.change(&v)
			d, err := svc.Check(t.Context(), v)
			require.ErrorContains(t, err, "无效订单")
			require.Equal(t, rules.Failed, d.Status)
			require.Nil(t, d.Action)
		})
	}
	require.Zero(t, source.calls)
	_, count, err := svc.Store.Cases(t.Context(), "", 1)
	require.NoError(t, err)
	require.Zero(t, count)
}

// 名称长度按字符计算。恰好 120 个汉字可保存，超限或缺少归属的策略不能写入。
func TestRiskPolicyMetadataBoundaries(t *testing.T) {
	svc, _, q := setup(t)
	p := entity.Policy{Name: strings.Repeat("审", 120), App: q.App, Merchant: q.Merchant, Definition: []byte(definition)}
	require.NoError(t, svc.Save(t.Context(), p))
	for _, mutate := range []func(*entity.Policy){
		func(v *entity.Policy) { v.Name += "核" },
		func(v *entity.Policy) { v.Name = "  " },
		func(v *entity.Policy) { v.App = "" },
		func(v *entity.Policy) { v.Merchant = "" },
		func(v *entity.Policy) { v.Definition = []byte(strings.Replace(definition, "threshold", "  ", 1)) },
	} {
		v := p
		mutate(&v)
		require.Error(t, svc.Save(t.Context(), v))
	}
	rows, err := svc.Store.List(t.Context(), "", "")
	require.NoError(t, err)
	require.Len(t, rows, 1)
}

// 审核被拒绝后，即使近期失败次数下降，重复请求也不能绕过原来的拒绝决定。
func TestManualRejectionIsFinal(t *testing.T) {
	svc, source, q := setup(t)
	ctx := t.Context()
	add(t, svc, definition)
	d, err := svc.Check(ctx, q)
	require.NoError(t, err)
	require.Equal(t, "review", d.Action.Type)
	rows, _, err := svc.Store.Cases(ctx, q.OrderNo, 1)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.NoError(t, svc.Store.Review(ctx, rows[0].ID, 42, "rejected"))
	source.count = 0
	d, err = svc.Check(ctx, q)
	require.NoError(t, err)
	require.Equal(t, "deny", d.Action.Type)
	require.Equal(t, 1, source.calls)
}
