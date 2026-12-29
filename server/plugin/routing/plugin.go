// Package routing 路由规则插件：支付路由策略管理
package routing

import (
	"github.com/gin-gonic/gin"
	"github.com/lihongsheng/pay-gateway/enum"
	"github.com/lihongsheng/pay-gateway/model/system"
	"github.com/lihongsheng/pay-gateway/plugin"
	"github.com/lihongsheng/pay-gateway/plugin/payment/contract"
	routingApi "github.com/lihongsheng/pay-gateway/plugin/routing/api"
	service "github.com/lihongsheng/pay-gateway/plugin/routing/application"
	"github.com/lihongsheng/pay-gateway/plugin/routing/domain"
	routingRepo "github.com/lihongsheng/pay-gateway/plugin/routing/infrastructure/persistence"
	routingModel "github.com/lihongsheng/pay-gateway/plugin/routing/repo/model"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"gorm.io/gorm"
)

type p struct{}

func (p) Name() string    { return "routing" }
func (p) Version() string { return "0.1.0" }

func (p) Models() []interface{} {
	return []interface{}{
		&routingModel.PayRoutingRule{},
		&routingModel.PayRoutingRuleLog{},
		&routingModel.PayRoutingRuleOrderLog{},
	}
}

func (p) Menus() []system.SysMenu {
	return []system.SysMenu{
		{
			Type:       system.MenuTypeCatalog,
			Path:       "/plugin/routing",
			Name:       "RoutingManage",
			Component:  "Layout",
			Title:      "路由管理",
			Icon:       "guide",
			Sort:       90,
			SystemType: enum.SystemTypePlatform,
			Children: []system.SysMenu{
				{
					Type:      system.MenuTypeMenu,
					Path:      "routing-rule",
					Name:      "RoutingRule",
					Component: "plugin/routing/view/index",
					Title:     "路由策略",
					Icon:      "switch",
					Sort:      1,
					ApiRules:  `[{"path":"/private/v1/plugin/routing/rule/available-accounts","method":"GET"},{"path":"/private/v1/plugin/routing/schema","method":"GET"},{"path":"/private/v1/plugin/routing/rule/search","method":"GET"},{"path":"/private/v1/plugin/routing/rule","method":"GET"}]`,
					Children: []system.SysMenu{
						{Type: system.MenuTypeButton, Name: "新增规则", Permission: "routing_rule:add", ApiRules: `[{"path":"/private/v1/plugin/routing/rule","method":"POST"}]`},
						{Type: system.MenuTypeButton, Name: "编辑规则", Permission: "routing_rule:edit", ApiRules: `[{"path":"/private/v1/plugin/routing/rule","method":"POST"}]`},
						{Type: system.MenuTypeButton, Name: "切换状态", Permission: "routing_rule:status", ApiRules: `[{"path":"/private/v1/plugin/routing/rule/status","method":"POST"}]`},
					},
				},
			},
		},
	}
}

// RegisterRoute 注册后台鉴权接口。
func (p) RegisterRoute(private *gin.RouterGroup) {

	// Schema
	private.GET("schema", routingApi.GetRoutingSchema)

	// 路由规则 CRUD
	private.GET("rule/search", routingApi.PageRoutingRules)
	private.GET("rule", routingApi.GetRoutingRule)
	private.POST("rule", routingApi.SaveRoutingRule)
	private.POST("rule/status", routingApi.ToggleRoutingRuleStatus)

	// 可用收单账号
	private.GET("rule/available-accounts", routingApi.ListAvailableAccounts)
}

// InitServices 初始化路由插件服务层
func (p) InitServices(ctx plugin.InitContext) error {
	// 创建 domain 服务
	schemaService := domain.NewRuleSchemaService()

	// 创建 repo 层
	ruleRepo := routingRepo.NewRoutingRuleRepo(ctx.DB)

	// 支付插件提供已启用的收单账号，路由仓储再按现有规则过滤已绑定账号。
	directory, _ := plugin.Resolve[contract.Accounts](ctx)
	ruleService := service.NewRoutingRuleService(routingRepo.Accounts{DB: ctx.DB, Directory: directory}, ruleRepo)

	// 初始化 API 层
	routingApi.InitAPI(ruleService, schemaService)

	return nil
}

func (p) SeedTable(db *gorm.DB) error {
	return nil // 路由插件无需种子数据
}

func init() {
	plugin.Register(p{})
}

// Provide 暴露订单决策接口，支付侧调用时无需依赖路由管理服务。
func (p) Provide(ctx plugin.InitContext) error {
	return plugin.Provide[rules.Router](ctx, &service.Router{Source: routingRepo.NewRoutingRuleRepo(ctx.DB)})
}
