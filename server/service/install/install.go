// Package install 安装向导业务服务
//
// 同步和 SSE 接口共用安装锁、数据库校验与配置切换流程。
package install

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/lihongsheng/pay-gateway/config"
	"github.com/lihongsheng/pay-gateway/core/installer"
	dtoInstall "github.com/lihongsheng/pay-gateway/dto/install"
	"github.com/lihongsheng/pay-gateway/enum"
	"github.com/lihongsheng/pay-gateway/global"
	"github.com/lihongsheng/pay-gateway/log"
	"github.com/lihongsheng/pay-gateway/model/system"
	"github.com/lihongsheng/pay-gateway/plugin"
	"github.com/lihongsheng/pay-gateway/queue"
	casbinUtil "github.com/lihongsheng/pay-gateway/utils/casbin"

	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// Service 安装向导服务接口
type Service interface {
	Status() installer.DBStatus
	CheckDB(req dtoInstall.CheckDBReq) dtoInstall.CheckDBResp
	// Install 同步执行完整安装；progress 可为 nil
	Install(ctx context.Context, req dtoInstall.InitReq, progress chan<- installer.Step) (createdDB bool, err error)
	// OnReady 注册"安装完成 / DB 切换后"的回调；由 initialize 注册 InitService
	OnReady(fn func())
}

// NewService 构造 install.Service
func NewService() Service { return &service{} }

// NewServiceWithClients 共用启动时的连接工厂，安装校验通过后直接复用连接。
func NewServiceWithClients(redisFn func(context.Context, config.Redis) (*redis.Client, error), queueFn func(config.Config) (queue.Broker, error)) Service {
	return &service{openRedis: redisFn, openQueue: queueFn}
}

type service struct {
	openRedis  func(context.Context, config.Redis) (*redis.Client, error)
	openQueue  func(config.Config) (queue.Broker, error)
	readyHooks []func()
}

// Default 包级单例
var Default Service

// 预定义错误
var (
	ErrAlreadyInstalled = errors.New("already installed")
)

func (s *service) Status() installer.DBStatus {
	return installer.Detect(global.Cfg.DB)
}

func (s *service) CheckDB(req dtoInstall.CheckDBReq) dtoInstall.CheckDBResp {
	resp := dtoInstall.CheckDBResp{
		Configured: req.Configured(),
		Driver:     req.Driver,
	}
	if req.CreateIfMissing {
		created, err := installer.EnsureDatabase(req.DB)
		if err != nil {
			resp.Reason = "ensure db: " + err.Error()
			return resp
		}
		resp.Created = created
	}
	st := installer.Detect(req.DB)
	resp.Configured = st.Configured
	resp.DBConnected = st.Connected
	resp.Installed = st.Installed
	resp.Version = st.Version
	resp.Driver = st.Driver
	if st.Reason != "" {
		resp.Reason = st.Reason
	}
	return resp
}

// Install 持锁到服务就绪，避免并发请求在验证后切换到另一个库。
func (s *service) Install(ctx context.Context, req dtoInstall.InitReq, progress chan<- installer.Step) (bool, error) {
	if err := installer.AcquireProcessLock(); err != nil {
		return false, err
	}
	defer installer.ReleaseProcessLock()
	if global.Installed.Load() {
		return false, ErrAlreadyInstalled
	}
	cfg := *global.Cfg
	cfg.DB = req.DB
	if err := req.Services.Apply(&cfg); err != nil {
		return false, err
	}
	// 连接失败时不写入初始化数据。后续步骤失败时释放候选连接，避免重复安装泄漏资源。
	var rdb *redis.Client
	var broker queue.Broker
	var err error
	if s.openRedis != nil {
		rdb, err = s.openRedis(ctx, cfg.Redis)
		if err != nil {
			return false, errors.New("Redis 连接失败，请检查地址、密码和数据库编号")
		}
		defer func() {
			if rdb != nil && rdb != global.Redis {
				rdb.Close()
			}
		}()
	}
	if s.openQueue != nil {
		broker, err = s.openQueue(cfg)
		if err != nil {
			return false, errors.New("消息队列连接失败，请检查地址、凭据、虚拟主机和权限")
		}
		defer func() {
			if broker != nil && broker != global.Broker {
				broker.Close()
			}
		}()
	}
	var createdDB bool
	if !req.UseExisting {
		createdDB, err = installer.EnsureDatabase(req.DB)
		if err != nil {
			return false, err
		}
	}
	db, err := installer.OpenWith(req.DB)
	if err != nil {
		return createdDB, err
	}
	defer func() {
		if db != global.DB {
			closeGormDB(db)
		}
	}()

	// 调用方传入的 ctx 可能已有 timeout；这里再叠加一个上限兜底
	subCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	if req.UseExisting {
		if err := verifyExisting(db.WithContext(subCtx), req.Admin); err != nil {
			return false, err
		}
		// 与正常启动一致，旧版单平台库在验证通过后才补齐多商户字段。
		if err := casbinUtil.Setup(db); err != nil {
			return false, fmt.Errorf("casbin setup: %w", err)
		}
		if err := plugin.SyncOnBoot(db); err != nil {
			return false, fmt.Errorf("同步数据库失败: %w", err)
		}
	} else if err := installer.Install(subCtx, db, req.Admin, progress); err != nil {
		return createdDB, err
	}
	if err := plugin.InitPlugins(plugin.InitContext{DB: db, Redis: rdb, Config: cfg, Logger: log.Global(), Publisher: broker}); err != nil {
		return createdDB, err
	}
	if err := config.Save(&cfg); err != nil {
		return createdDB, fmt.Errorf("config save: %w", err)
	}
	// 复用刚验证的连接，避免再次打开时连接目标发生变化。
	closeGormDB(global.DB)
	global.Cfg.DB = cfg.DB
	global.Cfg.Plugin.PaymentConfig.ApiHost = cfg.Plugin.PaymentConfig.ApiHost
	global.Cfg.Redis, global.Cfg.Queue, global.Cfg.RabbitMQ = cfg.Redis, cfg.Queue, cfg.RabbitMQ
	global.Redis, global.Broker = rdb, broker
	global.SetDB(db)
	for _, fn := range s.readyHooks {
		fn()
	}
	global.Installed.Store(true)
	if global.Broker != nil {
		if err := global.Broker.Start(); err != nil {
			log.Error("start queue consumers: " + err.Error())
			return createdDB, fmt.Errorf("系统已安装，消息消费启动失败，请检查队列配置后重启服务")
		}
	}
	log.Info("install completed")
	return createdDB, nil
}

func (s *service) OnReady(fn func()) {
	if fn == nil {
		return
	}
	s.readyHooks = append(s.readyHooks, fn)
}

// verifyExisting 只读校验。旧版表没有商户字段，读取整行时对应零值即平台。
func verifyExisting(db *gorm.DB, admin installer.AdminSeed) error {
	if err := db.First(&system.SysInstall{}).Error; err != nil {
		return errors.New("未找到有效的安装记录，请重新测试连接")
	}
	var user system.SysUser
	err := db.Preload("Roles", "name = ? AND status = ?", "超级管理员", 1).
		Where("username = ? AND status = ?", admin.Username, 1).First(&user).Error
	if err == nil && user.SystemType == enum.SystemTypePlatform && user.MchID == 0 &&
		bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(admin.Password)) == nil {
		for _, role := range user.Roles {
			if role.SystemType == enum.SystemTypePlatform && role.MchID == 0 {
				return nil
			}
		}
	}
	return errors.New("验证失败，请使用原系统已启用的平台超级管理员账号和密码")
}

// closeGormDB 安全关闭 GORM 背后的 sql.DB 连接
func closeGormDB(db *gorm.DB) {
	if db == nil {
		return
	}
	if sqlDB, err := db.DB(); err == nil {
		_ = sqlDB.Close()
	}
}
