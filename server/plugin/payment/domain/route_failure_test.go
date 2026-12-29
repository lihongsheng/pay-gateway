package domain

import (
	"context"
	"testing"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"github.com/lihongsheng/payment-sdk/driver/iface"
	sdk "github.com/lihongsheng/payment-sdk/enum"
	"github.com/lihongsheng/payment-sdk/enum/channel"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/stretchr/testify/require"
)

type routePolicy struct {
	status rules.Status
	err    error
}

func (p routePolicy) Decide(context.Context, rules.RouteRequest) (rules.Decision, error) {
	return rules.Decision{Status: p.status}, p.err
}

type badAccounts struct{ repo.PaymentAccountRepo }

func (badAccounts) GetByAppNoFormCache(context.Context, string, string) ([]*entity.PaymentAccount, error) {
	return nil, context.Canceled
}

type foreignStats struct{ repo.RouterRepo }

func (foreignStats) GetAppRouterStatisticFromCache(context.Context, string, time.Time) ([]*model.RouterAccountStatistic, error) {
	return []*model.RouterAccountStatistic{{AppNo: "other"}}, nil
}

type deviceDriver struct{ iface.PaymentDriver }

func (deviceDriver) IsSupportPayment(product payment.PaymentProduct, device sdk.Device) bool {
	return product == payment.PaymentProduct_JSAPI && device == "Wechat"
}

type deviceChannels struct {
	repo.Channels
	err error
}

func (d deviceChannels) GetPaymentDriver(channel.Channel) (iface.PaymentDriver, error) {
	return deviceDriver{}, d.err
}

// 预览允许暂缺金额，正式决策缺少必要数据时必须停止选路。
func TestRoutePolicyFailureAndPreview(t *testing.T) {
	available := accountsForRoute{rows: []*entity.PaymentAccount{
		{Status: enum.Status_Down},
		{Status: enum.Status_Up, MchNo: "merchant", AppNo: "app", AccountNo: "one", PaymentMethod: []entity.PaymentMethod{{Method: "Wechat", Product: "JSAPI"}}},
	}}
	for _, tc := range []struct {
		name    string
		status  rules.Status
		preview bool
		want    string
	}{
		{"preview missing amount", rules.Unknown, true, ""},
		{"final missing facts", rules.Unknown, false, "数据不完整"},
		{"miss fallback", rules.Miss, false, ""},
		{"failed", rules.Failed, false, "决策异常"},
		{"empty hit", rules.Hit, false, "没有可用"},
		{"engine error", rules.Miss, false, "路由决策失败"},
		{"foreign stats", rules.Miss, false, "统计与应用不匹配"},
		{"accounts unavailable", rules.Miss, false, "未找到支持"},
		{"driver unavailable", rules.Miss, false, "未找到支持"},
		{"device unsupported", rules.Miss, false, "未找到支持"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var accounts repo.PaymentAccountRepo = available
			var stats repo.RouterRepo = &routeStats{}
			policy := routePolicy{status: tc.status}
			channels := deviceChannels{}
			query := public.QueryCheckoutPaymentMethod{Device: "Wechat"}
			switch tc.name {
			case "engine error":
				policy.err = context.Canceled
			case "foreign stats":
				stats = foreignStats{}
			case "accounts unavailable":
				accounts = badAccounts{}
			case "driver unavailable":
				channels.err = context.Canceled
			case "device unsupported":
				query.Device = "APP"
			}
			svc := NewRouterService(accounts, stats, channels, policy)
			opts := RouteOptions{}
			if !tc.preview {
				opts.Amount = &public.Amount{Total: 500, Currency: "CNY"}
			}
			got, err := svc.Select(t.Context(), testApp(), query, opts)
			if tc.want != "" {
				require.ErrorContains(t, err, tc.want)
				require.Nil(t, got)
			} else {
				require.NoError(t, err)
				require.Equal(t, "one", got.AccountNo)
			}
		})
	}
}

// 模拟基础过滤器返回异常账号，验证策略执行前仍会检查候选账号来源。
type invalidCandidates struct{ err error }

func (f invalidCandidates) Evaluate(context.Context, []*dto.RuleConditions) ([]string, error) {
	return []string{"unknown"}, f.err
}

// 未命中规则时也允许策略返回默认排序，但排序不能重新引入不在候选集中的账号。
func TestFallbackRankingUsesOnlyEligibleAccounts(t *testing.T) {
	accounts := accountsForRoute{rows: []*entity.PaymentAccount{{
		AppNo: "app", MchNo: "merchant", AccountNo: "full", Status: enum.Status_Up, MaxLimit: 3,
		PaymentMethod: []entity.PaymentMethod{{Method: "Wechat", Product: "JSAPI"}},
	}}}
	calls := 0
	policy := policyFunc(func(q rules.RouteRequest) rules.Decision {
		calls++
		require.Len(t, q.Candidates, 1)
		require.EqualValues(t, 2, q.Candidates[0].DaySuccess.Value)
		return rules.Decision{Status: rules.Miss, Accounts: []string{"unknown", "full"}, Scores: map[string]float64{"full": 12}}
	})
	router := NewRouterService(accounts, &routeStats{}, nil, policy).(*routerService)
	pick := func(query public.QueryCheckoutPaymentMethod) (*entity.PaymentAccount, error) {
		return router.Select(t.Context(), testApp(), query, RouteOptions{Amount: &public.Amount{Total: 100}})
	}
	_, err := pick(public.QueryCheckoutPaymentMethod{})
	require.ErrorContains(t, err, "device")
	q := public.QueryCheckoutPaymentMethod{PaymentMethod: payment.Payment_Wechat, PaymentProduct: payment.PaymentProduct_JSAPI}
	got, err := pick(q)
	require.NoError(t, err)
	require.Equal(t, "full", got.AccountNo)
	require.Equal(t, 12.0, got.RouteScore)
	router.RuleEngine = invalidCandidates{}
	_, err = pick(q)
	require.ErrorContains(t, err, "无效候选账号")
	router.RuleEngine = invalidCandidates{err: context.Canceled}
	_, err = pick(q)
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, 1, calls)
}

type riskResponse struct {
	status rules.Status
	err    error
}

func (r riskResponse) Check(context.Context, rules.RiskRequest) (rules.Decision, error) {
	return rules.Decision{Status: r.status}, r.err
}

// 风控、选路和回调地址校验均在占单前完成，失败时不应留下待支付订单。
func TestPaymentPreflightStopsBeforeReservation(t *testing.T) {
	for _, tc := range []struct {
		name string
		gate rules.RiskGate
		want string
	}{
		{"unavailable", nil, "风控服务不可用"},
		{"unknown", riskResponse{status: rules.Unknown}, "风控检查未完成"},
		{"failed", riskResponse{status: rules.Failed}, "风控检查未完成"},
		{"timeout", riskResponse{err: context.DeadlineExceeded}, "风控检查未完成"},
		{"route", riskResponse{status: rules.Miss}, "canceled"},
		{"callback", testGate{action: "approved"}, "deadline exceeded"},
		{"invalid order", testGate{action: "approved"}, "order_subject"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &paymentStore{}
			router := accountPort{account: testAccount()}
			callback := callbackURL
			req := paymentRequest()
			switch tc.name {
			case "route":
				router.err = context.Canceled
			case "callback":
				callback = func(*entity.PaymentAccount) (string, error) { return "", context.DeadlineExceeded }
			case "invalid order":
				req.Order.Subject = ""
			}
			svc := NewPaymentService(Dependencies{Risk: tc.gate, PaymentOrderRepo: store}, router)
			order := createdOrder()
			order.OrderSubject = req.Order.Subject
			_, _, err := svc.Payment(t.Context(), order, req, testApp(), callback)
			require.ErrorContains(t, err, tc.want)
			require.Zero(t, store.reservations)
		})
	}
}
