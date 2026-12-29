package application

import (
	"context"
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/stretchr/testify/require"
)

// 用同一商户订单号重复发起支付，只创建一条初始记录，账号由占单决定。
func TestPreparePaymentOrder(t *testing.T) {
	q := validOrder("app")
	q.MchNo = "m"
	q.AccountNo = "pinned"
	q.Order.Goods = []public.Goods{{Name: "book", Quantity: 1, Price: 500}}
	orders := &walletOrders{}
	first, err := preparePaymentOrder(t.Context(), orders, q)
	require.NoError(t, err)
	require.NotZero(t, first.ID)
	require.NotEmpty(t, first.TradeNo)
	require.Equal(t, payment.Status_Created, first.Status)
	require.Empty(t, first.PaymentAccountNo)
	require.Len(t, first.PaymentOrderProducts, 1)
	require.Equal(t, first.TradeNo, first.PaymentOrderProducts[0].TradeNo)
	again, err := preparePaymentOrder(t.Context(), orders, q)
	require.NoError(t, err)
	require.Equal(t, first.TradeNo, again.TradeNo)
	require.Equal(t, 1, orders.saves)
}

type creatingOrders struct {
	repo.PaymentOrderRepo
	reads, saves     int
	readErr, saveErr error
	winner           *entity.PaymentOrder
}

func (s *creatingOrders) GetOrderWithCache(context.Context, public.QueryPaymentRequest) (*entity.PaymentOrder, error) {
	s.reads++
	if s.reads == 1 {
		return nil, s.readErr
	}
	return s.winner, nil
}
func (s *creatingOrders) Save(context.Context, *entity.PaymentOrder) error {
	s.saves++
	return s.saveErr
}

// 只有唯一键冲突允许重读，查询失败、写失败和无效结果都必须中止。
func TestPreparePaymentOrderFailures(t *testing.T) {
	q := validOrder("app")
	q.MchNo = "m"
	for _, tc := range []struct {
		name         string
		read, save   error
		reads, saves int
	}{
		{"read", context.Canceled, nil, 1, 0},
		{"empty result", nil, nil, 1, 0},
		{"write", repo.ErrNotFound, context.DeadlineExceeded, 1, 1},
		{"no primary key", repo.ErrNotFound, nil, 1, 1},
		{"missing winner", repo.ErrNotFound, repo.ErrOrderChanged, 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &creatingOrders{readErr: tc.read, saveErr: tc.save}
			o, err := preparePaymentOrder(t.Context(), s, q)
			require.Error(t, err)
			require.Nil(t, o)
			require.Equal(t, tc.reads, s.reads)
			require.Equal(t, tc.saves, s.saves)
		})
	}
	s := &creatingOrders{readErr: repo.ErrNotFound, saveErr: repo.ErrOrderChanged, winner: &entity.PaymentOrder{ID: 42, TradeNo: "winner", Status: payment.Status_Pending}}
	o, err := preparePaymentOrder(t.Context(), s, q)
	require.NoError(t, err)
	require.Same(t, s.winner, o)
	require.Equal(t, 1, s.saves)
}
