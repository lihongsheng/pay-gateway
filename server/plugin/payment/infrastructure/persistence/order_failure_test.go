package persistence

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/lihongsheng/payment-sdk/enum/refund"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 临时失败的事件 ID 应包含重试次数，确保下游能区分不同尝试。
func TestOrderWriteAndRetryEvent(t *testing.T) {
	db := testkit.SQLite(t, &model.PaymentOrder{}, &model.PaymentOrderProduct{}, &model.OrderOutbox{})
	client, _ := testkit.Redis(t)
	orders := NewPaymentOrderRepo(db, client)
	ctx := t.Context()
	require.ErrorContains(t, orders.Save(ctx, &entity.PaymentOrder{}), "empty order key")
	now := time.Now().UTC().Truncate(time.Second)
	order := &entity.PaymentOrder{MchNo: "m", AppNo: "a", TradeNo: "trade", OrderNo: "o", Status: payment.Status_Pending, CreatedAt: now, PaymentOrderProducts: []entity.Product{{ProductName: "book", Quantity: 1}}}
	require.NoError(t, orders.Save(ctx, order))
	// SQLite 不会为 MySQL 的 BIGINT 主键自动编号，补齐 ID 后才能按订单更新状态。
	require.NoError(t, db.Model(&model.PaymentOrder{}).Where("id IS NULL").Update("id", 7).Error)
	stored, err := orders.GetModel(ctx, public.QueryPaymentRequest{MchNo: "m", AppNo: "a", TradeNo: "trade"}, nil)
	require.NoError(t, err)
	require.Equal(t, "book", buildEntity(stored).PaymentOrderProducts[0].ProductName)
	q := &dto.SearchRequest{MchNo: "m", AppNo: "a", OrderNo: "o", TradeNo: "trade", StartTime: now.Add(-time.Hour), EndTime: now.Add(time.Hour), UseCursor: true, BeforeTime: now.Add(time.Minute), BeforeID: 42}
	page, err := orders.SearchModel(ctx, q)
	require.NoError(t, err)
	require.Len(t, page, 1)
	q.BeforeTime = now.Add(-time.Minute)
	page, err = orders.SearchModel(ctx, q)
	require.NoError(t, err)
	require.Empty(t, page)
	order.ID = stored.ID
	require.NoError(t, orders.UpdateStatus(ctx, order, payment.Status_Pending, map[string]any{"retry": 2}))
	order.Retry = 2
	order.SetStatus(payment.Status_TempFailed)
	order.GetEvents().ErrCode = 98765
	require.NoError(t, orders.UpdateStatus(ctx, order, payment.Status_Pending, map[string]any{"status": order.Status}))
	var rows []model.OrderOutbox
	require.NoError(t, db.Where("event_id = ?", fmt.Sprintf("trade_%d_2", payment.Status_TempFailed)).Find(&rows).Error)
	require.Len(t, rows, 1)
	require.Contains(t, string(rows[0].Payload), "98765")
	require.Error(t, orders.UpdateStatus(ctx, order, order.Status, map[string]any{"unknown_column": true}))
}

// 先拒绝无商户的查询，合法请求则应向上传递数据库操作的取消信号。
func TestOrderSearchRejectsInvalidOrCanceledRequests(t *testing.T) {
	db := testkit.SQLite(t)
	orders := NewPaymentOrderRepo(db, nil)
	r := NewRefundRepo(db, nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := orders.GetModel(ctx, public.QueryPaymentRequest{}, nil)
	require.Error(t, err)
	for _, q := range []*dto.SearchRequest{{}, {MchNo: "m", StartTime: time.Now(), EndTime: time.Now()}} {
		check := func(err error) {
			if q.MchNo == "" {
				require.ErrorContains(t, err, "商户")
			} else {
				require.ErrorIs(t, err, context.Canceled)
			}
		}
		_, err := orders.SearchModel(ctx, q)
		check(err)
		_, err = orders.Search(ctx, q)
		check(err)
		_, err = orders.Count(ctx, q)
		check(err)
	}
	_, err = r.Search(ctx, &dto.RefundSearchRequest{})
	require.ErrorIs(t, err, context.Canceled)
	_, err = r.Count(ctx, &dto.RefundSearchRequest{})
	require.ErrorIs(t, err, context.Canceled)
	_, err = r.CountAmount(ctx, "m", "a", "o", nil)
	require.ErrorIs(t, err, context.Canceled)
	_, err = r.GetRefunds(ctx, "m", "a", "o", nil)
	require.ErrorIs(t, err, context.Canceled)
	require.NoError(t, Dispatch(ctx, db, nil, "p", "r"))
	require.ErrorIs(t, Dispatch(ctx, db, &capture{}, "p", "r"), context.Canceled)
}

// 退款金额必须与占额一致，更新成功后再次查询应读到最新状态和成功时间。
func TestRefundAmountAndStatusGuards(t *testing.T) {
	ctx := t.Context()
	db := testkit.SQLite(t, &model.PaymentOrder{}, &model.RefundOrder{}, &model.OrderOutbox{})
	client, _ := testkit.Redis(t)
	r := NewRefundRepo(db, client)
	row := &model.RefundOrder{ID: 3, MchNo: "m", AppNo: "a", OrderNo: "o", RefundNo: "r", RefundTradeNo: "rt", RefundAmount: 200, Status: int64(refund.Status_Pending)}
	require.ErrorIs(t, r.Save(ctx, row), gorm.ErrRecordNotFound)
	_, err := r.GetRefund(ctx, "m", "a", "rt")
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	_, err = r.Reserve(ctx, row)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	require.NoError(t, db.Create(row).Error)
	q := public.RefundQueryRequest{MchNo: "m", AppNo: "a", RefundNo: "r"}
	for range 2 {
		cached, err := r.GetFromCache(ctx, q)
		require.NoError(t, err)
		require.Equal(t, row.ID, cached.ID)
	}
	row.Status = int64(refund.Status_Success)
	row.SuccessTime = time.Now().UTC().Truncate(time.Second)
	row.RefundAmount++
	require.ErrorContains(t, r.Save(ctx, row), "amount mismatch")
	row.RefundAmount--
	require.NoError(t, r.Save(ctx, row))
	got, err := r.GetFromCache(ctx, q)
	require.NoError(t, err)
	require.Equal(t, row.Status, got.Status)
	require.True(t, row.SuccessTime.Equal(got.SuccessTime))
}
