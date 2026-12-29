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

// ThenAction 只使用一种执行模式。指定账号时，列表顺序就是账号优先级。
type ThenAction struct {
	Mode               string           `json:"mode" enums:"AUTO_ASSIGN,SPECIFY_ACCOUNT,SPECIFY_METHOD,SPECIFY_CHANNEL,SPECIFY_METHOD_CHANNEL" binding:"required"` // 选择自动分配、指定账号、方式、渠道或方式与渠道组合
	Accounts           []string         `json:"accounts,omitempty"`                                                                                                // 指定账号的有序列表，仅指定账号模式使用，靠前者优先
	PaymentMethods     []string         `json:"payment_methods,omitempty"`                                                                                         // 允许的支付方式编码，指定方式时必填
	Channels           []string         `json:"channels,omitempty"`                                                                                                // 允许参与调度的渠道编码，指定渠道时必填
	Dispatch           string           `json:"dispatch,omitempty" enums:"TOP_SCORE,WEIGHTED_RANDOM"`                                                              // 调度方式，按评分优先或按渠道加权随机
	BaseWeights        map[string]int64 `json:"base_weights,omitempty"`                                                                                            // 按渠道编码配置的正整数基础权重
	EnableDynamicScore bool             `json:"enable_dynamic_score,omitempty"`                                                                                    // 是否使用自定义评分公式替代默认评分
	ScoreExpr          string           `json:"score_expr,omitempty"`                                                                                              // 自定义评分表达式，关闭动态评分时须留空
}

// Validate 根据模式检查字段组合，避免切换模式后残留的配置影响调度。
func (a ThenAction) Validate() error {
	switch a.Mode {
	case ModeAccount:
		// 指定账号按列表顺序选取，因此不再接受其他筛选维度或评分配置。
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
	// 组合模式要求两个维度都提供选项，单一模式只允许提交对应的那一组。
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

// ChannelWeight 为未设置权重的渠道分配相同的正权重，使其仍有机会被选中。
func (a ThenAction) ChannelWeight(code string) int64 {
	if v := a.BaseWeights[code]; v > 0 {
		return v
	}
	return DefaultChannelWeight
}
