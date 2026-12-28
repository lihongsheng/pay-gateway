package persistence

import (
	"testing"
	"time"

	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/lihongsheng/payment-sdk/enum/refund"
	"github.com/stretchr/testify/require"
)

func TestExpiryCursorAndCleanup(t *testing.T) {
	db := testkit.SQLite(t, &model.PaymentExpireRecord{})
	r := NewPaymentOrderRepo(db, nil)
	ctx := t.Context()
	due := time.Now().UTC().Truncate(time.Second)
	for i, no := range []string{"one", "two", "three"} {
		require.NoError(t, r.SavePaymentExpireRecord(ctx, &model.PaymentExpireRecord{
			ID:         int64(i + 1),
			OrderNo:    no,
			TradeNo:    no,
			ExpireTime: due,
		}))
	}
	rows, err := r.GetPaymentExpireRecord(ctx, due.Add(-time.Minute), due.Add(time.Minute), 1, due, 1)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "two", rows[0].OrderNo)
	require.NoError(t, r.DeletePaymentExpireRecordByID(ctx, 1))
	require.NoError(t, r.DeletePaymentExpireRecordByIDs(ctx, []int64{2}))
	rows, err = r.GetPaymentExpireRecord(ctx, due.Add(-time.Minute), due.Add(time.Minute), 5, due, 0)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "three", rows[0].OrderNo)
	require.NoError(t, r.DeletePaymentExpireRecord(ctx, due.Add(time.Hour)))
	rows, err = r.GetPaymentExpireRecord(ctx, due.Add(-time.Minute), due.Add(time.Minute), 5, due, 0)
	require.NoError(t, err)
	require.Empty(t, rows)
}

func TestOrderAndRefundReservation(t *testing.T) {
	ctx := t.Context()
	db := testkit.SQLite(t, &model.PaymentOrder{}, &model.PaymentOrderProduct{}, &model.RefundOrder{}, &model.OrderOutbox{})
	client, _ := testkit.Redis(t)
	orders := NewPaymentOrderRepo(db, client)
	r := NewRefundRepo(db, client)
	order := &model.PaymentOrder{
		ID:            9,
		MchNo:         "m",
		AppNo:         "a",
		OrderNo:       "o",
		TradeNo:       "t",
		Currency:      "CNY",
		PaymentAmount: 500,
		Status:        int64(payment.Status_Success),
	}
	require.NoError(t, db.Create(order).Error)
	require.ErrorIs(t, orders.Save(ctx, &entity.PaymentOrder{ID: 9}), repo.ErrOrderChanged)
	require.NoError(t, orders.ConfirmNotifyStatus(ctx, "m", "a", 9, enum.NotifyStatus_Success))
	got, err := orders.GetModel(ctx, public.QueryPaymentRequest{
		MchNo:   "m",
		AppNo:   "a",
		OrderNo: "o"}, []payment.Status{payment.Status_Success})
	require.NoError(t, err)
	require.EqualValues(t, enum.NotifyStatus_Success, got.NotifyStatus)
	req := model.RefundOrder{
		MchNo:         "m",
		AppNo:         "a",
		OrderNo:       "o",
		TradeNo:       "t",
		Currency:      "CNY",
		RefundAmount:  300,
		RefundNo:      "r",
		RefundTradeNo: "rt",
		Status:        int64(refund.Status_Pending),
	}
	first := req
	first.ID = 1
	ok, err := r.Reserve(ctx, &first)
	require.NoError(t, err)
	require.True(t, ok)
	retry := req
	ok, err = r.Reserve(ctx, &retry)
	require.NoError(t, err)
	require.False(t, ok)
	require.Equal(t, first.ID, retry.ID)
	conflict := req
	conflict.RefundAmount++
	_, err = r.Reserve(ctx, &conflict)
	require.ErrorContains(t, err, "conflict")
	req.RefundNo = "r2"
	_, err = r.Reserve(ctx, &req)
	require.ErrorIs(t, err, repo.ErrRefundLimit)
	amount, err := r.CountAmount(ctx, "m", "a", "o", []refund.Status{refund.Status_Pending})
	require.NoError(t, err)
	require.EqualValues(t, 300, amount)
	records, err := r.GetRefunds(ctx, "m", "a", "o", []refund.Status{refund.Status_Success})
	require.NoError(t, err)
	require.Empty(t, records)
	require.NoError(t, r.ConfirmNotifyStatus(ctx, "m", "a", first.ID, enum.NotifyStatus_Success))
	item, err := r.GetRefund(ctx, "m", "a", "rt")
	require.NoError(t, err)
	require.EqualValues(t, enum.NotifyStatus_Success, item.NotifyStatus)
	query := public.RefundQueryRequest{MchNo: "m", AppNo: "a", RefundNo: "r"}
	item, err = r.GetFromCache(ctx, query)
	require.NoError(t, err)
	require.Equal(t, first.ID, item.ID)
	updated := *item
	updated.Status = int64(refund.Status_Success)
	require.NoError(t, r.Save(ctx, &updated))
	require.ErrorIs(t, r.Save(ctx, item), repo.ErrOrderChanged)
	item, err = r.GetFromCache(ctx, query)
	require.NoError(t, err)
	require.EqualValues(t, refund.Status_Success, item.Status)
	query.MchNo = "other"
	_, err = r.GetFromCache(ctx, query)
	require.ErrorIs(t, err, repo.ErrNotFound)
}

func TestScopedOrderSearch(t *testing.T) {
	ctx := t.Context()
	db := testkit.SQLite(t, &model.PaymentOrder{}, &model.RefundOrder{}, &model.PaymentRequestLog{})
	p := NewPaymentOrderRepo(db, nil)
	r := NewRefundRepo(db, nil)
	now := time.Now().UTC()
	for i, m := range []string{"m", "other"} {
		require.NoError(t, db.Create(&model.PaymentOrder{
			ID:        int64(i + 1),
			MchNo:     m,
			AppNo:     "a",
			OrderNo:   m,
			TradeNo:   m,
			CreatedAt: now,
		}).Error)
		require.NoError(t, db.Create(&model.RefundOrder{
			ID:            int64(i + 1),
			MchNo:         m,
			AppNo:         "a",
			RefundNo:      m,
			RefundTradeNo: m,
			CreatedAt:     now,
		}).Error)
	}
	q := &dto.SearchRequest{MchNo: "m", StartTime: now.Add(-time.Hour), EndTime: now.Add(time.Hour)}
	models, err := p.SearchModel(ctx, q)
	require.NoError(t, err)
	require.Len(t, models, 1)
	require.Equal(t, "m", models[0].MchNo)
	rows, err := p.Search(ctx, q)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	count, err := p.Count(ctx, q)
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	rq := &dto.RefundSearchRequest{MchNo: "m", StartTime: q.StartTime, EndTime: q.EndTime}
	refunds, err := r.Search(ctx, rq)
	require.NoError(t, err)
	require.Len(t, refunds, 1)
	require.Equal(t, "m", refunds[0].MchNo)
	count, err = r.Count(ctx, rq)
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	require.NoError(t, p.DeletePaymentRequestLog(ctx, now))
}
