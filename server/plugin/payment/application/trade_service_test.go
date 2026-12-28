package application

import (
	"testing"
	"time"

	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/model/system"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/infrastructure/persistence"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	admin "github.com/lihongsheng/pay-gateway/repo/system"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/lihongsheng/payment-sdk/enum/refund"
	"github.com/stretchr/testify/require"
)

func TestTradeServiceQueriesAndRefundBalance(t *testing.T) {
	ctx := t.Context()
	db := testkit.SQLite(t,
		&model.PaymentOrder{},
		&model.PaymentOrderProduct{},
		&model.RefundOrder{},
		&model.PaymentAccount{},
		&model.PaymentMethod{},
		&model.Application{},
		&system.Merchant{},
	)
	redis, _ := testkit.Redis(t)
	orders := persistence.NewPaymentOrderRepo(db, redis)
	refunds := persistence.NewRefundRepo(db, redis)
	apps := persistence.NewApplicationRepo(db, redis)
	accounts := persistence.NewPaymentAccountRepo(db, redis)
	merchants := admin.NewMchRepo(db)
	now := time.Now()
	require.NoError(t, db.Create(&system.Merchant{MchNo: "m", MchName: "Shop"}).Error)
	require.NoError(t, db.Create(&model.Application{ID: 1, AppNo: "app", MchNo: "m", AppName: "App"}).Error)
	require.NoError(t, db.Create(&model.PaymentOrder{
		ID:            5,
		AppNo:         "app",
		MchNo:         "m",
		OrderNo:       "o",
		TradeNo:       "t",
		PaymentAmount: 500,
		Status:        int64(payment.Status_Success),
		CreatedAt:     now,
	}).Error)
	require.NoError(t, db.Create(&model.RefundOrder{
		ID:               6,
		PaymentAccountNo: "acct",
		AppNo:            "app",
		MchNo:            "m",
		RefundNo:         "r",
		RefundTradeNo:    "rt",
		OrderNo:          "o",
		RefundAmount:     200,
		Status:           int64(refund.Status_Success),
		CreatedAt:        now,
	}).Error)
	t.Run("public queries use application merchant", func(t *testing.T) {
		services := domain.NewServiceGroup(domain.Dependencies{PaymentOrderRepo: orders, RefundRepo: refunds})
		pay := &paymentService{domain: services, appRepo: apps}
		ref := &refundService{domain: services, appRepo: apps}
		result, err := pay.Query(ctx, &public.QueryPaymentRequest{AppNo: "app", MchNo: "other", OrderNo: "o"})
		require.NoError(t, err)
		require.EqualValues(t, 500, result.Order.Amount.Total)
		require.Equal(t, payment.Status_Success, result.Status)
		refundResult, err := ref.Query(ctx, &public.RefundQueryRequest{AppNo: "app", MchNo: "other", RefundNo: "r"})
		require.NoError(t, err)
		require.EqualValues(t, 200, refundResult.Amount.Total)
		require.Equal(t, refund.Status_Success, refundResult.Status)
	})
	p := NewTradeOrderService(orders, merchants, apps, accounts)
	r := NewTradeRefundService(orders, refunds, apps, merchants, accounts, nil)
	q := &dto.TradeSearchRequest{MchNo: "m", StartTime: now.Add(-time.Hour), EndTime: now.Add(time.Hour)}
	count, err := p.Count(ctx, q)
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	rows, err := p.Search(ctx, q)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	order, err := p.Detail(ctx, "m", "app", "o")
	require.NoError(t, err)
	require.Equal(t, "o", order.OrderNo)
	require.Empty(t, order.AccountName)
	_, err = p.Detail(ctx, "other", "app", "o")
	require.Error(t, err)
	_, err = p.Log(ctx, 1, "o", &dto.User{})
	require.Error(t, err)
	rq := &dto.RefundSearchRequest{MchNo: "m", StartTime: q.StartTime, EndTime: q.EndTime}
	count, err = r.Count(ctx, rq)
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	_, err = r.Detail(ctx, "m", "app", "rt")
	require.ErrorContains(t, err, "支付账户不存在")
	require.NoError(t, db.Create(&model.PaymentAccount{ID: 7, AccountNo: "acct", MchNo: "m", AppNo: "app", Name: "Main"}).Error)
	directory := NewPaymentAccountService(apps, merchants, accounts, nil, nil)
	account, err := directory.GetByAccountNo(ctx, "acct")
	require.NoError(t, err)
	require.Equal(t, "m", account.MchNo)
	require.Equal(t, "app", account.AppNo)
	items, err := r.Search(ctx, rq)
	require.NoError(t, err)
	require.Len(t, items, 1)
	detail, err := r.Detail(ctx, "m", "app", "rt")
	require.NoError(t, err)
	require.Equal(t, "r", detail.RefundNo)
	require.Equal(t, "Main", detail.AccountName)
	amount, err := r.AvailableRefundAmount(ctx, "m", "app", "o")
	require.NoError(t, err)
	require.EqualValues(t, 300, amount)
	_, err = r.Refund(ctx, &dto.Refund{Amount: -1})
	require.ErrorContains(t, err, "金额")
}
