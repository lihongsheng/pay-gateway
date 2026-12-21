package initialize

import (
	"github.com/lihongsheng/pay-gateway/global"
	"github.com/lihongsheng/pay-gateway/log"
	"github.com/lihongsheng/pay-gateway/plugin"
)

// SyncOnBoot 启动期同步：
//   - 系统已安装 + global.DB 可用时，自动 AutoMigrate 全部已注册 Model
//     （含核心 + 插件），新插件首次被加载即建表
//   - 幂等 upsert 各插件的菜单 / API，避免重复
//   - 若插件目标表为空，调用 SeedTable 写入初始数据
//
// 系统未安装时不做事；安装流程结束后由 /install/init 自行完成。
func SyncOnBoot() error {
	if !global.Installed.Load() || global.DB == nil {
		return nil
	}
	if err := plugin.SyncOnBoot(global.DB); err != nil {
		log.Error("plugin SyncOnBoot: " + err.Error())
		return nil
	}
	log.Info("plugin sync on boot completed")

	// 初始化所有插件的服务层
	if err := plugin.InitPlugins(plugin.InitContext{
		DB:        global.DB,
		Redis:     global.Redis,
		Config:    *global.Cfg,
		Logger:    log.Global(),
		Publisher: global.Broker,
	}); err != nil {
		log.Error("plugin InitServices: " + err.Error())
		return nil
	}
	if global.Broker != nil {
		if err := global.Broker.Start(); err != nil {
			return err
		}
	}
	log.Info("plugin services initialized")
	return nil
}
