package enum

import (
	"maps"
	"slices"

	"github.com/lihongsheng/payment-sdk/enum/channel"
)

func ChannelCodes() []string {
	codes := make([]string, 0, len(channel.Channel_name))
	for _, id := range slices.Sorted(maps.Keys(channel.Channel_name)) {
		if id > 0 {
			codes = append(codes, channel.Channel_name[id])
		}
	}
	return codes
}

type RuleAttribute string

const (
	// RuleAttributeAll ALl
	RuleAttributeAll RuleAttribute = "all"
	// 指定账号
	RuleAttributeSinglePayAccount = "singleAccount"
	// 指定支付渠道 Wechat, Alipay, Lakala
	RuleAttributeSinglePayChannel = "singleChannel"
	// 指定支付方式 Wechat, Alipay
	RuleAttributeSinglePayMethod = "singlePayMethod"
)

func AllRuleAttributes() []RuleAttribute {
	return []RuleAttribute{RuleAttributeAll, RuleAttributeSinglePayAccount, RuleAttributeSinglePayChannel, RuleAttributeSinglePayMethod}
}

func (a RuleAttribute) Label() string {
	switch a {
	case RuleAttributeAll:
		return "全部可用账户"
	case RuleAttributeSinglePayAccount:
		return "指定账号"
	case RuleAttributeSinglePayChannel:
		return "指定支付渠道"
	case RuleAttributeSinglePayMethod:
		return "指定支付方式"
	default:
		return ""
	}
}

type Ranking struct {
	PaymentMethods     []string         `json:"payment_methods,omitempty"`
	ChannelMode        string           `json:"channel_mode,omitempty"`
	Channels           []string         `json:"channels,omitempty"`
	BaseWeights        map[string]int64 `json:"base_weights,omitempty"`
	EnableDynamicScore bool             `json:"enable_dynamic_score,omitempty"`
	ScoreExpr          string           `json:"score_expr,omitempty"`
}

type RuleAttributeValue struct {
	Ranking Ranking  `json:"ranking,omitempty"`
	Account []string `json:"account,omitempty"`
	Channel []string `json:"channel,omitempty"`
	Method  []string `json:"method,omitempty"`
}
