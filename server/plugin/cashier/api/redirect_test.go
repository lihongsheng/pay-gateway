package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/lihongsheng/pay-gateway/plugin/cashier/api"
	"github.com/lihongsheng/pay-gateway/plugin/payment/contract"
	"github.com/lihongsheng/pay-gateway/utils/response"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/stretchr/testify/require"
)

type redirectMock struct {
	contract.Checkout
	req *contract.CheckoutRedirect
	err error
}

func (m *redirectMock) Redirect(_ context.Context, q *contract.CheckoutRedirect) (string, error) {
	m.req = q
	return "https://wallet.example/authorize", m.err
}

func TestCashierRedirect(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		code int
	}{
		{"authorization", nil, response.CodeOK},
		{"payment error", &contract.PaymentError{Code: 41101, Message: "blocked", Err: errors.New("internal details")}, 41101},
		{"internal error", errors.New("internal details"), response.CodeError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := &redirectMock{err: tc.err}
			h := api.Handler{Orders: mock}
			router := gin.New()
			router.GET("/redirect", h.Redirect)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest("GET", "/redirect?token=token&order_no=order&payment_method=2&payment_product=3&filter_account_no=old", nil))
			require.Equal(t, http.StatusOK, rec.Code)
			require.NotNil(t, mock.req)
			require.Equal(t, "old", mock.req.FilterAccountNo)
			require.Equal(t, "token", mock.req.Token)
			require.Equal(t, "order", mock.req.OrderNo)
			require.Equal(t, payment.Payment_Wechat, mock.req.PaymentMethod)
			require.Equal(t, payment.PaymentProduct_JSAPI, mock.req.PaymentProduct)
			var res response.Body
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &res))
			require.Equal(t, tc.code, res.Code)
			require.NotContains(t, rec.Body.String(), "internal details")
			if tc.err == nil {
				require.Equal(t, "https://wallet.example/authorize", res.Data)
			} else {
				require.Nil(t, res.Data)
			}
		})
	}
}

func TestCashierMalformedRequests(t *testing.T) {
	// No order service is installed. Binding must stop before the first downstream call.
	h := api.Handler{}
	r := gin.New()
	r.GET("/session", h.Session)
	r.GET("/redirect", h.Redirect)
	r.POST("/payment", h.Payment)
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/session?order_no=o", ""},
		{"GET", "/session?token=t", ""},
		{"GET", "/redirect?order_no=o", ""},
		{"GET", "/redirect?token=t&payment_method=invalid", ""},
		{"POST", "/payment", "{"},
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
		var res response.Body
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &res))
		require.Equal(t, contract.InvalidParam, res.Code, tc.path)
		require.Nil(t, res.Data)
	}
}
