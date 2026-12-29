package persistence

import (
	"context"
	"testing"

	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/payment/contract"
	"github.com/lihongsheng/pay-gateway/plugin/routing/repo/model"
	"github.com/stretchr/testify/require"
)

type accountList []contract.Account

func (a accountList) Enabled(context.Context, string, string) ([]contract.Account, error) {
	return a, nil
}

// 编辑时保留当前规则的账号，仅排除同一商户和应用下其他规则已占用的账号。
func TestAvailabilityOnlyExcludesOtherRulesInScope(t *testing.T) {
	db := testkit.SQLite(t, &model.PayRoutingRule{})
	a := Accounts{DB: db, Directory: accountList{{Number: "self"}, {Number: "taken"}, {Number: "free"}}}
	for i, row := range []struct{ m, acct string }{{"m", "self"}, {"m", "taken"}, {"other", "free"}} {
		require.NoError(t, db.Create(&model.PayRoutingRule{
			ID: int64(i + 1), RuleNo: row.acct, MchNo: row.m, AppNo: "a",
			ThenJSON: `{"mode":"SPECIFY_ACCOUNT","accounts":["` + row.acct + `"]}`,
		}).Error)
	}
	got, err := a.Available(t.Context(), "m", "a", 1)
	require.NoError(t, err)
	require.Len(t, got, 2)
	require.Equal(t, "self", got[0].AccountNo)
	require.Equal(t, "free", got[1].AccountNo)
	require.NoError(t, db.Migrator().DropTable(&model.PayRoutingRule{}))
	_, err = a.Available(t.Context(), "m", "a", 1)
	require.Error(t, err)
	_, err = NewRoutingRuleRepo(db).NextRuleNo(t.Context())
	require.Error(t, err)
}
