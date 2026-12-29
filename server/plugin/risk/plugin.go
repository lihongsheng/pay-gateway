package risk

import (
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/lihongsheng/pay-gateway/enum"
	"github.com/lihongsheng/pay-gateway/model/system"
	"github.com/lihongsheng/pay-gateway/plugin"
	"github.com/lihongsheng/pay-gateway/plugin/risk/api"
	"github.com/lihongsheng/pay-gateway/plugin/risk/application"
	"github.com/lihongsheng/pay-gateway/plugin/risk/infrastructure/persistence"
	"github.com/lihongsheng/pay-gateway/plugin/risk/repo/model"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"gorm.io/gorm"
)

type riskPlugin struct{ api api.Handler }

func init()                         { plugin.Register(&riskPlugin{}) }
func (*riskPlugin) Name() string    { return "risk" }
func (*riskPlugin) Version() string { return "1.0.0" }
func (*riskPlugin) Models() []interface{} {
	return []interface{}{&model.Policy{}, &model.Case{}}
}
func (*riskPlugin) SeedTable(*gorm.DB) error { return nil }
func (*riskPlugin) Menus() []system.SysMenu {
	return []system.SysMenu{{Type: system.MenuTypeCatalog, Path: "/plugin/risk", Name: "RiskManage", Component: "Layout", Title: "风控管理", Icon: "lock", Sort: 91, SystemType: enum.SystemTypePlatform,
		Children: []system.SysMenu{{Type: system.MenuTypeMenu, Path: "policies", Name: "RiskPolicies", Component: "plugin/risk/view/index", Title: "风控策略", Icon: "lock", Sort: 1, SystemType: enum.SystemTypePlatform, ApiRules: `[{"path":"/private/v1/plugin/risk/schema","method":"GET"},{"path":"/private/v1/plugin/risk/rule/search","method":"GET"}]`,
			Children: []system.SysMenu{
				{Type: system.MenuTypeButton, Name: "保存风控规则", Permission: "risk:save", ApiRules: `[{"path":"/private/v1/plugin/risk/rule","method":"POST"}]`},
				{Type: system.MenuTypeButton, Name: "启停风控规则", Permission: "risk:toggle", ApiRules: `[{"path":"/private/v1/plugin/risk/rule/status","method":"POST"}]`},
				{Type: system.MenuTypeButton, Name: "查看风控记录", Permission: "risk:cases", ApiRules: `[{"path":"/private/v1/plugin/risk/case/search","method":"GET"}]`},
				{Type: system.MenuTypeButton, Name: "处理人工复核", Permission: "risk:review", ApiRules: `[{"path":"/private/v1/plugin/risk/case/review","method":"POST"}]`},
			}}}}}
}
func (p *riskPlugin) Provide(ctx plugin.InitContext) error {
	return plugin.Provide[rules.RiskGate](ctx, &application.Service{Store: persistence.Store{DB: ctx.DB}})
}
func (p *riskPlugin) InitServices(ctx plugin.InitContext) error {
	// 复用支付侧拿到的同一个风控服务实例，在契约注册完成后补齐支付数据源。
	gate, _ := plugin.Resolve[rules.RiskGate](ctx)
	svc, ok := gate.(*application.Service)
	if !ok {
		return errors.New("risk service unavailable")
	}
	data, ok := plugin.Resolve[rules.RiskData](ctx)
	if !ok {
		return errors.New("payment risk data unavailable")
	}
	svc.Data = data
	p.api.Service = svc
	return nil
}
func (p *riskPlugin) RegisterRoute(g *gin.RouterGroup) {
	g.Use(p.api.Platform)
	g.GET("schema", p.api.Schema)
	g.GET("rule/search", p.api.List)
	g.POST("rule", p.api.Save)
	g.POST("rule/status", p.api.Toggle)
	g.GET("case/search", p.api.Cases)
	g.POST("case/review", p.api.Review)
}
