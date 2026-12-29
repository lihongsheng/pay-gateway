package application

import (
	"context"
	"testing"
	"time"

	systemEnum "github.com/lihongsheng/pay-gateway/enum"
	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/model/system"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/infrastructure/persistence"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	admin "github.com/lihongsheng/pay-gateway/repo/system"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/lihongsheng/payment-sdk/enum/refund"
	"github.com/stretchr/testify/require"
)

type statusStore struct {
	repo.ApplicationRepo
	updates int
}

func (s *statusStore) Get(context.Context, int64) (*model.Application, error) {
	return &model.Application{MchNo: "m", AppNo: "a"}, nil
}

func (s *statusStore) ChangeStatus(context.Context, int64, enum.MchStatus) error {
	s.updates++
	return context.Canceled
}

type refreshFailure struct{ *accountStub }

func (s refreshFailure) RefreshAppAccountsCache(context.Context, string, string) error {
	s.refreshed = true
	return context.DeadlineExceeded
}

// 商户归属必须在写入前校验。提交之后缓存刷新失败，应向调用方返回错误且不能重复提交。
func TestMerchantGuardsAndRefreshFailure(t *testing.T) {
	ctx := t.Context()
	store := &statusStore{}
	apps := NewApplicationService(store, merchantLookup{})
	_, err := apps.Save(ctx, &dto.ApplicationCreateRequest{})
	require.ErrorContains(t, err, "商户编号")
	foreign := NewApplicationService(store, merchantStub{})
	user := &dto.User{UserType: systemEnum.SystemTypeMch, HaveMchNo: "other"}
	require.ErrorContains(t, foreign.ChangeStatus(ctx, 1, enum.Status_Up, user), "无权限")
	require.Zero(t, store.updates)
	user.HaveMchNo = "m"
	require.ErrorIs(t, apps.ChangeStatus(ctx, 1, enum.Status_Up, user), context.Canceled)
	require.Equal(t, 1, store.updates)
	app, tx, account := &appStub{}, &accountTx{}, &accountStub{}
	svc := NewPaymentAccountService(app, merchantLookup{}, refreshFailure{account}, tx, channelStub{})
	req := &dto.PaymentAccountCreateRequest{Name: "account", MchNo: "other", AppNo: "a", Channel: "Wechat", ChannelConfig: "{}", PaymentMethod: []dto.PaymentMethod{{Method: "Wechat", Product: "APP"}}}
	require.ErrorContains(t, svc.Save(ctx, req), "无效商户")
	require.False(t, tx.committed)
	require.False(t, app.updated)
	req.MchNo = "m"
	require.ErrorIs(t, svc.Save(ctx, req), context.DeadlineExceeded)
	require.True(t, tx.committed)
	require.True(t, app.updated)
	require.True(t, account.refreshed)
}

type unavailableBalance struct{ repo.RefundRepo }

func (unavailableBalance) CountAmount(context.Context, string, string, string, []refund.Status) (int64, error) {
	return 0, context.DeadlineExceeded
}

// 无法读取已退金额时不能按全额可退处理。待支付订单在查询余额前就应拒绝。
func TestAvailableRefundAmountReadFailures(t *testing.T) {
	orders := &walletOrders{row: &entity.PaymentOrder{Status: payment.Status_Pending, PaymentAmount: 500}}
	svc := NewTradeRefundService(orders, unavailableBalance{}, nil, nil, nil, nil)
	for _, status := range []payment.Status{payment.Status_Pending, payment.Status_Success, payment.Status_Refund} {
		orders.row.Status = status
		amount, err := svc.AvailableRefundAmount(t.Context(), "m", "a", "o")
		require.Zero(t, amount)
		if status == payment.Status_Pending {
			require.ErrorContains(t, err, "不可退款")
		} else {
			require.ErrorIs(t, err, context.DeadlineExceeded)
		}
	}
}

type dailyTotals struct{ repo.TradeStaticsRepo }

func (dailyTotals) CountGroupMchAppAccount(_ context.Context, m, a string, start, end time.Time) ([]*model.TradeStatistic, error) {
	return []*model.TradeStatistic{{MchNo: m, AppNo: a, AccountNo: "acct", StatisticDate: start}, {MchNo: m, AppNo: a, AccountNo: "acct", StatisticDate: end}}, nil
}

type absentTotal struct{ repo.Statistics }

func (absentTotal) CountGroupMch(context.Context, string, string, string, string, time.Time, time.Time) (*model.Statistic, error) {
	return nil, repo.ErrNotFound
}

// 统计按天返回，多个日期可复用同一个商户、应用和收单账户。任一关联查询失败都不能输出部分报表。
func TestDailyStatisticsNameLookup(t *testing.T) {
	ctx := t.Context()
	db := testkit.SQLite(t)
	client, _ := testkit.Redis(t)
	svc := NewTradeStatisticsService(nil, admin.NewMchRepo(db), persistence.NewApplicationRepo(db, client), persistence.NewPaymentAccountRepo(db, client), nil, dailyTotals{}, nil, absentTotal{})
	now := time.Now()
	start := now.Add(-24 * time.Hour)
	total, err := svc.GetAllRequestOrder(ctx, "m", start, now)
	require.NoError(t, err)
	require.Zero(t, total)
	for _, row := range []any{
		&system.Merchant{MchNo: "m", MchName: "Shop"},
		&model.Application{ID: 1, AppNo: "a", AppName: "App", MchNo: "m"},
		&model.PaymentAccount{ID: 1, AccountNo: "acct", Name: "Wallet", AppNo: "a", MchNo: "m"},
	} {
		partial, err := svc.CountGroupMchAppAccount(ctx, "m", "a", start, now)
		require.ErrorContains(t, err, "no such table")
		require.Nil(t, partial)
		require.NoError(t, db.AutoMigrate(row))
		require.NoError(t, db.Create(row).Error)
	}
	rows, err := svc.CountGroupMchAppAccount(ctx, "m", "a", start, now)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	for _, row := range rows {
		require.Equal(t, "Shop", row.MchName)
		require.Equal(t, "App", row.AppName)
		require.Equal(t, "Wallet", row.AccountName)
	}
}

type routeCacheFailure struct {
	repo.RouterRepo
	saved     *model.RouterAccountStatistic
	refreshes int
}

func (r *routeCacheFailure) Save(_ context.Context, row *model.RouterAccountStatistic) error {
	r.saved = row
	return nil
}

func (r *routeCacheFailure) UpdateCache(context.Context, string, time.Time) error {
	r.refreshes++
	return context.Canceled
}

// 限制已持久化时缓存刷新失败不能触发重复累计。
func TestUserLimitCacheFailureAfterSave(t *testing.T) {
	store := &routeCacheFailure{}
	svc := NewRouterStatisticsService(store)
	require.NoError(t, svc.HandleUserLimitEvent(t.Context(), &event.UserLoginLimitEvent{UserLimit: true, AppNo: "a", AccountNo: "acct"}))
	require.Equal(t, 1, store.refreshes)
	require.EqualValues(t, 1, store.saved.UserLimit)
	require.Equal(t, "acct", store.saved.AccountNo)
}
