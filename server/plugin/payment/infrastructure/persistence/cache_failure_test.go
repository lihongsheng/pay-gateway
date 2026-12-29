package persistence

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 故意让缓存失效操作失败，确认数据库中的账户版本也随事务回滚。
func TestApplicationCacheVersionTransaction(t *testing.T) {
	ctx := t.Context()
	db := testkit.SQLite(t, &model.Application{})
	client, cache := testkit.Redis(t)
	apps := NewApplicationRepo(db, client)
	unit := UnitOfWork{DB: db}
	_, err := apps.Save(ctx, &dto.ApplicationCreateRequest{})
	require.Error(t, err)
	_, err = apps.Save(ctx, &dto.ApplicationCreateRequest{ID: 42, MchNo: "m", AppName: "missing"})
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	require.NoError(t, db.Create(&model.Application{ID: 1, AppNo: "a", MchNo: "m"}).Error)
	key := fmt.Sprintf(enum.ApplicationInfoCacheKeys, "a")
	require.NoError(t, cache.Set(key, `{"id":1,"app_no":"a","app_name":"cached"}`))
	got, err := apps.GetByAppNoFormCache(ctx, "a")
	require.NoError(t, err)
	require.Equal(t, "cached", got.AppName)
	require.NoError(t, cache.Set(key, "{"))
	_, err = apps.GetByAppNoFormCache(ctx, "a")
	require.Error(t, err)
	for _, tc := range []struct{ app, version string }{{"missing", "v1"}, {"a", "v1"}} {
		err = unit.Within(ctx, func(tx context.Context) error { return apps.UpdateApplicationAccountVersion(tx, tc.app, tc.version) })
		if tc.app == "missing" {
			require.ErrorIs(t, err, gorm.ErrRecordNotFound)
			require.True(t, cache.Exists(key))
			continue
		}
		require.NoError(t, err)
		require.False(t, cache.Exists(key))
	}
	got, err = apps.GetByAppNo(ctx, "a")
	require.NoError(t, err)
	require.Equal(t, "v1", got.AccountVersion)
	_, err = apps.GetByAppNoFormCache(ctx, "missing")
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	_, err = apps.GetAppByNoAndMchNoCache(ctx, "a", "other")
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	require.NoError(t, apps.DelAllAppCacheKeys(ctx, "empty"))
	cache.SetError("ERR unavailable")
	require.ErrorContains(t, apps.DelAllAppCacheKeys(ctx, "m"), "unavailable")
	require.ErrorContains(t, apps.DelAppCache(ctx, "a", "m"), "unavailable")
	err = unit.Within(ctx, func(tx context.Context) error { return apps.UpdateApplicationAccountVersion(tx, "a", "v2") })
	require.Error(t, err)
	got, err = apps.GetByAppNo(ctx, "a")
	require.NoError(t, err)
	require.Equal(t, "v1", got.AccountVersion)
}

// 空结果仅短暂缓存，正常统计使用配置的有效期。缓存故障时保留回源查询的错误。
func TestRouteCacheMissTTLAndReadFailure(t *testing.T) {
	ctx := t.Context()
	db, mock := testkit.MySQL(t)
	client, cache := testkit.Redis(t)
	routes := NewRouterRepo(db, client)
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	key := fmt.Sprintf(enum.RouterStatisticCacheKeys, "a", "2026-01-02")
	query := func() *sqlmock.ExpectedQuery {
		return mock.ExpectQuery("SELECT .*statistic_date").WithArgs("a", "2026-01-02")
	}
	query().WillReturnRows(sqlmock.NewRows([]string{"account_no"}))
	rows, err := routes.GetAppRouterStatisticFromCache(ctx, "a", now)
	require.NoError(t, err)
	require.Empty(t, rows)
	require.Equal(t, time.Second, cache.TTL(key))
	// 推进模拟 Redis 的时钟，使空结果过期，无需依赖真实等待时间。
	cache.FastForward(time.Second)
	query().WillReturnRows(sqlmock.NewRows([]string{"account_no"}).AddRow("one"))
	rows, err = routes.GetAppRouterStatisticFromCache(ctx, "a", now)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, enum.RouterStatisticCacheExpire, cache.TTL(key))
	query().WillReturnRows(sqlmock.NewRows([]string{"account_no"}).AddRow("two"))
	require.NoError(t, routes.UpdateCache(ctx, "a", now))
	rows, err = routes.GetAppRouterStatisticFromCache(ctx, "a", now)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "two", rows[0].AccountNo)
	cache.SetError("ERR unavailable")
	query().WillReturnError(context.DeadlineExceeded)
	_, err = routes.GetAppRouterStatisticFromCache(ctx, "a", now)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	query().WillReturnError(context.DeadlineExceeded)
	require.ErrorIs(t, routes.UpdateCache(ctx, "a", now), context.DeadlineExceeded)
}

// 数据库不可用时，同版本可以读取本地缓存，新版本不能回退到旧账户列表。
func TestAccountReadsAfterDatabaseFailure(t *testing.T) {
	ctx := t.Context()
	db := testkit.SQLite(t, &model.PaymentAccount{}, &model.PaymentMethod{})
	client, cache := testkit.Redis(t)
	accounts := NewPaymentAccountRepo(db, client)
	require.NoError(t, db.Create(&model.PaymentAccount{ID: 1, AppNo: "a", AccountNo: "n", Status: 1}).Error)
	list, err := accounts.GetByAppNo(ctx, "a", []enum.MchStatus{1})
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.NoError(t, accounts.RefreshAppAccountsCache(ctx, "a", "v1"))
	require.NoError(t, db.Migrator().DropTable(&model.PaymentMethod{}))
	_, err = accounts.GetByAccountNoFormCache(ctx, "n")
	require.Error(t, err)
	require.NoError(t, db.Migrator().DropTable(&model.PaymentAccount{}))
	require.NoError(t, accounts.RefreshAppAccountsCache(ctx, "a", "v1"))
	list, err = accounts.GetByAppNoFormCache(ctx, "a", "v1")
	require.NoError(t, err)
	require.Len(t, list, 1)
	for _, version := range []string{"", "v2"} {
		_, err = accounts.GetByAppNoFormCache(ctx, "a", version)
		require.Error(t, err)
	}
	_, err = accounts.GetOnlyAccountNo(ctx, []string{"n"})
	require.Error(t, err)
	_, err = accounts.GetOnlyAppNO(ctx, []string{"a"})
	require.Error(t, err)
	_, err = accounts.GetFormCache(ctx, 1)
	require.Error(t, err)
	_, err = accounts.GetByAccountNoFormCache(ctx, "n")
	require.Error(t, err)
	for _, key := range []string{fmt.Sprintf(enum.AccountIDCacheKeys, 1), fmt.Sprintf(enum.AccountNoCacheKeys, "n")} {
		require.NoError(t, cache.Set(key, `{"app_no":"a","account_no":"n"}`))
	}
	byID, err := accounts.GetFormCache(ctx, 1)
	require.NoError(t, err)
	byNo, err := accounts.GetByAccountNoFormCache(ctx, "n")
	require.NoError(t, err)
	require.Equal(t, byID, byNo)
	require.Equal(t, "a", byNo.AppNo)
}
