package application

import (
	"context"
	"github.com/lihongsheng/pay-gateway/plugin/payment/config"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/enum/channel"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"net/url"
	"strings"
	"testing"
	"time"
)

type checkoutApps struct{ repo.ApplicationRepo }

func (checkoutApps) GetByAppNoFormCache(context.Context, string) (*model.Application, error) {
	return &model.Application{AppNo: "a", MchNo: "m", AppName: "Store"}, nil
}

type checkoutOrders struct {
	repo.PaymentOrderRepo
	order *entity.PaymentOrder
}

func (r checkoutOrders) GetOrderWithCache(_ context.Context, q public.QueryPaymentRequest) (*entity.PaymentOrder, error) {
	if q.OrderNo != "order" || q.MchNo != "m" || q.AppNo != "a" {
		return nil, repo.ErrNotFound
	}
	return r.order, nil
}

type checkoutRouter struct {
	domain.Router
	calls int
}

func (r *checkoutRouter) GetAvailablePayment(_ context.Context, q *public.QueryCheckoutPaymentMethod, _ *model.Application) ([]*entity.PaymentAccount, error) {
	if q.PaymentMethod != payment.Payment_Wechat {
		return nil, repo.ErrNotFound
	}
	return []*entity.PaymentAccount{{Channel: "Wechat", AccountNo: "w"}, {Channel: "Unsupported", AccountNo: "blocked"}}, nil
}
func (r *checkoutRouter) Select(_ context.Context, _ *model.Application, q public.QueryCheckoutPaymentMethod, _ string, excluded []string, a *public.Amount) (*entity.PaymentAccount, error) {
	r.calls++
	if q.Country != "CA" || q.Device != "Wechat" || len(excluded) != 1 || excluded[0] != "blocked" || q.PaymentProduct != payment.PaymentProduct_JSAPI || a == nil || a.Total != 1234 || a.Currency != "CNY" {
		return nil, repo.ErrNotFound
	}
	return &entity.PaymentAccount{AccountNo: "w"}, nil
}

type checkoutWallet struct{ repo.AggregateUser }

func TestCheckoutSession(t *testing.T) {
	ctx := context.Background()
	cfg := config.Config{WebHost: "https://cashier.example", Salt: strings.Repeat("a", 32)}
	order := &entity.PaymentOrder{MchNo: "m", AppNo: "a", OrderNo: "order", Country: "CA", PaymentAmount: 1234, Currency: "CNY", Status: payment.Status_Created, TimeExpire: time.Now().Unix() + 120, RedirectURL: "https://merchant.example/done"}
	router := &checkoutRouter{}
	svc := NewCashierService(checkoutApps{}, router, checkoutOrders{order: order}, map[channel.Channel]repo.AggregateUser{channel.Channel_Wechat: checkoutWallet{}}, nil, cfg)
	created, err := svc.Create(ctx, &public.CashierCreateOrder{AppNo: "a", Order: public.Order{Country: "CA", OrderNo: "order", Subject: "test", Amount: public.Amount{Total: 1234, Currency: "CNY"}}})
	if err != nil {
		t.Fatal(err)
	}
	link, err := url.Parse(created.OpenURL)
	if err != nil || link.Path != "/payment/web/public/cashier.html" || link.Query().Get("order_no") != "order" {
		t.Fatalf("unexpected checkout URL %v", err)
	}
	if _, err := svc.Session(ctx, &public.CashierQueryOrder{OrderNo: "order", Token: link.Query().Get("action_token")}, true); err != nil {
		t.Fatal(err)
	}
	for _, no := range []string{"", "another", "order"} {
		token, err := genAggregateToken(dto.AggregateToken{AppNo: "a", OrderNo: no}, cfg)
		if err != nil {
			t.Fatal(err)
		}
		req := &public.CashierQueryOrder{OrderNo: "order", Token: token}
		view, err := svc.Session(ctx, req, false)
		if no != "order" {
			if err == nil {
				t.Fatal("unbound token accepted")
			}
			if _, err := svc.Query(ctx, req); err == nil {
				t.Fatal("unbound query")
			}
			continue
		}
		if err != nil || view.Merchant != "Store" || view.ReturnURL != "" || len(view.Methods) != 1 || view.Methods[0] != payment.Payment_Wechat {
			t.Fatalf("invalid session %+v %v", view, err)
		}
		if view, err = svc.Session(ctx, req, true); err != nil || len(view.Methods) != 0 {
			t.Fatal("poll performed routing")
		}
		order.TimeExpire = time.Now().Unix() - 1
		if view, err = svc.Session(ctx, req, false); err != nil || len(view.Methods) != 0 {
			t.Fatal("expired order payable")
		}
		if _, err = svc.Payment(ctx, &public.CashierPaymentOrder{Token: token, OrderNo: "order", PaymentMethod: payment.Payment_Wechat, PaymentProduct: payment.PaymentProduct_JSAPI, AccountNo: "w", OpenId: "id"}); err == nil {
			t.Fatal("expired submission")
		}
		order.Status = payment.Status_Success
		if view, err = svc.Session(ctx, req, false); err != nil || view.ReturnURL != order.RedirectURL || router.calls != 1 {
			t.Fatalf("bad receipt %+v %v", view, err)
		}
		order.RedirectURL = "javascript:alert(1)"
		if view, err = svc.Session(ctx, req, false); err != nil || view.ReturnURL != "" {
			t.Fatal("unsafe return URL")
		}
		order.MchNo = "different"
		if _, err = svc.Session(ctx, req, false); err == nil {
			t.Fatal("merchant mismatch")
		}
	}
}

type rankedWallets struct{ domain.Router }

func (rankedWallets) GetAvailablePayment(_ context.Context, q *public.QueryCheckoutPaymentMethod, _ *model.Application) ([]*entity.PaymentAccount, error) {
	return []*entity.PaymentAccount{{Channel: q.PaymentMethod.String(), AccountNo: q.PaymentMethod.String()}}, nil
}
func (rankedWallets) Select(_ context.Context, _ *model.Application, q public.QueryCheckoutPaymentMethod, _ string, _ []string, _ *public.Amount) (*entity.PaymentAccount, error) {
	score := map[payment.Payment]float64{payment.Payment_Alipay: 100, payment.Payment_Wechat: 90}
	return &entity.PaymentAccount{RouteScore: score[q.PaymentMethod]}, nil
}
func TestCashierSortsWalletsByBestAccount(t *testing.T) {
	cfg := config.Config{WebHost: "https://cashier.example", Salt: strings.Repeat("a", 32)}
	order := &entity.PaymentOrder{MchNo: "m", AppNo: "a", OrderNo: "order", Country: "CA", PaymentAmount: 1234, Currency: "CNY", Status: payment.Status_Created, TimeExpire: time.Now().Unix() + 120}
	svc := NewCashierService(checkoutApps{}, rankedWallets{}, checkoutOrders{order: order}, map[channel.Channel]repo.AggregateUser{channel.Channel_Wechat: checkoutWallet{}, channel.Channel_Alipay: checkoutWallet{}}, nil, cfg)
	token, err := genAggregateToken(dto.AggregateToken{AppNo: "a", OrderNo: "order"}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	view, err := svc.Session(context.Background(), &public.CashierQueryOrder{OrderNo: "order", Token: token}, false)
	if err != nil || len(view.Methods) != 2 || view.Methods[0] != payment.Payment_Alipay {
		t.Fatal(view, err)
	}
}
