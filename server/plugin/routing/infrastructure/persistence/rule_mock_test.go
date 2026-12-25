package persistence_test

import (
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/routing/application"
	"github.com/lihongsheng/pay-gateway/plugin/routing/enum"
	"github.com/lihongsheng/pay-gateway/plugin/routing/infrastructure/persistence"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"github.com/stretchr/testify/require"
)

func TestActiveRoutesFromMySQL(t *testing.T) {
	db, sql := testkit.MySQL(t)
	router := application.Router{Source: persistence.NewRoutingRuleRepo(db)}
	q := rules.RouteRequest{Merchant: "m", App: "a", Order: rules.Order{Currency: rules.Text("CNY")}, Candidates: []rules.Candidate{{Number: "one"}, {Number: "two"}}}
	const query = "SELECT .* FROM .pay_routing_rule. WHERE mch_no = .* AND app_no = .* AND deleted_at IS NULL AND rule_status = .* AND engine <> .* ORDER BY priority DESC,rule_no ASC"
	const tree = `{"condition":"AND","rules":[{"id":"currency","operator":"equal","value":"CNY"}]}`
	rows := sqlmock.NewRows([]string{"rule_no", "mch_no", "app_no", "rule_attribute", "rule_attribute_value", "engine", "engine_version", "schema_version", "rule_json", "rule_dsl"}).
		AddRow("first", "m", "a", "single_merchant", `{"account":["two"]}`, "grule", "v1", 1, tree, "retired").
		AddRow("second", "m", "a", "single_merchant", `{"account":["one"]}`, "builtin", "v1", 1, tree, "")
	sql.ExpectQuery(query).WithArgs("m", "a", enum.RuleStatusActive, "legacy").WillReturnRows(rows)
	decision, err := router.Decide(t.Context(), q)
	require.NoError(t, err)
	require.Equal(t, rules.Hit, decision.Status)
	require.Equal(t, []string{"two"}, decision.Accounts)
	require.Len(t, decision.Results, 2)
	for _, r := range decision.Results {
		require.Equal(t, "expr", r.Engine)
		require.Equal(t, "first", r.RuleNo)
	}

	unavailable := errors.New("storage unavailable")
	sql.ExpectQuery(query).WithArgs("m", "a", enum.RuleStatusActive, "legacy").WillReturnError(unavailable)
	decision, err = router.Decide(t.Context(), q)
	require.ErrorIs(t, err, unavailable)
	require.Equal(t, rules.Failed, decision.Status)
	require.Empty(t, decision.Accounts)
}
