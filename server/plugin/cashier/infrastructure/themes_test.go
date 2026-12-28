package infrastructure

import (
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin/cashier/config"
	"github.com/lihongsheng/pay-gateway/plugin/cashier/domain"
	"github.com/lihongsheng/pay-gateway/plugin/cashier/repo"
	"github.com/stretchr/testify/require"
)

func TestThemeLookupScope(t *testing.T) {
	var themes repo.Themes = NewThemes(config.Config{Themes: []config.Theme{
		{MerchantNo: "m", Brand: "default"}, {MerchantNo: "m", AppNo: "a", Brand: "app", Palette: "teal"}, {AppNo: "a", Brand: "ignored"},
	}})
	for _, tc := range []struct {
		m, a string
		want domain.Theme
	}{
		{"m", "a", domain.Theme{
			Brand:   "app",
			Palette: "teal"}}, {"m", "b", domain.Theme{Brand: "default"}}, {"other", "a", domain.Theme{}}, {"", "a", domain.Theme{}},
	} {
		got, err := themes.Lookup(t.Context(), tc.m, tc.a)
		require.NoError(t, err)
		require.Equal(t, tc.want, got)
	}
}
