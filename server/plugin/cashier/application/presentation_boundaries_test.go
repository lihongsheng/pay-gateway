package application

import (
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin/cashier/domain"
	"github.com/lihongsheng/pay-gateway/shared/checkout"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/stretchr/testify/require"
)

// 主题服务未装配时仍可展示支付方式。排序不能修改其他调用方持有的订单快照。
func TestDefaultPresentationDoesNotReorderSnapshot(t *testing.T) {
	order := &checkout.Snapshot{MerchantNo: "merchant", AppNo: "app", Wallets: []checkout.Wallet{
		{Method: payment.Payment_Wechat, Score: 10}, {Method: payment.Payment_Alipay, Score: 90},
	}}
	view, err := (Service{}).Present(t.Context(), order, false)
	require.NoError(t, err)
	require.Equal(t, &domain.Theme{Palette: "indigo"}, view.Theme)
	require.Equal(t, []payment.Payment{payment.Payment_Alipay, payment.Payment_Wechat}, view.Methods)
	require.Equal(t, payment.Payment_Wechat, order.Wallets[0].Method)
}
