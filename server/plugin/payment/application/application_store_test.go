package application

import (
	"context"
	"testing"

	"github.com/lihongsheng/pay-gateway/enum"
	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/infrastructure"
	"github.com/lihongsheng/pay-gateway/plugin/payment/infrastructure/persistence"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/stretchr/testify/require"
)

func TestApplicationStatusAndCache(t *testing.T) {
	ctx := t.Context()
	db := testkit.SQLite(t, &model.Application{}, &model.Merchant{})
	redis, cache := testkit.Redis(t)
	apps := persistence.NewApplicationRepo(db, redis)
	svc := NewApplicationService(apps, merchantLookup{})
	_, err := svc.Save(ctx, nil)
	require.Error(t, err)
	require.NoError(t, db.Create(&model.Application{ID: 1, AppNo: "app", MchNo: "m", Status: 1}).Error)
	require.NoError(t, db.Create(&model.Merchant{ID: 1, MchNo: "m", MchName: "store"}).Error)
	app, err := svc.Save(ctx, &dto.ApplicationCreateRequest{ID: 1, AppName: "Shop", MchNo: "m", Status: 1})
	require.NoError(t, err)
	require.Equal(t, "app", app.AppNo)
	query := &dto.ApplicationQueryRequest{MchNo: "m"}
	rows, err := svc.Search(ctx, query)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	n, err := svc.Count(ctx, &dto.ApplicationQueryRequest{MchNo: "other"})
	require.NoError(t, err)
	require.Zero(t, n)
	got, err := svc.Get(ctx, "app")
	require.NoError(t, err)
	require.Equal(t, "Shop", got.AppName)
	directory, err := (persistence.RiskData{DB: db}).Applications(ctx)
	require.NoError(t, err)
	require.Len(t, directory, 1)
	require.Equal(t, "m", directory[0].Merchant)
	require.Equal(t, "app", directory[0].App)
	info, err := apps.GetAppByNoAndMchNoCache(ctx, "app", "m")
	require.NoError(t, err)
	require.Equal(t, "store", info.MchInfo.MchName)
	_, err = apps.GetAppByNoAndMchNoCache(ctx, "app", "other")
	require.Error(t, err)
	keys, err := apps.GetAllAppCacheKeys(ctx, "m")
	require.NoError(t, err)
	require.Len(t, keys, 1)
	require.True(t, cache.Exists(keys[0]))
	require.NoError(t, apps.DelAllAppCacheKeys(ctx, "m"))
	require.False(t, cache.Exists(keys[0]))
	user := &dto.User{UserType: enum.SystemTypeMch}
	require.Error(t, svc.ChangeStatus(ctx, 1, 2, user))
	user.HaveMchNo = "m"
	require.NoError(t, svc.ChangeStatus(ctx, 1, 2, user))
	got, err = apps.GetByAppNo(ctx, "app")
	require.NoError(t, err)
	require.EqualValues(t, 2, got.Status)
	unit := persistence.UnitOfWork{DB: db}
	require.Error(t, apps.UpdateApplicationAccountVersion(ctx, "app", "v2"))
	err = unit.Within(ctx, func(tx context.Context) error { return apps.UpdateApplicationAccountVersion(tx, "app", "") })
	require.ErrorContains(t, err, "version")
}

func TestPaymentAccountDirectory(t *testing.T) {
	ctx := t.Context()
	db := testkit.SQLite(t, &model.PaymentAccount{}, &model.PaymentMethod{})
	client, _ := testkit.Redis(t)
	store := persistence.NewPaymentAccountRepo(db, client)
	require.Error(t, store.Save(ctx, &dto.PaymentAccountCreateRequest{}))
	account := &model.PaymentAccount{ID: 5, AppNo: "app", MchNo: "m", AccountNo: "account", Channel: "Alipay", Status: 1}
	require.NoError(t, db.Create(account).Error)
	svc := NewPaymentAccountService(appLookup{merchant: "m"}, merchantLookup{}, store, nil, infrastructure.Channels{})
	restricted := &paymentAccountService{appRepo: appLookup{merchant: "m"}, mchRepo: merchantLookup{}, paymentAccountRepo: store}
	_, err := restricted.GetApplicationAccount(ctx, "app", &dto.User{UserType: enum.SystemTypeMch, HaveMchNo: "other"})
	require.Error(t, err)
	detail, err := svc.Get(ctx, 5)
	require.NoError(t, err)
	require.Equal(t, "app", detail.AppNo)
	accounts, err := svc.GetAccountByAppNo(ctx, "app")
	require.NoError(t, err)
	require.Len(t, accounts, 1)
	options, err := svc.GetApplicationChannelConfig(ctx, "app")
	require.NoError(t, err)
	require.NotEmpty(t, options)
	products, err := svc.GetPaymentProduct(account.Channel)
	require.NoError(t, err)
	require.NotEmpty(t, products)
	got, err := svc.GetByAccountNo(ctx, "account")
	require.NoError(t, err)
	require.EqualValues(t, 5, got.ID)
	rows, err := store.GetOnlyAppNO(ctx, []string{"other"})
	require.NoError(t, err)
	require.Empty(t, rows)
	rows, err = store.GetOnlyAccountNo(ctx, []string{"account"})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.NoError(t, store.RefreshAppAccountsCache(ctx, "app", "v1"))
	require.NoError(t, store.SetPayValidateSuccess(ctx, "account"))
	for _, tc := range []struct {
		version   string
		validated int
	}{{"v1", 0}, {"v2", 1}} {
		cached, err := store.GetByAppNoFormCache(ctx, "app", tc.version)
		require.NoError(t, err)
		require.Len(t, cached, 1)
		require.EqualValues(t, tc.validated, cached[0].ValidateStatus)
	}
}
