package persistence

import (
	"context"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"gorm.io/gorm"
	"time"
)

type RiskData struct{ DB *gorm.DB }

func (r RiskData) Applications(ctx context.Context) ([]rules.Application, error) {
	rows := []rules.Application{}
	err := r.DB.WithContext(ctx).Model(&model.Application{}).Select("mch_no AS merchant, app_no AS app, app_name AS name").Order("mch_no, app_no").Scan(&rows).Error
	return rows, err
}

// FailedOrders 统计检查时刻前十分钟内同商户、同应用的失败及临时失败订单，排除当前订单的重试。
func (r RiskData) FailedOrders(ctx context.Context, q rules.RiskRequest) (int64, error) {
	var count int64
	err := r.DB.WithContext(ctx).Model(&model.PaymentOrder{}).
		Where("mch_no = ? AND app_no = ? AND created_at >= ? AND created_at < ? AND order_no <> ?", q.Merchant, q.App, q.At.Add(-10*time.Minute), q.At, q.OrderNo).
		Where("status IN ?", []payment.Status{payment.Status_Failed, payment.Status_TempFailed}).Count(&count).Error
	return count, err
}
