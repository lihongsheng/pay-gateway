package entity

import (
	"testing"

	"github.com/lihongsheng/pay-gateway/shared/rules"
	"github.com/stretchr/testify/require"
)

func TestCaseReuseRequiresSameOrderAndPolicyVersions(t *testing.T) {
	q := rules.RiskRequest{Merchant: "m", App: "a", OrderNo: "o", AmountMinor: 5, Currency: "CNY", Country: "CN", Device: "mobile"}
	c := Case{
		Merchant:    q.Merchant,
		App:         q.App,
		OrderNo:     q.OrderNo,
		AmountMinor: q.AmountMinor,
		Currency:    q.Currency,
		Country:     q.Country,
		Device:      q.Device,
	}
	require.True(t, c.SameOrder(q))
	for _, change := range []func(*rules.RiskRequest){
		func(v *rules.RiskRequest) { v.Merchant = "other" },
		func(v *rules.RiskRequest) { v.App = "other" },
		func(v *rules.RiskRequest) { v.OrderNo = "other" },
		func(v *rules.RiskRequest) { v.AmountMinor++ },
		func(v *rules.RiskRequest) { v.Currency = "USD" },
		func(v *rules.RiskRequest) { v.Country = "US" },
		func(v *rules.RiskRequest) { v.Device = "desktop" },
	} {
		different := q
		change(&different)
		require.False(t, c.SameOrder(different))
	}
	c.Decision.Results = []rules.Result{{RuleNo: "r1-v1", Status: rules.Hit}, {RuleNo: "r2-v1", Status: rules.Miss}}
	require.True(t, c.Covers(c.Decision))
	for _, no := range []string{"r1-v2", "r2-v1"} {
		require.False(t, c.Covers(rules.Decision{Results: []rules.Result{{RuleNo: no, Status: rules.Hit}}}))
	}
}
