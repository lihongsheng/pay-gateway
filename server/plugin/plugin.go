// Package plugin 插件接口与注册中心
//
// 插件以 Go 包形式存在于 server/plugin/<name>/，
// 在其 init() 内调用 plugin.Register(p) 完成自注册。
//
// 插件从注册到提供服务分为以下步骤。
//   - Register 将模型和首次安装时的初始化函数注册到 installer。
//   - SyncOnBoot 同步表结构、菜单和平台接口权限，并按首个模型对应的表判断是否需要补种数据。
//   - InitPlugins 先收集接口实现，再为各插件装配依赖。
//   - RegisterRoute 将后台接口挂到 /private/v1/plugin/<name>。
//
// 菜单设计：
//
//	插件 Menus() 返回的是完整菜单树（含 catalog / menu / button 节点），
//	button 节点作为 menu 的 Children 存在，通过 type="button" 区分。
//	同步时按名称和系统类型匹配节点，平台与商户可以使用同名菜单。
package plugin

import (
	"reflect"

	"encoding/json"
	"fmt"
	"github.com/lihongsheng/pay-gateway/config"
	"github.com/lihongsheng/pay-gateway/log"
	"github.com/lihongsheng/pay-gateway/queue"
	"github.com/redis/go-redis/v9"
	"sync"

	"github.com/lihongsheng/pay-gateway/core/installer"
	"github.com/lihongsheng/pay-gateway/enum"
	"github.com/lihongsheng/pay-gateway/model/system"
	"github.com/lihongsheng/pay-gateway/utils/casbin"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// InitContext 插件初始化上下文，包含插件可能需要的所有依赖
type InitContext struct {
	contracts *contracts
	DB        *gorm.DB      // 数据库连接
	Redis     *redis.Client // Redis 客户端
	Config    config.Config // 全局配置
	Logger    log.Logger
	Publisher queue.Publisher
}

// Plugin 插件契约
type Plugin interface {
	// Name 返回插件唯一标识，用于构造后台路由前缀。
	Name() string
	// Version 返回当前插件版本号。
	Version() string
	// Models 列出由安装器迁移的数据库模型，无表时返回 nil。
	Models() []interface{}
	// Menus 返回菜单树及各节点的 API 权限，按名称和系统类型匹配。
	Menus() []system.SysMenu
	// InitServices 在依赖注册完成后装配服务，失败时停止启动。
	InitServices(ctx InitContext) error
	// RegisterRoute 将管理接口挂载到已启用 JWT 和 Casbin 的插件路由组。
	RegisterRoute(g *gin.RouterGroup)
	// SeedTable 写入初始业务数据，无模型的插件需自行保证可重复执行。
	SeedTable(db *gorm.DB) error
}

// PublicPlugin 仅用于收银台、签名支付和回调等独立于后台登录的接口。
type PublicPlugin interface {
	// RegisterPublicRoutes 注册独立于后台登录的接口，由插件按场景校验签名或令牌。
	RegisterPublicRoutes(group *gin.RouterGroup)
}

var (
	mu       sync.RWMutex
	registry []Plugin
)

// Register 由插件 init() 调用
func Register(p Plugin) {
	mu.Lock()
	defer mu.Unlock()
	registry = append(registry, p)

	// Model 进入 installer 注册中心
	installer.Register(p.Models()...)

	// 把插件菜单/API/SeedTable 推到 installer.Seed，用于「首次在线安装」
	// 启动期增量同步则由 SyncOnBoot 单独处理
	pl := p
	installer.RegisterSeed(func(d installer.SeedDeps) error {
		if err := upsertMenusAndApis(d.DB, pl, true); err != nil {
			return err
		}
		return pl.SeedTable(d.DB)
	})
}

// All 返回全部已注册插件
func All() []Plugin {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]Plugin, len(registry))
	copy(out, registry)
	return out
}

// ---------- 菜单 / API 幂等同步 ----------

// upsertMenusAndApis 递归插入插件菜单树 + 幂等写入 API
// attachSuper 决定是否自动挂到超级管理员角色
func upsertMenusAndApis(db *gorm.DB, p Plugin, attachSuper bool) error {
	// 若需要挂到超级管理员，先查角色 ID
	var superRoleID uint
	if attachSuper {
		var super system.SysRole
		if err := db.Where("name = ?", "超级管理员").First(&super).Error; err == nil {
			superRoleID = super.ID
		}
	}

	// ----- Menus（递归 upsert 整棵树，按 name 幂等）-----
	menus := p.Menus()
	for _, m := range menus {
		if err := upsertMenuTree(db, &m, 0, attachSuper); err != nil {
			return err
		}
	}

	if superRoleID == 0 {
		return nil
	}
	var rules []system.ApiRule
	collectPlatformAPIRules(menus, &rules)
	for _, r := range rules {
		if _, err := casbin.AddPolicy(superRoleID, r.Path, r.Method); err != nil {
			return err
		}
	}
	return nil
}

// collectPlatformAPIRules 逐节点判断系统类型，只收集平台菜单和按钮的 API 权限。
func collectPlatformAPIRules(menus []system.SysMenu, out *[]system.ApiRule) {
	for i := range menus {
		m := &menus[i]
		if m.SystemType == enum.SystemTypePlatform && m.ApiRules != "" {
			var rules []system.ApiRule
			if err := json.Unmarshal([]byte(m.ApiRules), &rules); err == nil {
				*out = append(*out, rules...)
			}
		}
		collectPlatformAPIRules(m.Children, out)
	}
}

// upsertMenuTree 递归创建 / 更新单棵菜单子树
// 按名称和系统类型查找原节点，复用其主键作为子节点的 parentID。
func upsertMenuTree(db *gorm.DB, m *system.SysMenu, parentID uint, attachSuper bool) error {
	children := m.Children
	m.Children = nil
	m.ParentID = parentID

	var exist system.SysMenu
	err := db.Where("name = ? AND system_type = ?", m.Name, m.SystemType).First(&exist).Error
	if err == gorm.ErrRecordNotFound {
		if err := db.Create(m).Error; err != nil {
			return err
		}
		exist = *m
	} else if err != nil {
		return err
	} else {
		// 已存在则更新关键字段
		if err := db.Model(&exist).Updates(map[string]interface{}{
			"type": m.Type, "parent_id": parentID,
			"path": m.Path, "component": m.Component,
			"title": m.Title, "icon": m.Icon, "sort": m.Sort,
			"permission": m.Permission, "hidden": m.Hidden,
			"keep_alive": m.KeepAlive, "redirect": m.Redirect,
			"system_type": m.SystemType, "api_rules": m.ApiRules,
		}).Error; err != nil {
			return err
		}
	}

	// 仅平台级菜单自动挂到超级管理员
	if attachSuper && m.SystemType == enum.SystemTypePlatform {
		if err := attachMenuToSuper(db, exist.ID); err != nil {
			return err
		}
	}

	// 使用节点副本，避免清空插件原始菜单树中的 Children。
	for _, child := range children {
		if err := upsertMenuTree(db, &child, exist.ID, attachSuper); err != nil {
			return err
		}
	}
	return nil
}

// ---------- 超级管理员关联 ----------

func attachMenuToSuper(db *gorm.DB, menuID uint) error {
	var super system.SysRole
	if err := db.Where("name = ?", "超级管理员").First(&super).Error; err != nil {
		return nil // 超级管理员还没建（极早期），跳过
	}
	return db.Model(&super).Association("Menus").Append(&system.SysMenu{Base: system.Base{ID: menuID}})
}

// ---------- 启动期同步 ----------

// SyncOnBoot 启动期增量同步（所有插件）：
//  1. 对每个插件 Model AutoMigrate（installer.AllModels 内已包含）
//  2. 幂等 upsert 菜单 / API
//  3. 若插件自身业务表为空，执行 SeedTable
//
// 该函数对外暴露，由 initialize.SyncOnBoot 调用。
func SyncOnBoot(db *gorm.DB) error {
	// 1) 全量 AutoMigrate（系统 + 全部插件 Model）
	for _, m := range installer.AllModels() {
		if err := db.AutoMigrate(m); err != nil {
			return err
		}
	}
	// 2-3) 插件级 upsert + 条件 Seed
	for _, p := range All() {
		if err := upsertMenusAndApis(db, p, true); err != nil {
			return err
		}
		if err := seedIfEmpty(db, p); err != nil {
			return err
		}
	}
	return nil
}

// seedIfEmpty 仅当插件首张 Model 表为空时调用 SeedTable
func seedIfEmpty(db *gorm.DB, p Plugin) error {
	ms := p.Models()
	if len(ms) == 0 {
		return p.SeedTable(db) // 无 Model 的插件直接交给插件自行幂等
	}
	var cnt int64
	if err := db.Model(ms[0]).Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return nil
	}
	return p.SeedTable(db)
}

// InitPlugins 在 SyncOnBoot 之后调用，初始化所有插件的服务层
// 依赖 DB/Redis/Config 已就绪，插件可在此初始化自身服务对象
func InitPlugins(ctx InitContext) error {
	ctx.contracts = &contracts{values: make(map[reflect.Type]any)}
	plugins := All()
	// 先收集所有插件提供的接口，再统一装配，避免消费方依赖插件的注册顺序。
	for _, p := range plugins {
		if provider, ok := p.(Provider); ok {
			if err := provider.Provide(ctx); err != nil {
				return fmt.Errorf("plugin %s provide: %w", p.Name(), err)
			}
		}
	}
	// 封存后只能解析已有实现，后续初始化不能再更换其他插件持有的依赖。
	ctx.contracts.sealed = true
	for _, p := range plugins {
		if err := p.InitServices(ctx); err != nil {
			return fmt.Errorf("plugin %s InitServices failed: %w", p.Name(), err)
		}
		log.Info("plugin services initialized: " + p.Name())
	}
	return nil
}
