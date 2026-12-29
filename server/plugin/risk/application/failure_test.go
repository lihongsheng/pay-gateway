package application_test

import (
	"context"
	"strings"
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin/risk/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/risk/repo"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"github.com/stretchr/testify/require"
)

// 每次只替换一个故障点，其余操作仍走原仓储，便于定位错误在哪一步被处理。
type failingStore struct {
	repo.Store
	stage  string
	cancel context.CancelFunc
}

func (s failingStore) Lookup(ctx context.Context, q rules.RiskRequest) (*entity.Case, error) {
	if s.stage == "lookup" {
		return nil, context.Canceled
	}
	return s.Store.Lookup(ctx, q)
}

func (s failingStore) List(ctx context.Context, m, a string) ([]entity.Policy, error) {
	if s.stage == "list" {
		return nil, context.Canceled
	}
	rows, err := s.Store.List(ctx, m, a)
	if err == nil && len(rows) > 0 {
		switch s.stage {
		case "scope":
			rows[0].Merchant = "other"
		case "disabled":
			rows[0].Enabled = false
		case "invalid":
			rows[0].Definition = []byte("{")
		case "cancel":
			// 仓储读取已经完成，此时取消请求可以单独验证规则执行阶段的错误处理。
			s.cancel()
		}
	}
	return rows, err
}

func (s failingStore) Record(ctx context.Context, c entity.Case) (*entity.Case, error) {
	switch s.stage {
	case "persist":
		return nil, context.Canceled
	case "conflict":
		return nil, nil
	case "stale approval":
		c.Status = "approved"
		c.Decision.Results = nil
		return &c, nil
	}
	return s.Store.Record(ctx, c)
}

// 读取、校验或保存风控决策失败时必须停止支付，不能沿用缺少依据的放行结果。
func TestRiskStorageFailuresDoNotAuthorizePayment(t *testing.T) {
	svc, _, q := setup(t)
	add(t, svc, definition)
	store := svc.Store
	for _, stage := range []string{"lookup", "list", "scope", "disabled", "invalid", "persist", "conflict", "stale approval"} {
		t.Run(stage, func(t *testing.T) {
			svc.Store = failingStore{Store: store, stage: stage}
			d, err := svc.Check(t.Context(), q)
			require.Error(t, err)
			require.Equal(t, rules.Failed, d.Status)
			require.Equal(t, "risk_check_failed", d.ErrorCode)
			require.Nil(t, d.Action)
		})
	}
}

// 规则执行期间请求被取消，必须丢弃动作并保留引擎的错误码，避免触发人工复核或放行。
func TestRiskEvaluationCanceledAfterLoad(t *testing.T) {
	svc, _, q := setup(t)
	add(t, svc, definition)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	svc.Store = failingStore{Store: svc.Store, stage: "cancel", cancel: cancel}
	d, err := svc.Check(ctx, q)
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, rules.Failed, d.Status)
	require.Equal(t, "cancelled", d.ErrorCode)
	require.Nil(t, d.Action)
}

type unavailableDirectory struct{ rules.RiskData }

func (unavailableDirectory) Applications(context.Context) ([]rules.Application, error) {
	return nil, context.DeadlineExceeded
}

// 启用策略时重新校验持久化的定义，防止损坏或无法读取的策略进入运行状态。
func TestRiskPolicyActivationRevalidatesDefinition(t *testing.T) {
	svc, _, _ := setup(t)
	ctx := t.Context()
	p := entity.Policy{Name: "rule", Merchant: "m", App: "a", Definition: []byte(definition)}
	require.NoError(t, svc.Save(ctx, p))
	rows, err := svc.Store.List(ctx, "", "")
	require.NoError(t, err)
	require.Len(t, rows, 1)
	store := svc.Store
	for _, stage := range []string{"invalid", "list"} {
		svc.Store = failingStore{Store: store, stage: stage}
		require.Error(t, svc.Toggle(ctx, rows[0].ID, rows[0].Version, true))
	}
	rows, err = store.List(ctx, "", "")
	require.NoError(t, err)
	require.False(t, rows[0].Enabled)
	svc.Data = unavailableDirectory{}
	require.ErrorIs(t, svc.Save(ctx, p), context.DeadlineExceeded)
}

// 校验规则名称、应用范围和引擎定义，并拒绝基于过期版本的启停操作。
func TestPolicyValidationBeforeSave(t *testing.T) {
	svc, _, q := setup(t)
	ctx := t.Context()
	p := entity.Policy{Merchant: q.Merchant, App: q.App, Definition: []byte(definition)}
	require.ErrorContains(t, svc.Save(ctx, p), "规则名称")
	p.Name = "rule"
	p.App = "other"
	require.ErrorContains(t, svc.Save(ctx, p), "不匹配")
	p.Definition = []byte("{}")
	require.ErrorContains(t, svc.Save(ctx, p), "检查引擎")
	p.Definition = []byte(strings.Replace(definition, "expr", "unknown", 1))
	require.ErrorContains(t, svc.Save(ctx, p), "检查引擎")
	require.ErrorContains(t, svc.Toggle(ctx, 42, 1, true), "已变更")
	q.AmountMinor = 0
	d, err := svc.Check(ctx, q)
	require.Error(t, err)
	require.Equal(t, rules.Failed, d.Status)
}
