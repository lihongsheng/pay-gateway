package persistence

import (
	"testing"

	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/risk/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/risk/repo/model"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"github.com/stretchr/testify/require"
)

// 损坏的规则或决策应返回错误，其他商户也不能通过历史记录 ID 改写原案件。
func TestRiskStoreCorruptRecordsAndIsolation(t *testing.T) {
	ctx := t.Context()
	db := testkit.SQLite(t, &model.Case{}, &model.Policy{})
	s := Store{DB: db}
	require.NoError(t, db.Create(&model.Policy{Merchant: "m", App: "a", Enabled: true, Definition: "{"}).Error)
	_, err := s.List(ctx, "m", "a")
	require.Error(t, err)
	require.NoError(t, db.Create(&model.Case{ID: 5, Merchant: "m", App: "a", OrderNo: "o", Status: "pending", Decision: "{"}).Error)
	_, err = s.Lookup(ctx, rules.RiskRequest{Merchant: "m", App: "a", OrderNo: "o"})
	require.Error(t, err)
	_, _, err = s.Cases(ctx, "", 1)
	require.Error(t, err)
	_, err = s.Record(ctx, entity.Case{PreviousID: 5, Merchant: "other", App: "a", OrderNo: "o"})
	require.Error(t, err)
	var original model.Case
	require.NoError(t, db.First(&original, 5).Error)
	require.Equal(t, "pending", original.Status)
	require.NoError(t, db.Migrator().DropTable(&model.Policy{}, &model.Case{}))
	_, err = s.List(ctx, "", "")
	require.Error(t, err)
	_, _, err = s.Cases(ctx, "", 1)
	require.Error(t, err)
}
