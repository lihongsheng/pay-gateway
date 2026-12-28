package domain

import (
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/stretchr/testify/require"
)

func TestAccountLimitRules(t *testing.T) {
	base, request := &BaseLimitRule{}, &RequestLimitRule{}
	require.Equal(t, "BaseLimitRule", base.Name())
	require.Equal(t, "RequestLimitRule", request.Name())
	engine := NewRuleEngineService()
	conditions := []*dto.RuleConditions{
		{AccountNO: "blocked", UserLimit: true}, {AccountNO: "disabled", PaymentLimit: true},
		{AccountNO: "excluded", FilterAccountNO: []string{"other", "excluded"}},
		{AccountNO: "full", MaxLimit: 2, RequestSuccess: 2},
		{AccountNO: "available", MaxLimit: 2, RequestSuccess: 1, FilterAccountNO: []string{"other"}},
		{AccountNO: "unlimited", RequestSuccess: 100},
	}
	got, err := engine.Evaluate(t.Context(), conditions)
	require.NoError(t, err)
	require.Equal(t, []string{"available", "unlimited"}, got)
	got, err = engine.Evaluate(t.Context(), conditions[:4])
	require.ErrorContains(t, err, "未找到可用的支付账户")
	require.Empty(t, got)
}
