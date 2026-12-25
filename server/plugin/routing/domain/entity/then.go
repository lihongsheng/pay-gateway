package entity

import (
	"errors"
	"slices"
	"strings"
)

const (
	ModeAuto          = "AUTO_ASSIGN"
	ModeAccount       = "SPECIFY_ACCOUNT"
	ModeMethod        = "SPECIFY_METHOD"
	ModeChannel       = "SPECIFY_CHANNEL"
	ModeMethodChannel = "SPECIFY_METHOD_CHANNEL"

	DispatchTop                = "TOP_SCORE"
	DispatchWeighted           = "WEIGHTED_RANDOM"
	DefaultChannelWeight int64 = 50
	MaxChannelWeight     int64 = 10000
)

// ThenAction uses a single mode. Specified accounts are an ordered allowlist.
type ThenAction struct {
	Mode               string           `json:"mode" enums:"AUTO_ASSIGN,SPECIFY_ACCOUNT,SPECIFY_METHOD,SPECIFY_CHANNEL,SPECIFY_METHOD_CHANNEL" binding:"required"`
	Accounts           []string         `json:"accounts,omitempty"`
	PaymentMethods     []string         `json:"payment_methods,omitempty"`
	Channels           []string         `json:"channels,omitempty"`
	Dispatch           string           `json:"dispatch,omitempty" enums:"TOP_SCORE,WEIGHTED_RANDOM"`
	BaseWeights        map[string]int64 `json:"base_weights,omitempty"`
	EnableDynamicScore bool             `json:"enable_dynamic_score,omitempty"`
	ScoreExpr          string           `json:"score_expr,omitempty"`
}

func (a ThenAction) Validate() error {
	switch a.Mode {
	case ModeAccount:
		if len(a.Accounts) == 0 {
			return errors.New("请选择收单账号")
		}
		if len(a.PaymentMethods) > 0 || len(a.Channels) > 0 || len(a.BaseWeights) > 0 || a.Dispatch != "" || a.EnableDynamicScore || a.ScoreExpr != "" {
			return errors.New("指定收单账号时仅允许配置账号列表")
		}
		seen := make(map[string]bool, len(a.Accounts))
		for _, no := range a.Accounts {
			if strings.TrimSpace(no) == "" || seen[no] {
				return errors.New("收单账号不能为空或重复")
			}
			seen[no] = true
		}
		return nil
	case ModeAuto, ModeMethod, ModeChannel, ModeMethodChannel:
	default:
		return errors.New("请选择有效的执行模式")
	}
	if len(a.Accounts) != 0 {
		return errors.New("当前模式不能指定收单账号")
	}
	methods := a.Mode == ModeMethod || a.Mode == ModeMethodChannel
	channels := a.Mode == ModeChannel || a.Mode == ModeMethodChannel
	if methods && len(a.PaymentMethods) == 0 {
		return errors.New("请选择支付方式")
	}
	if channels && len(a.Channels) == 0 {
		return errors.New("请选择支付渠道")
	}
	if !methods && len(a.PaymentMethods) > 0 || !channels && len(a.Channels) > 0 {
		return errors.New("支付方式或渠道与执行模式不匹配")
	}
	if a.Dispatch != "" && a.Dispatch != DispatchTop && a.Dispatch != DispatchWeighted {
		return errors.New("未知的调度策略")
	}
	for code, v := range a.BaseWeights {
		if channels && !slices.Contains(a.Channels, code) {
			return errors.New("只能配置所选渠道的权重")
		}
		if v < 1 || v > MaxChannelWeight {
			return errors.New("渠道基础权重范围为 1 到 10000")
		}
	}
	if !a.EnableDynamicScore && a.ScoreExpr != "" {
		return errors.New("请先开启自定义评分")
	}
	return nil
}

func (a ThenAction) ChannelWeight(code string) int64 {
	if v := a.BaseWeights[code]; v > 0 {
		return v
	}
	return DefaultChannelWeight
}
