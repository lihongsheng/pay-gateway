package application

import (
	"cmp"
	"errors"
	"math/rand/v2"
	"slices"

	"github.com/lihongsheng/pay-gateway/plugin/routing/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/routing/enum"
	"github.com/lihongsheng/pay-gateway/shared/rules"
)

type routeProgram struct {
	*rules.Program
	action rules.Action
	then   entity.ThenAction
	score  *rules.ScoreProgram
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

func newRouteProgram(p *rules.Program, a rules.Action, r entity.ThenAction) (*routeProgram, error) {
	plan := &routeProgram{Program: p, action: a, then: r}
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
	for code := range r.BaseWeights {
		if !slices.Contains(codes, code) {
			return nil, errors.New("基础权重包含无效支付渠道")
		}
	}
	if r.EnableDynamicScore {
		score, err := rules.CompileScore(r.ScoreExpr, factors(rules.Candidate{}, entity.DefaultChannelWeight))
		if err != nil {
			return nil, err
		}
		plan.score = score
	}
	return plan, nil
}

// Rank only accounts admitted by both the payment plugin and the matched condition.
func (p *routeProgram) rank(order rules.Order, matches []rules.Candidate, dispatch bool) ([]string, map[string]float64, error) {
	cfg := p.then
	if len(cfg.PaymentMethods) > 0 && (!order.PaymentMethod.Known || !slices.Contains(cfg.PaymentMethods, order.PaymentMethod.Value)) {
		return nil, nil, errors.New("当前支付方式不在命中规则范围内")
	}
	scores := make(map[string]float64, len(matches))
	weighted := dispatch && cfg.Dispatch == entity.DispatchWeighted
	var channels map[string]string
	if weighted {
		channels = make(map[string]string, len(matches))
	}
	ordered := make([]string, 0, len(matches))
	for _, c := range matches {
		if len(cfg.Accounts) > 0 && !slices.Contains(cfg.Accounts, c.Number) {
			continue
		}
		if len(cfg.Channels) > 0 && !slices.Contains(cfg.Channels, c.Channel) {
			continue
		}
		values := factors(c, cfg.ChannelWeight(c.Channel))
		score := values["base_weight"] + values["success_rate"]/100
		if p.score != nil {
			var err error
			score, err = p.score.Run(values)
			if err != nil {
				return nil, nil, err
			}
		}
		if weighted {
			channels[c.Number] = c.Channel
		}
		scores[c.Number] = score
		ordered = append(ordered, c.Number)
	}
	if len(ordered) == 0 {
		return nil, nil, errors.New("命中规则后没有符合条件的可用收单账号")
	}
	if cfg.Mode == entity.ModeAccount {
		// Membership has already been checked against the eligible, matching candidates.
		ordered = ordered[:0]
		for _, no := range cfg.Accounts {
			if _, ok := scores[no]; ok {
				ordered = append(ordered, no)
			}
		}
		return ordered, scores, nil
	}
	slices.SortStableFunc(ordered, func(a, b string) int { return cmp.Compare(scores[b], scores[a]) })
	if weighted {
		i := pickChannel(ordered, channels, scores, cfg, rand.Float64())
		first := ordered[i]
		copy(ordered[1:i+1], ordered[:i])
		ordered[0] = first
	}
	return ordered, scores, nil
}

// pickChannel draws once per channel, using its highest-ranked eligible account.
// Callers supply a non-empty ranking and a draw in [0,1). Dynamic scores are finite.
func pickChannel(ordered []string, channels map[string]string, scores map[string]float64, cfg entity.ThenAction, draw float64) int {
	type choice struct {
		index  int
		weight float64
	}
	choices := make([]choice, 0, len(ordered))
	seen := make(map[string]bool)
	total := 0.0
	for i, no := range ordered {
		channel := channels[no]
		if seen[channel] {
			continue
		}
		seen[channel] = true
		weight := float64(cfg.ChannelWeight(channel))
		if cfg.EnableDynamicScore {
			weight = min(float64(entity.MaxChannelWeight), max(0, scores[no]))
		}
		choices = append(choices, choice{i, weight})
		total += weight
	}
	if total <= 0 {
		return choices[int(draw*float64(len(choices)))].index
	}
	target := draw * total
	last := 0
	for _, c := range choices {
		if c.weight <= 0 {
			continue
		}
		last = c.index
		if target < c.weight {
			return c.index
		}
		target -= c.weight
	}
	return last
}
