package infrastructure

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNotifyCallback(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusAccepted, http.StatusBadRequest, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			payload := map[string]string{"order_no": "order-1", "status": "paid", "subject": "测试商品"}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var got map[string]string
				if r.Method != http.MethodPost || r.URL.RequestURI() != "/notify?merchant=m" {
					t.Errorf("unexpected callback %s %s", r.Method, r.URL)
				}
				if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
					t.Errorf("decode: %v", err)
				}
				if got["order_no"] != payload["order_no"] || got["subject"] != payload["subject"] || got["status"] != "paid" {
					t.Errorf("payload: %v", got)
				}
				w.WriteHeader(status)
			}))
			defer server.Close()
			got, err := Notify(t.Context(), server.URL+"/notify?merchant=m", payload)
			require.NoError(t, err)
			require.Equal(t, status, got, "retry policy must see the merchant's original status")
		})
	}
}

func TestNotifyCancelled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("cancelled notification reached merchant")
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	status, err := Notify(ctx, server.URL, struct{}{})
	require.ErrorIs(t, err, context.Canceled)
	require.Zero(t, status)
}
