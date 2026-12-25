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

// riskDecision evaluates all independent policies. Any execution failure invalidates the batch.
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
		if result.Status == rules.Hit && (d.Action == nil || result.Action.Type == "deny") {
			d.Action = result.Action
			d.Status = rules.Hit
		}
	}
	if unknown && (d.Action == nil || d.Action.Type != "deny") {
		d.Status = rules.Unknown
		d.Action = nil
	}
	return d, nil
}
