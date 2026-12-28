package event

import (
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/enum/refund"
	"github.com/stretchr/testify/require"
)

func TestEventRoutingKeys(t *testing.T) {
	r := GetRefundOrderStatusEvent(&model.RefundOrder{
		MchNo:         "m",
		AppNo:         "a",
		RefundNo:      "r",
		RefundTradeNo: "t",
		RefundAmount:  80,
		Status:        int64(refund.Status_Pending),
	}, refund.Status_Success)
	require.Equal(t, refund.Status_Pending, r.OldStatus)
	require.Equal(t, refund.Status_Success, r.NewStatus)
	require.EqualValues(t, 80, r.Amount)
	for _, tc := range []struct {
		event Event
		want  string
	}{
		{Base{EventId: "id"}, "id"},
		{PaymentOrderStatusEvent{MchNo: "m", AppNo: "a", OrderNo: "o"}, "mao"},
		{r, "mar"},
	} {
		require.Equal(t, tc.want, tc.event.GetEventKey())
	}
}
