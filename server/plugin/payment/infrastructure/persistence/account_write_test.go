package persistence

import (
	"context"
	"testing"

	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 先主动回滚再提交同一组变更，核对账户信息与支付方式的原子更新。
func TestAccountMethodReplacementAndRollback(t *testing.T) {
	ctx := t.Context()
	db := testkit.SQLite(t, &model.PaymentAccount{}, &model.PaymentMethod{})
	client, _ := testkit.Redis(t)
	accounts := NewPaymentAccountRepo(db, client)
	unit := UnitOfWork{DB: db}
	require.NoError(t, db.Create(&model.PaymentAccount{ID: 5, MchNo: "m", AppNo: "app", AccountNo: "acct", Status: int64(enum.Status_Up)}).Error)
	for i, p := range []string{"JSAPI", "APP"} {
		require.NoError(t, db.Create(&model.PaymentMethod{ID: int64(i + 1), PaymentAccountID: 5, PaymentMethod: "Wechat", PaymentProduct: p}).Error)
	}
	req := &dto.PaymentAccountCreateRequest{
		ID: 5, MchNo: "other", AppNo: "app", Name: "updated", Status: int64(enum.Status_Up),
		PaymentMethod: []dto.PaymentMethod{{Method: "Wechat", Product: "APP"}, {Method: "Alipay", Product: "H5"}},
	}
	save := func(c context.Context) error { return accounts.Save(c, req) }
	require.ErrorIs(t, unit.Within(ctx, save), gorm.ErrRecordNotFound)
	req.MchNo = "m"
	err := unit.Within(ctx, func(c context.Context) error {
		if err := save(c); err != nil {
			return err
		}
		return context.Canceled
	})
	require.ErrorIs(t, err, context.Canceled)
	before, err := accounts.GetFormCache(ctx, 5)
	require.NoError(t, err)
	require.True(t, before.Support("Wechat", "JSAPI"))
	require.NoError(t, unit.Within(ctx, save))
	after, err := accounts.GetFormCache(ctx, 5)
	require.NoError(t, err)
	require.Equal(t, "updated", after.Name)
	require.Len(t, after.PaymentMethod, 2)
	require.True(t, after.Support("Wechat", "APP"))
	require.True(t, after.Support("Alipay", "H5"))
	require.False(t, after.Support("Wechat", "JSAPI"))
	req.ID = 0
	req.AppNo = "second"
	require.NoError(t, unit.Within(ctx, save))
	created, err := accounts.GetOnlyAppNO(ctx, []string{"second"})
	require.NoError(t, err)
	require.Len(t, created, 1)
	require.NotEmpty(t, created[0].AccountNo)
}

// 先拒绝空白业务键，再检查迁移可重复执行和订单号按商户隔离。
func TestOrderIndexMigrationRejectsInvalidKeys(t *testing.T) {
	db := testkit.SQLite(t, &model.PaymentOrder{}, &model.PaymentOrderProduct{}, &model.RefundOrder{},
		&model.PaymentRequestLog{}, &model.PaymentExpireRecord{}, &model.NotifyRecord{}, &model.EventProcessRecord{})
	require.NoError(t, db.Create(&model.PaymentOrder{ID: 1, MchNo: "m", AppNo: "app", OrderNo: " "}).Error)
	require.ErrorContains(t, EnsureOrderIndexes(db), "invalid business keys")
	require.NoError(t, db.Model(&model.PaymentOrder{}).Where("id = ?", 1).Update("order_no", "order").Error)
	require.NoError(t, EnsureOrderIndexes(db))
	require.NoError(t, EnsureOrderIndexes(db))
	require.Error(t, db.Create(&model.PaymentOrder{ID: 2, MchNo: "m", AppNo: "app", OrderNo: "order"}).Error)
	require.NoError(t, db.Create(&model.PaymentOrder{ID: 3, MchNo: "other", AppNo: "app", OrderNo: "order"}).Error)
}
