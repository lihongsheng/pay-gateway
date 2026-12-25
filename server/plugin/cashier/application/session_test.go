package application

import (
	"context"
	"errors"
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin/cashier/domain"
	"github.com/lihongsheng/pay-gateway/shared/checkout"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/stretchr/testify/require"
)

type failingStore struct{ calls int }

func (f *failingStore) Lookup(context.Context, string, string) (domain.Theme, error) {
	f.calls++
	return domain.Theme{Brand: "discard", Palette: "teal"}, errors.New("theme store unavailable")
}

func TestPresentationFallbackAndPolling(t *testing.T) {
	store := &failingStore{}
	svc := Service{Themes: store}
	order := &checkout.Snapshot{MerchantNo: "m", AppNo: "a", Wallets: []checkout.Wallet{
		{Method: payment.Payment_Wechat, Score: 50}, {Method: payment.Payment_Alipay, Score: 50},
	}}
	view, err := svc.Present(t.Context(), order, false)
	require.NoError(t, err)
	require.Equal(t, &domain.Theme{Palette: "indigo"}, view.Theme)
	require.Equal(t, []payment.Payment{payment.Payment_Wechat, payment.Payment_Alipay}, view.Methods)
	poll, err := svc.Present(t.Context(), order, true)
	require.NoError(t, err)
	require.Nil(t, poll.Theme)
	require.Equal(t, []payment.Payment{}, poll.Methods)
	for _, bad := range []*checkout.Snapshot{nil, {AppNo: "a"}, {MerchantNo: "m"}} {
		result, err := svc.Present(t.Context(), bad, false)
		require.Error(t, err)
		require.Nil(t, result)
	}
	require.Equal(t, 1, store.calls)
}
