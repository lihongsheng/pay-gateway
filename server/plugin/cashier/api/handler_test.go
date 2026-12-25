package api_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/lihongsheng/pay-gateway/plugin/cashier/api"
	"github.com/lihongsheng/pay-gateway/plugin/cashier/application"
	"github.com/lihongsheng/pay-gateway/plugin/cashier/config"
	"github.com/lihongsheng/pay-gateway/plugin/cashier/infrastructure"
	"github.com/lihongsheng/pay-gateway/plugin/payment/contract"
	"github.com/lihongsheng/pay-gateway/shared/checkout"
	"github.com/lihongsheng/payment-sdk/enum/payment"
)

type orders struct {
	contract.Checkout
	snapshot *checkout.Snapshot
	poll     bool
}

func (o *orders) Snapshot(_ context.Context, q *contract.CheckoutQuery, poll bool) (*checkout.Snapshot, error) {
	if q.Token != "valid" || q.OrderNo != "order" {
		return nil, &contract.PaymentError{Code: contract.InvalidParam, Message: "invalid"}
	}
	o.poll = poll
	return o.snapshot, nil
}

func TestCheckoutThemeScopeAndWallets(t *testing.T) {
	gateway := &orders{snapshot: &checkout.Snapshot{Summary: checkout.Summary{OrderNo: "order", Merchant: "Verified", Amount: checkout.Amount{Total: 1234, Currency: "CNY"}}, MerchantNo: "secret-merchant", AppNo: "secret-app",
		Wallets: []checkout.Wallet{{Method: payment.Payment_Wechat, Score: 90}, {Method: payment.Payment_Alipay, Score: 100}}}}
	themes := infrastructure.NewThemes(config.Config{Themes: []config.Theme{
		{MerchantNo: "secret-merchant", Palette: "teal", Brand: "Merchant"},
		{MerchantNo: "secret-merchant", AppNo: "secret-app", Palette: "plum", Brand: "App"},
		{MerchantNo: "other", AppNo: "secret-app", Palette: "url(evil)", Brand: strings.Repeat("X", 30)},
	}})
	h := api.Handler{Orders: gateway, Service: application.Service{Themes: themes}}
	router := gin.New()
	router.GET("/session", h.Session)
	get := func(params string) application.Session {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", "/session?order_no=order&merchant_no=other&app_no=other&"+params, nil))
		var result struct {
			Code int
			Data application.Session
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Code != 0 || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "secret-") || strings.Contains(w.Body.String(), "Score") {
			t.Fatal(w.Body.String(), err)
		}
		return result.Data
	}
	v := get("token=valid")
	if v.Theme == nil || v.Theme.Brand != "App" || v.Theme.Palette != "plum" || v.Merchant != "Verified" || v.Amount.Total != 1234 || len(v.Methods) != 2 || v.Methods[0] != payment.Payment_Alipay || gateway.snapshot.Wallets[0].Method != payment.Payment_Wechat {
		t.Fatal(v)
	}
	if v = get("token=valid&status_only=true"); !gateway.poll || v.Theme != nil || len(v.Methods) > 0 {
		t.Fatal(v)
	}
	gateway.snapshot.AppNo = "other-app"
	if v = get("token=valid"); v.Theme.Brand != "Merchant" || v.Theme.Palette != "teal" {
		t.Fatal(v)
	}
	gateway.snapshot.MerchantNo = "other"
	gateway.snapshot.AppNo = "secret-app"
	if v = get("token=valid"); v.Theme.Brand != "" || v.Theme.Palette != "indigo" {
		t.Fatal(v)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/session?order_no=order&token=invalid", nil))
	if !strings.Contains(w.Body.String(), `"code":10001`) || strings.Contains(w.Body.String(), "theme") {
		t.Fatal(w.Body.String())
	}
}
