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
	// 只有已知事实才写入条件上下文，保留缺失值与空字符串的区别。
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
	// 缺少历史数据时，仅评分采用 95% 的初始成功率。条件求值仍将该指标视为未知。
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
	// 编译时注册与运行时相同的评分变量，未知变量在保存或加载规则时即可被发现。
	if r.EnableDynamicScore {
		score, err := rules.CompileScore(r.ScoreExpr, factors(rules.Candidate{}, entity.DefaultChannelWeight))
		if err != nil {
			return nil, err
		}
		plan.score = score
	}
	return plan, nil
}

// rank 仅对支付侧已允许且符合条件的账号应用 THEN 筛选和评分。
func (p *routeProgram) rank(order rules.Order, matches []rules.Candidate, dispatch bool) ([]string, map[string]float64, error) {
	cfg := p.then
	if len(cfg.PaymentMethods) > 0 && (!order.PaymentMethod.Known || !slices.Contains(cfg.PaymentMethods, order.PaymentMethod.Value)) {
		return nil, nil, errors.New("当前支付方式不在命中规则范围内")
	}
	scores := make(map[string]float64, len(matches))
	// 只有调用方要求实际调度时才抽签，单纯查询排序时保留可复现的评分顺序。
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
		// 成功率按基点存储，除以 100 转为百分制后与渠道权重相加。自定义公式会替代该总分。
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
		// 按配置顺序重建结果，只保留已通过可用性和条件检查的账号。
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
		// 把抽中的账号移到首位，其余账号仍按原评分顺序作为备选。
		i := pickChannel(ordered, channels, scores, cfg, rand.Float64())
		first := ordered[i]
		copy(ordered[1:i+1], ordered[:i])
		ordered[0] = first
	}
	return ordered, scores, nil
}

// pickChannel 从非空排名中按渠道权重抽取首选账号，draw 的取值范围为 [0, 1)。
func pickChannel(ordered []string, channels map[string]string, scores map[string]float64, cfg entity.ThenAction, draw float64) int {
	type choice struct {
		index  int
		weight float64
	}
	choices := make([]choice, 0, len(ordered))
	seen := make(map[string]bool)
	total := 0.0
	// 账号已按分数降序排列，每个渠道只取首个账号参与抽签，避免多账号渠道重复计权。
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
	// 动态评分可能全为零或负数，此时在去重后的渠道间等概率选择。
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
	// 浮点减法可能在最后一个区间留下微小余量，此时选最后一个正权重渠道。
	return last
}
