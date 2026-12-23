package persistence

import (
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"testing"
)

func TestOrderCacheScope(t *testing.T) {
	r := &paymentOrderRepoImpl{}
	q := public.QueryPaymentRequest{MchNo: "m", AppNo: "a", OrderNo: "order", TradeNo: "trade"}
	for _, key := range r.getOrderKey(q) {
		other := q
		other.MchNo = "other"
		for _, k := range r.getOrderKey(other) {
			if k == key {
				t.Fatal("shared merchant key")
			}
		}
		other = q
		other.AppNo = "other"
		for _, k := range r.getOrderKey(other) {
			if k == key {
				t.Fatal("shared application key")
			}
		}
	}
}
