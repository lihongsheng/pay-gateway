// Package cashier 负责收银台会话和付款人操作，商户签名建单入口仍由支付插件提供。
package cashier

import (
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/lihongsheng/pay-gateway/model/system"
	"github.com/lihongsheng/pay-gateway/plugin"
	"github.com/lihongsheng/pay-gateway/plugin/cashier/api"
	"github.com/lihongsheng/pay-gateway/plugin/cashier/application"
	"github.com/lihongsheng/pay-gateway/plugin/cashier/infrastructure"
	"github.com/lihongsheng/pay-gateway/plugin/payment/contract"
	"gorm.io/gorm"
)

type cashierPlugin struct{ handler api.Handler }

func init()                                           { plugin.Register(&cashierPlugin{}) }
func (*cashierPlugin) Name() string                   { return "cashier" }
func (*cashierPlugin) Version() string                { return "1.0.0" }
func (*cashierPlugin) Models() []any                  { return nil }
func (*cashierPlugin) Menus() []system.SysMenu        { return nil }
func (*cashierPlugin) SeedTable(*gorm.DB) error       { return nil }
func (*cashierPlugin) RegisterRoute(*gin.RouterGroup) {}
func (p *cashierPlugin) InitServices(ctx plugin.InitContext) error {
	// 收银台通过支付契约取订单和发起支付，不直接读取支付表或渠道配置。
	orders, ok := plugin.Resolve[contract.Checkout](ctx)
	if !ok {
		return errors.New("cashier requires payment checkout")
	}
	p.handler = api.Handler{Orders: orders, Service: application.Service{Themes: infrastructure.NewThemes(ctx.Config.Plugin.Cashier)}}
	return nil
}
func (p *cashierPlugin) RegisterPublicRoutes(public *gin.RouterGroup) {
	group := public.Group("cashier")
	group.GET("session", p.handler.Session)
	group.GET("query", p.handler.Query)
	group.GET("redirect", p.handler.Redirect)
	group.POST("payment", p.handler.Payment)
}
