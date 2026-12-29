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

// Session 向付款人展示的收银台会话，轮询时只提供订单摘要。
type Session struct {
	checkout.Summary                   // 通过订单归属检查后的展示信息
	Methods          []payment.Payment `json:"methods"`         // 按路由评分降序排列的钱包支付方式
	Theme            *domain.Theme     `json:"theme,omitempty"` // 商户或应用主题，轮询时省略
}

// Present 按已校验订单的商户和应用加载主题。状态轮询只返回摘要，跳过主题和钱包展示。
func (s Service) Present(ctx context.Context, order *checkout.Snapshot, statusOnly bool) (*Session, error) {
	if order == nil || order.MerchantNo == "" || order.AppNo == "" {
		return nil, errors.New("收银台订单归属无效")
	}
	out := &Session{Summary: order.Summary, Methods: []payment.Payment{}}
	if statusOnly {
		return out, nil
	}
	// 主题缺失或读取失败时仍可支付，零值主题会被规范化为默认配色。
	var theme domain.Theme
	if s.Themes != nil {
		if selected, err := s.Themes.Lookup(ctx, order.MerchantNo, order.AppNo); err == nil {
			theme = selected
		}
	}
	theme = theme.Normalize()
	out.Theme = &theme
	// 在副本上按评分降序排列，同分沿用支付服务的顺序，不修改原始快照。
	wallets := slices.Clone(order.Wallets)
	slices.SortStableFunc(wallets, func(a, b checkout.Wallet) int { return cmp.Compare(b.Score, a.Score) })
	for _, wallet := range wallets {
		out.Methods = append(out.Methods, wallet.Method)
	}
	return out, nil
}
