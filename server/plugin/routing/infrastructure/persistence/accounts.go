package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/lihongsheng/pay-gateway/plugin/payment/contract"
	"github.com/lihongsheng/pay-gateway/plugin/routing/dto"
	"github.com/lihongsheng/pay-gateway/plugin/routing/enum"
	"github.com/lihongsheng/pay-gateway/plugin/routing/infrastructure/persistence/model"
	"gorm.io/gorm"
)

type Accounts struct {
	DB        *gorm.DB
	Directory contract.Accounts
}

func (a Accounts) Available(ctx context.Context, mch, app string, except int64) ([]dto.AvailableAccount, error) {
	out := []dto.AvailableAccount{}
	if a.Directory == nil {
		return out, nil
	}
	if mch == "" || app == "" {
		return nil, errors.New("account scope required")
	}
	accounts, err := a.Directory.Enabled(ctx, mch, app)
	if err != nil {
		return nil, err
	}
	var attributes []string
	err = a.DB.WithContext(ctx).Model(&model.PayRoutingRule{}).Where("mch_no=? AND app_no=? AND deleted_at IS NULL AND id<>? AND rule_attribute=?", mch, app, except, "single_merchant").Pluck("rule_attribute_value", &attributes).Error
	if err != nil {
		return nil, err
	}
	return filterAccounts(accounts, attributes)
}

func filterAccounts(accounts []contract.Account, attributes []string) ([]dto.AvailableAccount, error) {
	out := []dto.AvailableAccount{}
	used := map[string]bool{}
	for _, raw := range attributes {
		var attr enum.RuleAttributeValue
		if err := json.Unmarshal([]byte(raw), &attr); err != nil {
			return nil, err
		}
		for _, n := range attr.Account {
			used[n] = true
		}
	}
	for _, account := range accounts {
		if !used[account.Number] {
			out = append(out, dto.AvailableAccount{AccountNo: account.Number, AccountName: account.Name})
		}
	}
	return out, nil
}
