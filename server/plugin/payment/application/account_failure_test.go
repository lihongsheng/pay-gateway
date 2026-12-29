package application

import (
	"testing"

	"github.com/lihongsheng/pay-gateway/enum"
	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/infrastructure"
	"github.com/lihongsheng/pay-gateway/plugin/payment/infrastructure/persistence"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/driver/iface"
	"github.com/stretchr/testify/require"
)

// 分别模拟应用缺失、商户失效和渠道不可用，确认错误不会被当作空账户列表返回。
func TestDirectoryScopeAndChannelAvailability(t *testing.T) {
	ctx := t.Context()
	db := testkit.SQLite(t, &model.Application{})
	client, _ := testkit.Redis(t)
	apps := persistence.NewApplicationRepo(db, client)
	accounts := persistence.NewPaymentAccountRepo(db, client)
	svc := &paymentAccountService{appRepo: apps, mchRepo: merchantLookup{}, paymentAccountRepo: accounts, channels: infrastructure.Channels{}}
	user := &dto.User{UserType: enum.SystemTypeMch, HaveMchNo: "m"}
	appSvc := NewApplicationService(apps, merchantLookup{})
	_, err := appSvc.Get(ctx, "unknown")
	require.Error(t, err)
	_, err = appSvc.Save(ctx, &dto.ApplicationCreateRequest{AppName: "name", MchNo: "unknown"})
	require.ErrorContains(t, err, "商户不存在")
	require.Error(t, appSvc.ChangeStatus(ctx, 1, 1, user))
	require.NoError(t, db.Create(&model.Application{ID: 1, MchNo: "m", AppNo: "app"}).Error)
	require.NoError(t, db.Create(&model.Application{ID: 2, MchNo: "orphan", AppNo: "foreign"}).Error)
	require.ErrorContains(t, appSvc.ChangeStatus(ctx, 1, 1, &dto.User{UserType: enum.SystemTypeMch, HaveMchNo: "unknown"}), "商户不存在")
	for _, app := range []string{"missing", "foreign", "app"} {
		_, err = svc.GetAccountByAppNo(ctx, app)
		require.Error(t, err)
		_, err = svc.GetApplicationAccount(ctx, app, user)
		require.Error(t, err)
	}
	require.NoError(t, db.AutoMigrate(&model.PaymentAccount{}, &model.PaymentMethod{}))
	for i, row := range []struct{ app, mch string }{{"app", "m"}, {"foreign", "orphan"}, {"missing", "m"}} {
		require.NoError(t, db.Create(&model.PaymentAccount{ID: int64(i + 1), AppNo: row.app, AccountNo: row.app, MchNo: row.mch, Channel: "unknown"}).Error)
	}
	_, err = svc.Get(ctx, 999)
	require.Error(t, err)
	_, err = svc.Get(ctx, 2)
	require.ErrorIs(t, err, repo.ErrNotFound)
	_, err = svc.GetByAccountNo(ctx, "foreign")
	require.ErrorIs(t, err, repo.ErrNotFound)
	_, err = svc.GetByAccountNo(ctx, "missing")
	require.Error(t, err)
	_, err = svc.GetAccountByAppNo(ctx, "app")
	require.Error(t, err)
	_, err = svc.GetPaymentProduct("unknown")
	require.Error(t, err)
	rows, err := svc.GetApplicationAccount(ctx, "app", user)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "app", rows[0].AccountNo)
	require.Error(t, svc.Save(ctx, &dto.PaymentAccountCreateRequest{}))
	req := &dto.PaymentAccountCreateRequest{Name: "name", AppNo: "app", Channel: "unknown", ChannelConfig: "{}", PaymentMethod: []dto.PaymentMethod{{}}}
	require.Error(t, svc.Save(ctx, req))
	svc.channels = channelStub{}
	for _, app := range []string{"missing", "foreign"} {
		req.AppNo = app
		req.MchNo = ""
		require.Error(t, svc.Save(ctx, req))
	}
}

// 多个支付方式可能共用 APP 等产品名，已选状态必须同时匹配方式和产品。
func TestPaymentMethodSelectionMatchesProductsWithinMethod(t *testing.T) {
	methods := []iface.PaymentMethod{
		{Method: "Wechat", Product: []iface.PaymentProduct{{Product: "APP"}, {Product: "H5"}, {Product: "JSAPI"}}},
		{Method: "Alipay", Product: []iface.PaymentProduct{{Product: "APP"}}},
	}
	got := BuildPaymentMethod(methods, []entity.PaymentMethod{{Method: "Wechat", Product: "APP"}, {Method: "Wechat", Product: "JSAPI"}})
	require.True(t, got[0].Product[0].Used)
	require.False(t, got[0].Product[1].Used)
	require.True(t, got[0].Product[2].Used)
	require.False(t, got[1].Product[0].Used)
}
