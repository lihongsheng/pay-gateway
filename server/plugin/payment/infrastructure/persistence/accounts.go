package persistence

import (
	"context"
	"errors"
	"github.com/lihongsheng/pay-gateway/plugin/payment/contract"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"gorm.io/gorm"
)

type Accounts struct{ DB *gorm.DB }

// Enabled 只向路由插件提供指定商户和应用的可选账号摘要，不传递渠道密钥。
func (a Accounts) Enabled(ctx context.Context, merchant, app string) ([]contract.Account, error) {
	if merchant == "" || app == "" {
		return nil, errors.New("payment account scope required")
	}
	var result []contract.Account
	err := a.DB.WithContext(ctx).Model(&model.PaymentAccount{}).Select("account_no AS number, name, channel").Where("mch_no = ? AND app_no = ? AND status = ?", merchant, app, enum.Status_Up).Order("id DESC").Scan(&result).Error
	return result, err
}
