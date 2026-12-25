package application

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/lihongsheng/pay-gateway/plugin/cashier/domain"
	"github.com/lihongsheng/pay-gateway/plugin/cashier/repo"
	"github.com/lihongsheng/pay-gateway/shared/checkout"
	"github.com/lihongsheng/payment-sdk/enum/payment"
)

type Service struct{ Themes repo.Themes }
type Session struct {
	checkout.Summary
	Methods []payment.Payment `json:"methods"`
	Theme   *domain.Theme     `json:"theme,omitempty"`
}

// Present uses only the authenticated order scope. Status polling skips branding and wallet lookup.
func (s Service) Present(ctx context.Context, order *checkout.Snapshot, statusOnly bool) (*Session, error) {
	if order == nil || order.MerchantNo == "" || order.AppNo == "" {
		return nil, errors.New("收银台订单归属无效")
	}
	out := &Session{Summary: order.Summary, Methods: []payment.Payment{}}
	if statusOnly {
		return out, nil
	}
	var theme domain.Theme
	if s.Themes != nil {
		if selected, err := s.Themes.Lookup(ctx, order.MerchantNo, order.AppNo); err == nil {
			theme = selected
		}
	}
	theme = theme.Normalize()
	out.Theme = &theme
	wallets := slices.Clone(order.Wallets)
	slices.SortStableFunc(wallets, func(a, b checkout.Wallet) int { return cmp.Compare(b.Score, a.Score) })
	for _, wallet := range wallets {
		out.Methods = append(out.Methods, wallet.Method)
	}
	return out, nil
}
