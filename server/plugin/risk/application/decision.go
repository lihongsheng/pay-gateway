package application

import (
	"context"

	"github.com/lihongsheng/pay-gateway/shared/rules"
)

type riskProgram struct {
	*rules.Program
	action     rules.Action
	needsCount bool
}

// requiresCount 遍历嵌套条件，任意一层引用失败次数都需要加载该指标。
func requiresCount(n rules.Node) bool {
	if n.ID == "risk.failed_10m" {
		return true
	}
	for _, child := range n.Rules {
		if requiresCount(child) {
			return true
		}
	}
	return false
}

func riskInput(q rules.RiskRequest) rules.InputCtx {
	input := rules.InputCtx{}
	input.String("currency", q.Currency)
	input.String("country", q.Country)
	input.String("device", q.Device)
	input.Int("order_amount_minor", q.AmountMinor)
	return input
}

// riskDecision 汇总各条策略的结果，命中复核后仍需继续检查是否有拒绝规则。
func riskDecision(ctx context.Context, programs []*riskProgram, f rules.InputCtx) (rules.Decision, error) {
	d := rules.Decision{Status: rules.Miss, Results: []rules.Result{}}
	unknown := false
	for _, p := range programs {
		result, err := p.Evaluate(ctx, f)
		if result.Status == rules.Hit {
			a := p.action
			result.Action = &a
		}
		d.Results = append(d.Results, result)
		// 执行异常使整次决策失败，保留已执行轨迹并清除先前命中的动作。
		if err != nil {
			d.Status = rules.Failed
			d.ErrorCode = result.ErrorCode
			d.Action = nil
			return d, err
		}
		if result.Status == rules.Unknown {
			unknown = true
			if d.Status == rules.Miss {
				d.Status = rules.Unknown
			}
		}
		// 保留首次命中的动作，后续拒绝可以覆盖复核，复核不能覆盖拒绝。
		if result.Status == rules.Hit && (d.Action == nil || result.Action.Type == rules.RiskActionDeny) {
			d.Action = result.Action
			d.Status = rules.Hit
		}
	}
	// 只要还有条件无法判定，就不能排除拒绝的可能。已明确拒绝时仍执行拒绝。
	if unknown && (d.Action == nil || d.Action.Type != rules.RiskActionDeny) {
		d.Status = rules.Unknown
		d.Action = nil
	}
	return d, nil
}
