package infrastructure

import (
	"context"

	"github.com/lihongsheng/pay-gateway/plugin/cashier/config"
	"github.com/lihongsheng/pay-gateway/plugin/cashier/domain"
)

type scope struct{ merchant, app string }
type Themes struct{ values map[scope]domain.Theme }

func NewThemes(cfg config.Config) Themes {
	values := make(map[scope]domain.Theme, len(cfg.Themes))
	for _, item := range cfg.Themes {
		if item.MerchantNo != "" {
			values[scope{item.MerchantNo, item.AppNo}] = domain.Theme{Brand: item.Brand, Palette: item.Palette}
		}
	}
	return Themes{values}
}

// Lookup 优先使用应用专属主题，未命中时只回退到同一商户的默认配置。
func (t Themes) Lookup(_ context.Context, m, a string) (domain.Theme, error) {
	if v, ok := t.values[scope{m, a}]; ok {
		return v, nil
	}
	return t.values[scope{m, ""}], nil
}
