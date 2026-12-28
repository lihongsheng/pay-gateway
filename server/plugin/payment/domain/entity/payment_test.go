package entity

import (
	"testing"

	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/stretchr/testify/require"
)

func TestOrderStateAndEvents(t *testing.T) {
	o := PaymentOrder{
		MchNo:          "m",
		AppNo:          "a",
		OrderNo:        "o",
		OrderSubject:   "test",
		PaymentAmount:  90,
		Status:         payment.Status_Created,
		PaymentMethod:  payment.Payment_Wechat,
		PaymentProduct: 1,
	}
	require.ErrorContains(t, o.Validate(), "trade_no")
	o.SetTradeNo()
	require.NoError(t, o.Validate())
	require.True(t, o.IsCreated())
	require.True(t, o.IsRetry())
	require.Equal(t, payment.Status_Created, o.GetEvents().NewStatus)
	o.SetErrStatus(payment.Status_TempFailed, 123)
	require.True(t, o.IsPending())
	require.True(t, o.IsTimeout())
	require.True(t, o.IsRetry())
	require.Equal(t, 123, o.GetEvents().ErrCode)
	require.Equal(t, payment.Status_Created, o.GetEvents().OldStatus)
	o.SetStatus(payment.Status_Success)
	require.True(t, o.IsConfirmed())
	require.False(t, o.IsTimeout())
	require.False(t, o.IsRetry())
	require.Equal(t, payment.Status_TempFailed, o.GetEvents().OldStatus)
	require.EqualValues(t, 90, o.GetEvents().Amount)
	require.Zero(t, o.GetEvents().ErrCode)
}

func TestSupportRequiresMatchingPair(t *testing.T) {
	account := PaymentAccount{PaymentMethod: []PaymentMethod{{Method: "Wechat", Product: "JSAPI"}, {Method: "Alipay", Product: "APP"}}}
	require.True(t, account.Support("Wechat", "JSAPI"))
	require.False(t, account.Support("Wechat", "APP"))
}
