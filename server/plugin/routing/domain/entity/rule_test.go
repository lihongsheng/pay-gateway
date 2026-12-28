package entity

import (
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin/routing/enum"
	"github.com/stretchr/testify/require"
)

func TestRuleOwnershipAndActivation(t *testing.T) {
	rule := Rule{MchNo: "m", RuleStatus: enum.RuleStatusInactive}
	require.NoError(t, rule.CheckScope(""))
	require.Error(t, rule.CheckScope("other"))
	require.NoError(t, rule.CheckEditable("m"))
	require.Error(t, rule.CheckEditable("other"))
	rule.RuleStatus = enum.RuleStatusActive
	require.Error(t, rule.CheckEditable("m"))
}

func TestAccountExclusivityAndWeightDefaults(t *testing.T) {
	action := ThenAction{Mode: ModeAccount, Accounts: []string{"acc"}}
	require.NoError(t, action.Validate())
	action.Channels = []string{"Alipay"}
	require.Error(t, action.Validate())
	action = ThenAction{
		Mode:        ModeChannel,
		Channels:    []string{"Alipay", "Wechat"},
		Dispatch:    DispatchWeighted,
		BaseWeights: map[string]int64{"Alipay": 70},
	}
	require.NoError(t, action.Validate())
	require.EqualValues(t, 70, action.ChannelWeight("Alipay"))
	require.Equal(t, DefaultChannelWeight, action.ChannelWeight("Wechat"))
	require.Positive(t, DefaultChannelWeight)
}
