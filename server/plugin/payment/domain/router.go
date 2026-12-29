package domain

import (
	"context"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/errors"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"slices"

	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	enum2 "github.com/lihongsheng/payment-sdk/enum"
	"github.com/lihongsheng/payment-sdk/enum/channel"
	"github.com/lihongsheng/payment-sdk/enum/payment"

	"math/rand"
	"time"
)

// RouteOptions 通过 DisplayOnly 区分钱包展示和实际支付，两者都可以传入订单金额。
type RouteOptions struct {
	Pinned      string
	Excluded    []string
	Amount      *public.Amount
	DisplayOnly bool
}

type Router interface {
	GetAvailablePayment(ctx context.Context, req *public.QueryCheckoutPaymentMethod, appInfo *model.Application) ([]*entity.PaymentAccount, error)
	Select(ctx context.Context, app *model.Application, query public.QueryCheckoutPaymentMethod, opts RouteOptions) (*entity.PaymentAccount, error)
	Rand(req []*entity.PaymentAccount) (*entity.PaymentAccount, error)
}
type routerService struct {
	channels           repo.Channels
	paymentAccountRepo repo.PaymentAccountRepo
	routerRepo         repo.RouterRepo
	RuleEngine         RuleEngine
	policy             rules.Router
}

func NewRouterService(paymentAccountRepo repo.PaymentAccountRepo, routerRepo repo.RouterRepo, channels repo.Channels, policy rules.Router) Router {
	return &routerService{channels: channels, policy: policy,
		paymentAccountRepo: paymentAccountRepo,
		routerRepo:         routerRepo,
		RuleEngine:         NewRuleEngineService(),
	}
}
func (s *routerService) Rand(req []*entity.PaymentAccount) (*entity.PaymentAccount, error) {
	if len(req) == 0 {
		return nil, errors.NewError(errors.ErrPayChannelNotSupport, "未找到支持的支付渠道")
	}
	// 随机选择一个支付账户
	return req[rand.Intn(len(req))], nil
}

// Select 为授权跳转和实际支付选择账号，先检查渠道能力和限额，再执行路由策略。
func (s *routerService) Select(ctx context.Context, app *model.Application, query public.QueryCheckoutPaymentMethod, opts RouteOptions) (*entity.PaymentAccount, error) {
	pinned, excluded, amount := opts.Pinned, opts.Excluded, opts.Amount
	query.AppNo = app.AppNo
	candidates, err := s.GetAvailablePayment(ctx, &query, app)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	stats, err := s.routerRepo.GetAppRouterStatisticFromCache(ctx, app.AppNo, now)
	if err != nil {
		return nil, errors.WrapError(errors.ErrPayChannelNotSupport, "查询账户限制失败", err)
	}
	byNumber := map[string]*model.RouterAccountStatistic{}
	for _, stat := range stats {
		if stat == nil || stat.AppNo != "" && stat.AppNo != app.AppNo {
			return nil, errors.NewError(errors.ErrPayChannelNotSupport, "账户统计与应用不匹配")
		}
		byNumber[stat.AccountNo] = stat
	}
	accounts := make(map[string]*entity.PaymentAccount, len(candidates))
	var checks []*dto.RuleConditions
	for _, a := range candidates {
		if a.MchNo != app.MchNo || a.AppNo != app.AppNo || a.Status != enum.Status_Up || a.AccountNo == "" {
			continue
		}
		c := &dto.RuleConditions{AccountNO: a.AccountNo, MaxLimit: a.MaxLimit, FilterAccountNO: excluded}
		if stat := byNumber[a.AccountNo]; stat != nil {
			c.RequestSuccess = stat.SuccessRequests
			c.UserLimit = stat.UserLimit > 0
			c.PaymentLimit = stat.PaymentLimit > 0
		}
		accounts[a.AccountNo] = a
		checks = append(checks, c)
	}
	// 先剔除受限、超额和调用方排除的账号，再把剩余账号交给路由插件。
	allowed, err := s.RuleEngine.Evaluate(ctx, checks)
	if err != nil {
		return nil, err
	}
	// 没有金额时按预览处理。展示钱包或已指定账号时跳过随机分配，仍需检查可用性。
	q := rules.RouteRequest{Merchant: app.MchNo, App: app.AppNo, At: now, Preview: amount == nil, Dispatch: !opts.DisplayOnly && pinned == ""}
	q.Order.Country = rules.Text(query.Country)
	q.Order.Device = rules.Text(string(query.Device))
	if query.PaymentMethod != payment.Payment_Payment_UNKNOWN {
		q.Order.PaymentMethod = rules.Text(payment.Payment_name[int32(query.PaymentMethod)])
	}
	if amount != nil {
		q.Order.AmountMinor = rules.Optional[int64]{Value: amount.Total, Known: true}
		q.Order.Currency = rules.Optional[string]{Value: amount.Currency, Known: amount.Currency != ""}
	}
	for _, no := range allowed {
		if accounts[no] == nil {
			return nil, errors.NewError(errors.ErrPayChannelNotSupport, "无效候选账号")
		}
		fact := rules.Candidate{Number: no, Channel: accounts[no].Channel}
		fact.DayOrder.Known = true
		fact.DaySuccess.Known = true
		if stat := byNumber[no]; stat != nil {
			fact.DayOrder.Value = stat.TotalRequests
			fact.DaySuccess.Value = stat.SuccessRequests
		}
		q.Candidates = append(q.Candidates, fact)
	}
	var scores map[string]float64
	if s.policy != nil {
		decision, err := s.policy.Decide(ctx, q)
		if err != nil {
			return nil, errors.WrapError(errors.ErrPayChannelNotSupport, "路由决策失败", err)
		}
		switch decision.Status {
		case rules.Miss:
			// 未命中规则也可能返回默认排序。没有排序结果时才保持支付侧原有顺序。
			if len(decision.Accounts) == 0 {
				break
			}
			fallthrough
		case rules.Hit:
			// 按决策顺序与可用账号取交集，策略不能把先前排除的账号加回来。
			ranked := make([]string, 0, len(allowed))
			for _, no := range decision.Accounts {
				if slices.Contains(allowed, no) {
					ranked = append(ranked, no)
				}
			}
			allowed = ranked
			scores = decision.Scores
		case rules.Unknown:
			if !q.Preview {
				return nil, errors.NewError(errors.ErrPayChannelNotSupport, "路由数据不完整")
			}
		default:
			return nil, errors.NewError(errors.ErrPayChannelNotSupport, "路由决策异常")
		}
	}
	var result []*entity.PaymentAccount
	// 指定账号必须出现在最终候选中。评分写入副本，避免影响其他请求复用的账号对象。
	for _, no := range allowed {
		if a := accounts[no]; a != nil && (pinned == "" || no == pinned) {
			copy := *a
			copy.RouteScore = scores[no]
			result = append(result, &copy)
		}
	}
	if len(result) == 0 {
		return nil, errors.NewError(errors.ErrPayChannelNotSupport, "没有可用的支付账号")
	}
	if q.Dispatch && q.Preview && scores == nil {
		return s.Rand(result)
	}
	return result[0], nil
}
func (s *routerService) GetAvailablePayment(ctx context.Context, req *public.QueryCheckoutPaymentMethod, appInfo *model.Application) ([]*entity.PaymentAccount, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	apps, err := s.paymentAccountRepo.GetByAppNoFormCache(ctx, req.AppNo, appInfo.AccountVersion)
	if err != nil {
		return nil, errors.WrapError(errors.ErrPayChannelNotSupport, "未找到支持的支付渠道", err)
	}
	var availableApps = make([]*entity.PaymentAccount, 0, len(apps))
	// 支付方式和产品齐全时精确匹配，否则按设备查询渠道支持的产品。
	if req.PaymentMethod > 0 && req.PaymentProduct > 0 {
		availableApps = s.getPaymentAccount(ctx, apps, req.PaymentMethod, req.PaymentProduct)
	} else if req.Device != "" {
		availableApps, err = s.getPaymentAccountByDevice(ctx, apps, req.Device)
		if err != nil {
			return nil, err
		}
	}
	if len(availableApps) == 0 {
		return nil, errors.NewError(errors.ErrPayChannelNotSupport, "未找到支持的支付渠道")
	}
	return availableApps, err
}
func (s *routerService) getPaymentAccountByDevice(ctx context.Context, apps []*entity.PaymentAccount, device enum2.Device) ([]*entity.PaymentAccount, error) {
	var result = make([]*entity.PaymentAccount, 0, len(apps))
	for _, item := range apps {
		exists := false
		if item.Status.Disable() {
			continue
		}
		drivePay, err := s.channels.GetPaymentDriver(channel.Channel(channel.Channel_value[item.Channel]))
		if err != nil {
			return nil, errors.WrapError(errors.ErrPayChannelNotSupport, "未找到支持的支付渠道", err)
		}
		for _, paymentAccount := range item.PaymentMethod {
			if drivePay.IsSupportPayment(payment.PaymentProduct(payment.PaymentProduct_value[paymentAccount.Product]), device) {
				exists = true
				break
			}
		}
		if exists {
			result = append(result, item)
		}
	}
	return result, nil
}
func (s *routerService) getPaymentAccount(ctx context.Context, apps []*entity.PaymentAccount, paymentMethod payment.Payment, product payment.PaymentProduct) []*entity.PaymentAccount {
	var result = make([]*entity.PaymentAccount, 0, len(apps))
	for _, item := range apps {
		exists := false
		if item.Status.Disable() {
			continue
		}
		for _, paymentAccount := range item.PaymentMethod {
			if paymentAccount.Method == paymentMethod.String() && paymentAccount.Product == product.String() {
				exists = true
				break
			}
		}
		if exists {
			result = append(result, item)
		}
	}
	return result
}
