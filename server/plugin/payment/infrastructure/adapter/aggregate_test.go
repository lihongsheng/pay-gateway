package adapter

import (
	"testing"

	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/stretchr/testify/require"
)

func TestInvalidAccountConfigStopsOAuth(t *testing.T) {
	client, _ := testkit.Redis(t)
	for name, user := range map[string]repo.AggregateUser{"alipay": NewAlipayUser(), "wechat": NewWechatUser(client), "fuiou": NewFuiouUser()} {
		t.Run(name, func(t *testing.T) {
			account := &entity.PaymentAccount{ChannelConfig: "{"}
			url, err := user.RedirectUrl(t.Context(), "https://example.invalid/cb", account, payment.Payment_Wechat)
			require.Error(t, err)
			require.Empty(t, url)
			id, err := user.GetUserOpenID(t.Context(), "code", account, &model.Application{}, payment.Payment_Wechat)
			require.Error(t, err)
			require.Empty(t, id)
		})
	}
}
