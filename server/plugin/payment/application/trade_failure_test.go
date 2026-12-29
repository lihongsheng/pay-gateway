package application

import (
	"context"
	"testing"
	"time"

	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/model/system"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/errors"
	"github.com/lihongsheng/pay-gateway/plugin/payment/infrastructure/persistence"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	admin "github.com/lihongsheng/pay-gateway/repo/system"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/lihongsheng/payment-sdk/enum/refund"
	"github.com/stretchr/testify/require"
)

// 模拟关联表或关联记录缺失，检查交易详情能否正确报告失败。
func TestTradeSearchAndDetailFailures(t *testing.T) {
	ctx := t.Context()
	db := testkit.SQLite(t)
	client, _ := testkit.Redis(t)
	payments := persistence.NewPaymentOrderRepo(db, client)
	refunds := persistence.NewRefundRepo(db, client)
	apps := persistence.NewApplicationRepo(db, client)
	accounts := persistence.NewPaymentAccountRepo(db, client)
	merchants := admin.NewMchRepo(db)
	p := NewTradeOrderService(payments, merchants, apps, accounts)
	r := NewTradeRefundService(payments, refunds, apps, merchants, accounts, nil)
	_, err := p.Detail(ctx, "", "a", "o")
	require.ErrorContains(t, err, "参数")
	_, err = r.Detail(ctx, "m", "a", "")
	require.ErrorContains(t, err, "参数")
	_, err = r.AvailableRefundAmount(ctx, "m", "a", "o")
	require.Error(t, err)
	now := time.Now()
	for _, start := range []time.Time{{}, now.Add(-time.Hour)} {
		q := &dto.TradeSearchRequest{StartTime: start, EndTime: now, MchNo: "m"}
		_, err = p.Search(ctx, q)
		require.Error(t, err)
		_, err = p.Count(ctx, q)
		require.Error(t, err)
		rq := &dto.RefundSearchRequest{StartTime: start, EndTime: now, MchNo: "m"}
		_, err = r.Search(ctx, rq)
		require.Error(t, err)
		_, err = r.Count(ctx, rq)
		require.Error(t, err)
	}
	require.NoError(t, db.AutoMigrate(&model.PaymentOrder{}, &model.PaymentOrderProduct{}, &model.RefundOrder{}))
	// 没有交易时无需查关联表。这里商户、应用、账户表还未创建，可检测多余的查询。
	search := &dto.TradeSearchRequest{MchNo: "m", StartTime: now.Add(-time.Hour), EndTime: now.Add(time.Hour)}
	page, err := p.Search(ctx, search)
	require.NoError(t, err)
	require.Empty(t, page)
	refundPage, err := r.Search(ctx, &dto.RefundSearchRequest{MchNo: "m", StartTime: search.StartTime, EndTime: search.EndTime})
	require.NoError(t, err)
	require.Empty(t, refundPage)
	_, err = p.Detail(ctx, "m", "a", "o")
	require.Error(t, err)
	_, err = r.Detail(ctx, "m", "a", "rt")
	require.Error(t, err)
	require.NoError(t, db.Create(&model.PaymentOrder{ID: 1, MchNo: "m", AppNo: "a", OrderNo: "o", PaymentAccountNo: "n", CreatedAt: now}).Error)
	require.NoError(t, db.Create(&model.RefundOrder{ID: 1, MchNo: "m", AppNo: "a", RefundTradeNo: "rt", PaymentAccountNo: "n"}).Error)
	_, err = p.Search(ctx, search)
	require.ErrorContains(t, err, "no such table")
	// 依次建表和插入数据，分别验证查询失败与记录缺失两种情况。
	check := func(want string) {
		t.Helper()
		_, err := p.Detail(ctx, "m", "a", "o")
		require.ErrorContains(t, err, want)
		_, err = r.Detail(ctx, "m", "a", "rt")
		require.ErrorContains(t, err, want)
	}
	check("no such table")
	require.NoError(t, db.AutoMigrate(&system.Merchant{}))
	check("商户不存在")
	require.NoError(t, db.Create(&system.Merchant{MchNo: "m", MchName: "Shop"}).Error)
	check("no such table")
	require.NoError(t, db.AutoMigrate(&model.Application{}))
	check("应用不存在")
	require.NoError(t, db.Create(&model.Application{ID: 1, MchNo: "m", AppNo: "a"}).Error)
	check("no such table")
	require.NoError(t, db.AutoMigrate(&model.PaymentAccount{}))
	require.NoError(t, db.Create(&model.PaymentAccount{ID: 1, AccountNo: "n", Name: "acct"}).Error)
	page, err = p.Search(ctx, search)
	require.NoError(t, err)
	require.Len(t, page, 1)
	require.Equal(t, "acct", page[0].AccountName)
	_, err = p.Detail(ctx, "m", "a", "o")
	require.NoError(t, err)
	_, err = r.Detail(ctx, "m", "a", "rt")
	require.NoError(t, err)
}

// 后台退款必须校验商户归属，渠道拒绝或异常时不能向操作员报告成功。
func TestAdminRefundGuards(t *testing.T) {
	ref := &publicRefunds{}
	svc := NewTradeRefundService(nil, nil, appLookup{merchant: "m"}, nil, nil, ref)
	for _, tc := range []struct {
		app, mch string
		status   refund.Status
		failure  error
		want     string
	}{
		{"unknown", "m", 0, nil, "not found"},
		{"app", "other", 0, nil, "商户号不匹配"},
		{"app", "m", 0, context.DeadlineExceeded, "deadline exceeded"},
		{"app", "m", refund.Status_Failed, nil, "退款失败"},
		{"app", "m", refund.Status_Abnormal, nil, "退款失败"},
		{"app", "m", refund.Status_Pending, nil, ""},
	} {
		ref.err = tc.failure
		ref.row = model.RefundOrder{Status: int64(tc.status)}
		got, err := svc.Refund(t.Context(), &dto.Refund{AppNo: tc.app, MchNo: tc.mch, Amount: 100, Reason: "return", OrderNo: "o"})
		if tc.want != "" {
			require.ErrorContains(t, err, tc.want)
			continue
		}
		require.NoError(t, err)
		require.EqualValues(t, 100, got.Amount.Total)
		require.Equal(t, tc.status, got.Status)
	}
}

// 区分非法时间范围、查询失败和正常的零条数据，防止大盘在数据库故障时显示空报表。
func TestStatisticsInvalidEmptyAndUnavailable(t *testing.T) {
	ctx := t.Context()
	db := testkit.SQLite(t)
	svc := tradeStatisticsService{tradeStatisticsRepo: persistence.NewTradeStaticsRepo(db), statisticsRepo: persistence.NewStatistics(db)}
	now := time.Now()
	_, err := svc.GetAllRequestOrder(ctx, "m", now, now)
	require.Error(t, err)
	_, err = svc.Count(ctx, &dto.MchTradeStatisticRequest{})
	require.Error(t, err)
	_, err = svc.CountGroupMch(ctx, "", now, now)
	require.ErrorContains(t, err, "mchNo")
	_, err = svc.CountGroupMchApp(ctx, "", "a", now, now)
	require.ErrorContains(t, err, "mchNo")
	_, err = svc.CountGroupMchApp(ctx, "m", "", now, now)
	require.ErrorContains(t, err, "appNo")
	for _, mode := range []string{"invalid", "offline", "empty"} {
		start := now.Add(-time.Hour)
		if mode == "invalid" {
			start = time.Time{}
		}
		if mode == "empty" {
			require.NoError(t, db.AutoMigrate(&model.TradeStatistic{}))
		}
		check := func(rows []*dto.TradeStatistic, err error) {
			t.Helper()
			require.Empty(t, rows)
			if mode == "empty" {
				require.NoError(t, err)
				require.NotNil(t, rows)
			} else if mode == "invalid" {
				require.ErrorContains(t, err, "time")
			} else {
				require.ErrorContains(t, err, "no such table")
			}
		}
		check(svc.SearchDashboard(ctx, &dto.MchTradeStatisticRequest{StartTime: start, EndTime: now}))
		check(svc.CountGroup(ctx, start, now))
		check(svc.CountGroupMch(ctx, "m", start, now))
		check(svc.CountGroupMchApp(ctx, "m", "a", start, now))
		if mode != "invalid" {
			check(svc.CountGroupMchAppAccount(ctx, "m", "a", start, now))
		}
	}
}

// 去重记录写入失败时终止统计。已计入总量的待支付订单转为失败时，只增加失败数。
func TestStatisticsStatusTransitionsAndFailedDedupWrite(t *testing.T) {
	ctx := t.Context()
	db := testkit.SQLite(t, &model.PaymentOrder{})
	client, _ := testkit.Redis(t)
	svc := tradeStatisticsService{unit: persistence.UnitOfWork{DB: db}, eventRecordRepo: persistence.NewEventRecordRepo(db), paymentOrderRepo: persistence.NewPaymentOrderRepo(db, client)}
	e := &event.PaymentOrderStatusEvent{NewStatus: payment.Status_Pending, Amount: 90}
	for _, handle := range []func(context.Context, *event.PaymentOrderStatusEvent, string) error{svc.AllOrderStatistics, svc.MchAllOrderStatistics, svc.HandlePaymentEvent} {
		require.ErrorContains(t, handle(ctx, e, "consumer"), "no such table")
		require.NoError(t, handle(ctx, &event.PaymentOrderStatusEvent{}, "consumer"))
		require.NoError(t, handle(ctx, &event.PaymentOrderStatusEvent{OldStatus: payment.Status_Pending, NewStatus: payment.Status_Failed}, "consumer"))
	}
	re := &event.RefundOrderStatusEvent{AppNo: "a", MchNo: "m", OrderNo: "o"}
	require.NoError(t, svc.HandleRefundEvent(ctx, re, "consumer"))
	re.NewStatus = refund.Status_Success
	require.Error(t, svc.HandleRefundEvent(ctx, re, "consumer"))
	require.NoError(t, db.Create(&model.PaymentOrder{ID: 1, MchNo: "m", AppNo: "a", OrderNo: "o"}).Error)
	require.ErrorContains(t, svc.HandleRefundEvent(ctx, re, "consumer"), "no such table")
	route := routerStatisticsService{}
	require.NoError(t, route.HandlePaymentEvent(ctx, &event.PaymentOrderStatusEvent{}))
	require.NoError(t, route.HandleUserLimitEvent(ctx, &event.UserLoginLimitEvent{}))
	require.EqualValues(t, 1, route.buildStatistic(e).TotalRequests)
	e.NewStatus = payment.Status_Failed
	e.ErrCode = errors.ErrPaymentLimit
	for _, old := range []payment.Status{payment.Status_Created, payment.Status_TempFailed, payment.Status_Pending} {
		e.OldStatus = old
		counts := route.buildStatistic(e)
		require.EqualValues(t, 1, counts.PaymentLimit)
		require.EqualValues(t, 1, counts.FailureRequests)
		trade := svc.buildPaymentTradeStatistic(e)
		if old == payment.Status_Pending {
			require.Zero(t, counts.TotalRequests)
			require.Nil(t, trade)
		} else {
			require.EqualValues(t, 1, counts.TotalRequests)
			require.EqualValues(t, 90, trade.TotalAmount)
		}
	}
}
