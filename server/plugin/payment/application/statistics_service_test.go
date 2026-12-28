package application

import (
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/model/system"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/infrastructure/persistence"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	admin "github.com/lihongsheng/pay-gateway/repo/system"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/lihongsheng/payment-sdk/enum/refund"
	"github.com/stretchr/testify/require"
)

func TestTradeStatisticsDeliveryAndScopes(t *testing.T) {
	ctx := t.Context()
	db := testkit.SQLite(t,
		&model.Statistic{},
		&model.TradeStatistic{},
		&model.EventProcessRecord{},
		&model.PaymentOrder{},
		&model.PaymentOrderProduct{},
		&system.Merchant{},
		&model.Application{},
		&model.PaymentAccount{},
	)
	// The upserts depend on the composite keys used by the payment schema.
	require.NoError(t, db.Exec("CREATE UNIQUE INDEX totals ON statistics(app_no,mch_no,statistic_date,statistic_tag,statistic_key)").Error)
	require.NoError(t, db.Exec("CREATE UNIQUE INDEX daily ON trade_statistics(app_no,mch_no,statistic_date,account_no)").Error)
	client, _ := testkit.Redis(t)
	stats := persistence.NewStatistics(db)
	trades := persistence.NewTradeStaticsRepo(db)
	svc := &tradeStatisticsService{
		unit:                persistence.UnitOfWork{DB: db},
		eventRecordRepo:     persistence.NewEventRecordRepo(db),
		statisticsRepo:      stats,
		tradeStatisticsRepo: trades,
		paymentOrderRepo:    persistence.NewPaymentOrderRepo(db, client),
		mchRepo:             admin.NewMchRepo(db),
		appRepo:             persistence.NewApplicationRepo(db, client),
		paymentAccountRepo:  persistence.NewPaymentAccountRepo(db, client),
	}
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	start, end := day.Add(-24*time.Hour), day.Add(24*time.Hour)
	require.NoError(t, db.Create(&model.PaymentOrder{ID: 1, MchNo: "m", AppNo: "app", OrderNo: "o", CreatedAt: day}).Error)
	pay := event.PaymentOrderStatusEvent{
		Base:      event.Base{EventId: "start", EventType: "payment"},
		AppNo:     "app",
		MchNo:     "m",
		AccountNo: "acct",
		Amount:    800,
		CreateAt:  day,
		NewStatus: payment.Status_Pending,
	}
	for i := 0; i < 2; i++ {
		require.NoError(t, svc.HandlePaymentEvent(ctx, &pay, "trade"))
		require.NoError(t, svc.AllOrderStatistics(ctx, &pay, "all"))
		require.NoError(t, svc.MchAllOrderStatistics(ctx, &pay, "mch"))
	}
	pay.EventId = "done"
	pay.OldStatus = payment.Status_Pending
	pay.NewStatus = payment.Status_Success
	require.NoError(t, svc.HandlePaymentEvent(ctx, &pay, "trade"))
	re := event.RefundOrderStatusEvent{
		Base:      event.Base{EventId: "refund", EventType: "refund"},
		AppNo:     "app",
		MchNo:     "m",
		AccountNo: "acct",
		OrderNo:   "o",
		Amount:    200,
		NewStatus: refund.Status_Success,
	}
	require.NoError(t, svc.HandleRefundEvent(ctx, &re, "trade"))
	require.NoError(t, svc.HandleRefundEvent(ctx, &re, "trade"))
	rows, err := trades.Get(ctx, "m", "app", start, end)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.EqualValues(t, 1, rows[0].TotalOrder)
	require.EqualValues(t, 800, rows[0].SuccessAmount)
	require.EqualValues(t, 200, rows[0].RefundAmount)
	record, err := stats.Get(ctx, enum.StatisticsAll, enum.StatisticsAll, enum.StatisticsTag, enum.StatisticsKey, day)
	require.NoError(t, err)
	require.EqualValues(t, 1, record.Statistic)
	for _, merchant := range []string{"", "m"} {
		n, err := svc.GetAllRequestOrder(ctx, merchant, start, end)
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
	}
	q := &dto.MchTradeStatisticRequest{MchNo: "m", AppNo: "app", StartTime: start, EndTime: end}
	count, err := svc.Count(ctx, q)
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	check := func(result []*dto.TradeStatistic, err error) {
		t.Helper()
		require.NoError(t, err)
		require.Len(t, result, 1)
		require.EqualValues(t, 800, result[0].SuccessAmount)
		require.EqualValues(t, 200, result[0].RefundAmount)
	}
	check(svc.CountGroup(ctx, start, end))
	check(svc.CountGroupMch(ctx, "m", start, end))
	check(svc.CountGroupMchApp(ctx, "m", "app", start, end))
	check(svc.CountGroupMchAppAccount(ctx, "m", "app", start, end))
	check(svc.SearchDashboard(ctx, q))
	other, err := svc.CountGroupMch(ctx, "other", start, end)
	require.NoError(t, err)
	require.Empty(t, other)
}

func TestRouterStatisticWritesAndCache(t *testing.T) {
	db, sql := testkit.MySQL(t)
	client, cache := testkit.Redis(t)
	store := persistence.NewRouterRepo(db, client)
	svc := NewRouterStatisticsService(store)
	ctx := t.Context()
	day := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	const write = "INSERT INTO .router_account_statistics. .*ON DUPLICATE KEY UPDATE"
	sql.ExpectBegin()
	sql.ExpectExec("INSERT INTO .event_process_record.").WillReturnResult(sqlmock.NewResult(1, 1))
	sql.ExpectExec(write).WillReturnResult(sqlmock.NewResult(2, 1))
	sql.ExpectCommit()
	pay := &event.PaymentOrderStatusEvent{
		Base:      event.Base{EventId: "paid", EventType: "payment"},
		NewStatus: payment.Status_Success,
		AppNo:     "app",
		AccountNo: "acct",
		Amount:    500,
		CreateAt:  day,
	}
	require.NoError(t, svc.HandlePaymentEvent(ctx, pay))
	sql.ExpectBegin()
	sql.ExpectExec(write).WillReturnResult(sqlmock.NewResult(2, 1))
	sql.ExpectCommit()
	sql.ExpectQuery("SELECT .* FROM .router_account_statistics. WHERE app_no = .* and statistic_date = ").
		WithArgs("app", "2026-01-05").
		WillReturnRows(sqlmock.NewRows([]string{"app_no", "account_no", "user_limit"}).AddRow("app", "acct", 1))
	require.NoError(t, svc.HandleUserLimitEvent(ctx, &event.UserLoginLimitEvent{
		AppNo:     "app",
		AccountNo: "acct",
		UserLimit: true,
		CreateAt:  day,
	}))
	require.NotEmpty(t, cache.Keys())
	rows, err := store.GetAppRouterStatisticFromCache(ctx, "app", day)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.EqualValues(t, 1, rows[0].UserLimit)
	sql.ExpectBegin()
	sql.ExpectExec("DELETE FROM .router_account_statistics. WHERE statistic_date < ").
		WithArgs("2026-01-05").WillReturnResult(sqlmock.NewResult(0, 1))
	sql.ExpectCommit()
	require.NoError(t, store.DeleteByDate(ctx, day))
}
