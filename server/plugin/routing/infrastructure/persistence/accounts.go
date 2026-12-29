package persistence

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/lihongsheng/pay-gateway/plugin/payment/contract"
	"github.com/lihongsheng/pay-gateway/plugin/routing/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/routing/dto"
	"github.com/lihongsheng/pay-gateway/plugin/routing/repo/model"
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
	// 排除当前编辑的规则。其他未删除规则即使已停用，也保留其指定账号的绑定。
	var actions []string
	err = a.DB.WithContext(ctx).Model(&model.PayRoutingRule{}).Where("mch_no=? AND app_no=? AND deleted_at IS NULL AND id<>?", mch, app, except).Pluck("then_action", &actions).Error
	if err != nil {
		return nil, err
	}
	return filterAccounts(accounts, actions)
}

func filterAccounts(accounts []contract.Account, actions []string) ([]dto.AvailableAccount, error) {
	out := []dto.AvailableAccount{}
	used := map[string]bool{}
	for _, raw := range actions {
		var action entity.ThenAction
		if err := json.Unmarshal([]byte(raw), &action); err != nil {
			return nil, err
		}
		for _, n := range action.Accounts {
			used[n] = true
		}
	}
	for _, account := range accounts {
		if !used[account.Number] {
			out = append(out, dto.AvailableAccount{AccountNo: account.Number, Channel: account.Channel, AccountName: account.Name})
		}
	}
	return out, nil
}
