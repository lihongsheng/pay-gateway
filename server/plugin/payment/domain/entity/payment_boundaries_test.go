package entity

import (
	"testing"
	"time"

	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/stretchr/testify/require"
)

// 每次只移除一个必填项，避免前一个校验提前返回，掩盖真正要验证的条件。
func TestOrderRequiredFields(t *testing.T) {
	valid := PaymentOrder{TradeNo: "t", AppNo: "a", MchNo: "m", OrderNo: "o", OrderSubject: "book", PaymentAmount: 1, PaymentMethod: payment.Payment_Wechat, PaymentProduct: payment.PaymentProduct_JSAPI}
	require.NoError(t, valid.Validate())
	for _, tc := range []struct {
		field  string
		change func(*PaymentOrder)
	}{
		{"trade_no", func(o *PaymentOrder) { o.TradeNo = "" }},
		{"app_no", func(o *PaymentOrder) { o.AppNo = "" }},
		{"mch_no", func(o *PaymentOrder) { o.MchNo = "" }},
		{"payment_method", func(o *PaymentOrder) { o.PaymentMethod = 0 }},
		{"payment_product", func(o *PaymentOrder) { o.PaymentProduct = 0 }},
		{"order_no", func(o *PaymentOrder) { o.OrderNo = "" }},
		{"order_subject", func(o *PaymentOrder) { o.OrderSubject = "" }},
		{"payment_amount", func(o *PaymentOrder) { o.PaymentAmount = 0 }},
		{"payment_amount", func(o *PaymentOrder) { o.PaymentAmount = -1 }},
	} {
		t.Run(tc.field, func(t *testing.T) { o := valid; tc.change(&o); require.ErrorContains(t, o.Validate(), tc.field) })
	}
}

// 临时失败仍可重试。已确认订单不再由超时任务处理，也不能因重新加载而生成创建事件。
func TestOrderLifecycleBoundaries(t *testing.T) {
	for _, tc := range []struct {
		status                    payment.Status
		pending, confirmed, retry bool
	}{
		{payment.Status_Created, false, false, true},
		{payment.Status_Pending, true, false, false},
		{payment.Status_WaitConfirm, true, false, false},
		{payment.Status_WaitPay, true, false, false},
		{payment.Status_TempFailed, true, false, true},
		{payment.Status_Success, false, true, false},
		{payment.Status_Refund, false, true, false},
		{payment.Status_Close, false, true, false},
		{payment.Status_Failed, false, true, false},
	} {
		t.Run(tc.status.String(), func(t *testing.T) {
			o := PaymentOrder{Status: tc.status, TimeExpire: time.Now().Add(time.Hour).Unix()}
			require.Equal(t, tc.pending, o.IsPending())
			require.Equal(t, tc.confirmed, o.IsConfirmed())
			require.Equal(t, tc.retry, o.IsRetry())
			require.False(t, o.IsTimeout())
			o.TimeExpire = 1
			require.Equal(t, !tc.confirmed, o.IsTimeout())
			require.Equal(t, tc.status == payment.Status_Created, o.GetEvents() != nil)
			o.ID = 12
			require.Nil(t, o.GetEvents())
		})
	}
}
