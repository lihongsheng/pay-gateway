package entity

import (
	"errors"
	"strings"
)

// ThenAction combines all constraints applied after a condition matches.
type ThenAction struct {
	AccountMode        string           `json:"account_mode,omitempty"`
	Accounts           []string         `json:"accounts,omitempty"`
	PaymentMethods     []string         `json:"payment_methods,omitempty"`
	ChannelMode        string           `json:"channel_mode,omitempty"`
	Channels           []string         `json:"channels,omitempty"`
	BaseWeights        map[string]int64 `json:"base_weights,omitempty"`
	EnableDynamicScore bool             `json:"enable_dynamic_score,omitempty"`
	ScoreExpr          string           `json:"score_expr,omitempty"`
}

func (a ThenAction) Validate() error {
	switch a.AccountMode {
	case "", "AUTO":
		if len(a.Accounts) > 0 {
			return errors.New("自动分配时不能指定收单账号")
		}
	case "SPECIFY":
		if len(a.Accounts) == 0 {
			return errors.New("请选择收单账号")
		}
		seen := map[string]bool{}
		for _, no := range a.Accounts {
			if strings.TrimSpace(no) == "" || seen[no] {
				return errors.New("收单账号不能为空或重复")
			}
			seen[no] = true
		}
	default:
		return errors.New("未知收单账号模式")
	}
	switch a.ChannelMode {
	case "", "AUTO":
		if len(a.Channels) > 0 {
			return errors.New("自动选择时不能指定支付渠道")
		}
	case "SPECIFY_CHANNEL":
		if len(a.Channels) == 0 {
			return errors.New("请选择支付渠道")
		}
	default:
		return errors.New("未知渠道模式")
	}

	if len(a.Accounts) > 0 || len(a.PaymentMethods) > 0 || len(a.Channels) > 0 || a.EnableDynamicScore {
		return nil
	}
	for _, weight := range a.BaseWeights {
		if weight > 0 {
			return nil
		}
	}
	return errors.New("请至少指定一项执行动作，如指定账号、支付方式、支付渠道、设置非零基础权重或开启自定义评分")
}
