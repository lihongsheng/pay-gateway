package entity

import (
	"github.com/stretchr/testify/require"
	"testing"
)

// 指定账号时，逐个验证其他动作字段都不能混入，即使其值本身合法。
func TestPinnedAccountConflicts(t *testing.T) {
	for _, change := range []func(*ThenAction){
		func(a *ThenAction) { a.PaymentMethods = []string{"Wechat"} },
		func(a *ThenAction) { a.Channels = []string{"Alipay"} },
		func(a *ThenAction) { a.Dispatch = DispatchTop },
		func(a *ThenAction) { a.EnableDynamicScore = true },
		func(a *ThenAction) { a.ScoreExpr = "base_weight" },
		func(a *ThenAction) { a.BaseWeights = map[string]int64{"Wechat": 1} },
	} {
		a := ThenAction{Mode: ModeAccount, Accounts: []string{"one"}}
		change(&a)
		require.ErrorContains(t, a.Validate(), "仅允许配置账号列表")
	}
	for _, accounts := range [][]string{nil, {" "}, {"one", "one"}} {
		require.Error(t, (ThenAction{Mode: ModeAccount, Accounts: accounts}).Validate())
	}
	for _, mode := range []string{ModeAuto, ModeMethod, ModeChannel, ModeMethodChannel} {
		require.ErrorContains(t, (ThenAction{Mode: mode, Accounts: []string{"one"}}).Validate(), "不能指定收单账号")
	}
}

// 覆盖模式切换时遗留的字段以及权重上下界，避免把显式非法值按默认权重处理。
func TestThenModeMatrix(t *testing.T) {
	for _, mode := range []string{ModeAuto, ModeMethod, ModeChannel, ModeMethodChannel} {
		for _, method := range []bool{false, true} {
			for _, channel := range []bool{false, true} {
				a := ThenAction{Mode: mode}
				if method {
					a.PaymentMethods = []string{"Wechat"}
				}
				if channel {
					a.Channels = []string{"Alipay"}
				}
				want := map[[2]bool]string{{false, false}: ModeAuto, {true, false}: ModeMethod, {false, true}: ModeChannel, {true, true}: ModeMethodChannel}
				require.Equal(t, mode == want[[2]bool{method, channel}], a.Validate() == nil, "%+v", a)
			}
		}
	}
	for _, w := range []int64{-1, 0, 1, MaxChannelWeight, MaxChannelWeight + 1} {
		a := ThenAction{Mode: ModeChannel, Channels: []string{"Wechat"}, BaseWeights: map[string]int64{"Wechat": w}}
		require.Equal(t, w >= 1 && w <= MaxChannelWeight, a.Validate() == nil, "weight=%d", w)
	}
}
