package application

import (
	"cmp"
	"errors"
	"slices"

	"github.com/lihongsheng/pay-gateway/plugin/routing/enum"
	"github.com/lihongsheng/pay-gateway/shared/rules"
)

type routeProgram struct {
	*rules.Program
	action  rules.Action
	ranking enum.Ranking
	score   *rules.ScoreProgram
}

func routeInput(order rules.Order, c rules.Candidate) rules.InputCtx {
	input := rules.InputCtx{}
	for id, v := range map[string]rules.Optional[string]{"currency": order.Currency, "country": order.Country, "device": order.Device, "payment_method": order.PaymentMethod} {
		if v.Known {
			input.String(id, v.Value)
		}
	}
	input.OptionalInt("order_amount_minor", order.AmountMinor)
	rate := rules.Functions{}.RatioBPS(c.DaySuccess, c.DayOrder)
	input.OptionalInt("account.[].success_bps", rate)
	input.OptionalInt("ratio_bps", rate)
	return input
}

func factors(c rules.Candidate, weight int64) map[string]float64 {
	rate := rules.Functions{}.RatioBPS(c.DaySuccess, c.DayOrder)
	// Only scoring uses a cold-start prior. Conditions still see Unknown.
	if !rate.Known {
		rate.Value = 9500
	}
	return map[string]float64{
		"base_weight":      float64(weight),
		"success_rate":     float64(rate.Value),
		"total_requests":   float64(c.DayOrder.Value),
		"success_requests": float64(c.DaySuccess.Value),
	}
}

func newRouteProgram(p *rules.Program, a rules.Action, r enum.Ranking) (*routeProgram, error) {
	plan := &routeProgram{Program: p, action: a, ranking: r}
	if r.ChannelMode != "" && r.ChannelMode != "AUTO" && r.ChannelMode != "SPECIFY_CHANNEL" {
		return nil, errors.New("未知渠道模式")
	}
	if r.ChannelMode == "SPECIFY_CHANNEL" && len(r.Channels) == 0 {
		return nil, errors.New("请指定支付渠道")
	}
	for _, m := range r.PaymentMethods {
		if !rules.ValidChoice("payment_method", m) {
			return nil, errors.New("无效支付方式")
		}
	}
	codes := enum.ChannelCodes()
	for _, code := range r.Channels {
		if !slices.Contains(codes, code) {
			return nil, errors.New("无效支付渠道")
		}
	}
	for code, v := range r.BaseWeights {
		if !slices.Contains(codes, code) {
			return nil, errors.New("基础权重包含无效支付渠道")
		}
		if v < 0 || v > 10000 {
			return nil, errors.New("渠道基础权重范围为 0 到 10000")
		}
	}
	if r.EnableDynamicScore {
		score, err := rules.CompileScore(r.ScoreExpr, factors(rules.Candidate{}, 0))
		if err != nil {
			return nil, err
		}
		plan.score = score
	}
	return plan, nil
}

// Rank only accounts admitted by both the payment plugin and the matched condition.
func (p *routeProgram) rank(order rules.Order, matches []rules.Candidate) ([]string, map[string]float64, error) {
	cfg := p.ranking
	if len(cfg.PaymentMethods) > 0 && (!order.PaymentMethod.Known || !slices.Contains(cfg.PaymentMethods, order.PaymentMethod.Value)) {
		return nil, nil, errors.New("当前支付方式不在命中规则范围内")
	}
	scores := make(map[string]float64, len(matches))
	ordered := make([]string, 0, len(matches))
	for _, c := range matches {
		if cfg.ChannelMode == "SPECIFY_CHANNEL" && !slices.Contains(cfg.Channels, c.Channel) {
			continue
		}
		values := factors(c, cfg.BaseWeights[c.Channel])
		score := values["base_weight"] + values["success_rate"]/100
		if p.score != nil {
			var err error
			score, err = p.score.Run(values)
			if err != nil {
				return nil, nil, err
			}
		}
		scores[c.Number] = score
		ordered = append(ordered, c.Number)
	}
	if len(ordered) == 0 {
		return nil, nil, errors.New("命中规则无可用渠道")
	}
	slices.SortStableFunc(ordered, func(a, b string) int { return cmp.Compare(scores[b], scores[a]) })
	return ordered, scores, nil
}
