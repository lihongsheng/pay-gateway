// Package example 示例插件：演示自有 Model + 菜单 + API + 路由
//
// 菜单树说明：
//
//	插件返回的 Menus() 是完整的菜单子树，button 权限节点作为 menu 的 Children 存在。
//	每个节点通过 type 字段标识：catalog / menu / button
//
// 笔记表模型定义在 plugin/example/repo/model。
package example

import (
	"github.com/lihongsheng/pay-gateway/model/system"
	"github.com/lihongsheng/pay-gateway/plugin"
	exampleModel "github.com/lihongsheng/pay-gateway/plugin/example/repo/model"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type p struct{}

func (p) Name() string    { return "example" }
func (p) Version() string { return "0.1.0" }

func (p) Models() []interface{} { return []interface{}{&exampleModel.Note{}} }

func (p) Menus() []system.SysMenu {
	// 列表权限随菜单授予，新增和删除各自绑定按钮权限，便于单独授权。
	return []system.SysMenu{
		{
			Type:      system.MenuTypeMenu,
			Path:      "/plugin/example",
			Name:      "PluginExample",
			Component: "plugin/example/view/index",
			Title:     "示例插件",
			Icon:      "edit",
			Sort:      91,
			ApiRules:  `[{"path":"/private/v1/plugin/example/note/list","method":"GET"}]`,
			Children: []system.SysMenu{
				{Type: system.MenuTypeButton, Name: "新增笔记", Permission: "example:add", ApiRules: `[{"path":"/private/v1/plugin/example/note","method":"POST"}]`},
				{Type: system.MenuTypeButton, Name: "删除笔记", Permission: "example:del", ApiRules: `[{"path":"/private/v1/plugin/example/note/:id","method":"DELETE"}]`},
			},
		},
	}
}

// InitServices 示例插件无需初始化服务层，返回 nil
func (p) InitServices(ctx plugin.InitContext) error {
	return nil
}
func (p) RegisterRoute(g *gin.RouterGroup) {
	g.POST("/note", create)
	g.DELETE("/note/:id", del)
	g.GET("/note/list", list)
}

func (p) SeedTable(db *gorm.DB) error {
	// 启动时框架会先判断笔记表是否为空，已有笔记时跳过示例数据写入。
	return db.Create(&exampleModel.Note{Title: "Hello", Content: "示例插件初始化笔记"}).Error
}

func init() { plugin.Register(p{}) }
