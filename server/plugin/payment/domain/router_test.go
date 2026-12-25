package domain

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"github.com/lihongsheng/payment-sdk/enum/payment"
)

type accountsForRoute struct {
	repo.PaymentAccountRepo
	rows []*entity.PaymentAccount
}

func (s accountsForRoute) GetByAppNoFormCache(context.Context, string, string) ([]*entity.PaymentAccount, error) {
	return s.rows, nil
}

type routeStats struct {
	repo.RouterRepo
	err error
}

func (s *routeStats) GetAppRouterStatisticFromCache(context.Context, string, time.Time) ([]*model.RouterAccountStatistic, error) {
	return []*model.RouterAccountStatistic{{AccountNo: "limited", PaymentLimit: 1}, {AccountNo: "full", SuccessRequests: 2}}, s.err
}

type policyFunc func(rules.RouteRequest) rules.Decision

func (p policyFunc) Decide(_ context.Context, q rules.RouteRequest) (rules.Decision, error) {
	return p(q), nil
}

func TestRouteHardLimitsBeforePolicy(t *testing.T) {
	ctx := context.Background()
	app := &model.Application{AppNo: "a", MchNo: "m"}
	query := public.QueryCheckoutPaymentMethod{Country: "CN", Device: "Wechat", PaymentMethod: payment.Payment_Wechat, PaymentProduct: payment.PaymentProduct_JSAPI}
	accounts := accountsForRoute{}
	for _, no := range []string{"a1", "a2", "disabled", "foreign", "full", "limited", "excluded"} {
		a := &entity.PaymentAccount{Status: enum.Status_Up, AppNo: "a", MchNo: "m", AccountNo: no, MaxLimit: 2, PaymentMethod: []entity.PaymentMethod{{Method: query.PaymentMethod.String(), Product: query.PaymentProduct.String()}}}
		if no == "disabled" {
			a.Status = enum.Status_Down
		}
		if no == "foreign" {
			a.MchNo = "other"
		}
		accounts.rows = append(accounts.rows, a)
	}
	stats := &routeStats{}
	chosen := []string{"a2"}
	calls := 0
	wantDispatch := true
	policy := policyFunc(func(q rules.RouteRequest) rules.Decision {
		calls++
		if q.Dispatch != wantDispatch {
			t.Fatalf("unexpected dispatch %v", q.Dispatch)
		}
		if q.Order.Country != rules.Text("CN") || q.Order.Device != rules.Text("Wechat") || q.Order.PaymentMethod != rules.Text("Wechat") {
			t.Fatalf("missing payment context %+v", q.Order)
		}
		if len(q.Candidates) != 2 || q.Candidates[0].Number != "a1" || q.Candidates[1].Number != "a2" || q.Merchant != "m" || q.App != "a" || q.Order.AmountMinor.Value != 10000 {
			t.Fatalf("invalid facts %+v", q)
		}
		return rules.Decision{Status: rules.Hit, Accounts: chosen, Scores: map[string]float64{"a2": 101}}
	})
	router := NewRouterService(accounts, stats, nil, policy)
	pick := func(pinned string) (*entity.PaymentAccount, error) {
		wantDispatch = pinned == ""
		return router.Select(ctx, app, query, RouteOptions{Pinned: pinned, Excluded: []string{"excluded"}, Amount: &public.Amount{Currency: "CNY", Total: 10000}})
	}
	if a, err := pick(""); err != nil || a.AccountNo != "a2" {
		t.Fatal(a, err)
	}
	for _, no := range []string{"a1", "disabled", "foreign", "full", "limited", "excluded"} {
		if _, err := pick(no); err == nil {
			t.Fatal("pinned account bypass", no)
		}
	}
	chosen = []string{"limited", "a2", "a1"}
	if a, err := pick(""); err != nil || a.AccountNo != "a2" || a.RouteScore != 101 || accounts.rows[1].RouteScore != 0 {
		t.Fatal(a, err)
	}
	chosen = []string{"limited"}
	if _, err := pick(""); err == nil {
		t.Fatal("rule bypassed hard limit")
	}
	before := calls
	stats.err = errors.New("unavailable")
	if _, err := pick(""); err == nil || calls != before {
		t.Fatal("statistics failure accepted")
	}
}
