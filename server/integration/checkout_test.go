// Package integration_test exercises plugin boundaries without a live gateway or database.
package integration_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/cashier/api"
	cashier "github.com/lihongsheng/pay-gateway/plugin/cashier/application"
	themes "github.com/lihongsheng/pay-gateway/plugin/cashier/config"
	"github.com/lihongsheng/pay-gateway/plugin/cashier/infrastructure"
	"github.com/lihongsheng/pay-gateway/plugin/payment/application"
	enter "github.com/lihongsheng/pay-gateway/plugin/payment/bootstrap"
	"github.com/lihongsheng/pay-gateway/plugin/payment/config"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/infrastructure/persistence"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/stretchr/testify/require"
)

// Reopen an existing order, poll it to completion, then replay the payment request.
// No channel driver is configured. A completed order must never make a remote payment call.
func TestHostedCheckout(t *testing.T) {
	db, sql := testkit.MySQL(t)
	client, cache := testkit.Redis(t)
	require.NoError(t, cache.Set("app:a", `{"id":1,"app_no":"a","mch_no":"m","app_name":"Verified store"}`))
	orders := persistence.NewPaymentOrderRepo(db, client)
	svc := application.NewCheckoutService(persistence.NewApplicationRepo(db, client), nil, orders, nil, nil, config.Config{WebHost: "https://checkout.example", Salt: strings.Repeat("a", 32)})
	h := api.Handler{Orders: &enter.Checkout{CheckoutService: svc}, Service: cashier.Service{Themes: infrastructure.NewThemes(themes.Config{Themes: []themes.Theme{
		{MerchantNo: "m", AppNo: "a", Brand: "Shop", Palette: "teal"},
		{MerchantNo: "other", AppNo: "a", Brand: "Other", Palette: "plum"},
	}})}}
	router := gin.New()
	router.GET("/session", h.Session)
	router.GET("/query", h.Query)
	router.POST("/payment", h.Payment)

	expectRead := func(status payment.Status) {
		sql.ExpectQuery("SELECT .* FROM .payment_order. WHERE .*mch_no = .* and app_no = .* AND order_no = .*").
			WithArgs("m", "a", "order-7", 1).
			WillReturnRows(sqlmock.NewRows([]string{"id", "mch_no", "app_no", "order_no", "trade_no", "payment_amount", "currency", "status", "time_expire", "redirect_url"}).
				AddRow(42, "m", "a", "order-7", "trade-7", 1234, "CNY", status, time.Now().Add(time.Hour).Unix(), "https://shop.example/done"))
	}
	expectRead(payment.Status_Pending)
	create := public.CashierCreateOrder{AppNo: "a", Order: public.Order{OrderNo: "order-7", Subject: "Book", Amount: public.Amount{Total: 1234, Currency: "CNY"}}}
	opened, err := svc.Create(t.Context(), &create)
	require.NoError(t, err)
	link, err := url.Parse(opened.OpenURL)
	require.NoError(t, err)
	token := link.Query().Get("action_token")
	require.NotEmpty(t, token)
	query := url.Values{"token": {token}, "order_no": {"order-7"}, "merchant_no": {"other"}}
	call := func(method, path string, body []byte, dest any) int {
		t.Helper()
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code)
		var reply struct {
			Code int             `json:"code"`
			Data json.RawMessage `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &reply))
		if dest != nil {
			require.Zero(t, reply.Code, w.Body.String())
			require.NoError(t, json.Unmarshal(reply.Data, dest))
		}
		return reply.Code
	}
	var first cashier.Session
	call(http.MethodGet, "/session?"+query.Encode(), nil, &first)
	require.Equal(t, payment.Status_Pending, first.Status)
	require.Equal(t, "Shop", first.Theme.Brand)
	require.Equal(t, "Verified store", first.Merchant)
	require.Empty(t, first.ReturnURL)
	require.Equal(t, int64(1234), first.Amount.Total)

	// Changing order_no must not trigger a database lookup or expose a second order.
	query.Set("order_no", "other-order")
	require.NotZero(t, call(http.MethodGet, "/session?"+query.Encode(), nil, nil))
	query.Set("order_no", "order-7")
	// The next poll after cache expiry must reflect the new MySQL status.
	cache.FastForward(11 * time.Minute)
	expectRead(payment.Status_Success)
	var poll cashier.Session
	call(http.MethodGet, "/session?status_only=true&"+query.Encode(), nil, &poll)
	require.Equal(t, payment.Status_Success, poll.Status)
	require.Nil(t, poll.Theme)
	require.Empty(t, poll.Methods)
	require.Equal(t, "https://shop.example/done", poll.ReturnURL)
	var detail public.PaymentOrderDetail
	call(http.MethodGet, "/query?"+query.Encode(), nil, &detail)
	require.Equal(t, "order-7", detail.Order.OrderNo)
	require.Equal(t, int64(1234), detail.Order.Amount.Total)
	payload, err := json.Marshal(public.CashierPaymentOrder{Token: token, OrderNo: "order-7", AccountNo: "account", OpenId: "wallet-id", PaymentMethod: payment.Payment_Wechat, PaymentProduct: payment.PaymentProduct_JSAPI})
	require.NoError(t, err)
	var paid public.PaymentOrderResponse
	call(http.MethodPost, "/payment", payload, &paid)
	require.Equal(t, payment.Status_Success, paid.Status)
	require.Equal(t, "trade-7", paid.TradeNo)
	require.Equal(t, int64(1234), paid.Amount.Total)

	// An order fetched under the wrong tenant must never reach the hosted view.
	require.NoError(t, cache.Set("order:m:a:order-7:", `{"id":42,"order_no":"order-7","mch_no":"other","app_no":"a"}`))
	require.NotZero(t, call(http.MethodGet, "/session?"+query.Encode(), nil, nil))
}
