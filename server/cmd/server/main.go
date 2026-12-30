// @title           pay-gateway API
// @version         1.0.0
// @description     基于 Gin + Vue3 的后台管理系统 API。<br/>统一响应格式：<code>{"code":0,"msg":"ok","data":...}</code>，code=0 成功，code=7 业务失败。<br/>所有 <code>/private/v1/*</code> 接口需要 <code>Authorization: Bearer &lt;token&gt;</code>。
// @host            localhost:8989
// @BasePath        /
// @securityDefinitions.apikey  BearerAuth
// @in              header
// @name            Authorization
package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/lihongsheng/pay-gateway/cron"
	"github.com/lihongsheng/pay-gateway/cron/initalize"
	"github.com/lihongsheng/pay-gateway/server"
	stdlog "log"
	"net/http"
	"os"
	"time"

	"github.com/lihongsheng/pay-gateway/config"
	"github.com/lihongsheng/pay-gateway/global"
	"github.com/lihongsheng/pay-gateway/initialize"
	applog "github.com/lihongsheng/pay-gateway/log"
)

func main() {
	cfgPath := flag.String("c", "config/config.yaml", "config file path")
	flag.Parse()

	cfg, v, err := config.Load(*cfgPath)
	if err != nil {
		stdlog.Fatalf("load config: %v", err)
	}
	global.Cfg = cfg
	global.Viper = v
	// 初始化日志系统
	logger, err := initialize.Logger(cfg.Log)
	if err != nil {
		stdlog.Fatalf("init logger: %v", err)
	}
	defer logger.Sync() //nolint:errcheck

	// 设置全局 logger
	applog.SetGlobal(logger)

	// 初始化 OpenTelemetry
	if err := initialize.InitOpenTelemetry(cfg.Observability,
		initialize.WithOTelLogger(logger),
		initialize.WithOTelAppConfig(cfg.App),
	); err != nil {
		logger.Error("init opentelemetry: " + err.Error())
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := initialize.ShutdownOpenTelemetry(ctx); err != nil {
			logger.Error("shutdown opentelemetry: " + err.Error())
		}
	}()

	// 初始化 Prometheus Metrics
	var metricsHandler http.Handler
	if err := initialize.InitMetrics(cfg.Observability.Metrics,
		initialize.WithMetricsLogger(logger),
		initialize.WithMetricsAppConfig(cfg.App),
	); err != nil {
		logger.Error("init metrics: " + err.Error())
	} else {
		if h := initialize.MetricsHandler(); h != nil {
			metricsHandler = h
		}
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := initialize.ShutdownMetrics(ctx); err != nil {
			logger.Error("shutdown metrics: " + err.Error())
		}
	}()
	defer global.Close()
	// install service 早于 DB 装配——安装向导本身无需 DB 就绪
	initialize.InitInstallService()
	// 尝试连接 DB；连不上不致命，进入安装向导模式
	if cfg.DB.Configured() {
		if err := initialize.GormConnect(); err != nil {
			logger.Warn("db connect failed, entering install mode: " + err.Error())
		} else {
			initialize.DetectInstalled()
			initialize.SetupCasbin()
		}
	} else {
		logger.Warn("db not configured, entering install mode")
	}

	// 未安装时由向导验证并接入服务，避免旧连接配置阻断安装页面。
	if global.Installed.Load() {
		initialize.InitRedis()
		if err := initialize.InitQueue(); err != nil {
			stdlog.Fatal("queue initialization failed; check queue driver, broker and credentials")
		}
		initialize.InitCaptcha()
	}
	// 加载插件（注册 Model 到 installer 注册中心 / 注册路由）
	initialize.LoadPlugins()
	// 已安装且 DB 就绪：启动期增量同步（新插件 Model/菜单/API 自动迁入）
	if err := initialize.SyncOnBoot(); err != nil {
		stdlog.Fatalf("start consumers: %v", err)
	}
	// 装配依赖 global.DB 的 service 单例（DB 未就绪时这步空跑，等安装回调）
	initialize.InitDBServices()
	// 启动服务器（支持优雅关闭）
	r := initialize.Router(
		initialize.WithRouterLogger(logger),
		initialize.WithRouterConfig(*cfg),
		initialize.WithMetricsHandler(metricsHandler),
	)
	addr := fmt.Sprintf(":%d", cfg.App.Port)
	logger.Info("server start",
		"addr", addr,
		"installed", global.Installed.Load(),
	)
	// 启动服务
	httpSrv := server.NewHttpServer(addr, r)
	cronSrv := cron.NewCronServer(initalize.GetCronJobs()...)
	app := server.NewApp(30*time.Second, httpSrv, cronSrv)
	if err := app.Run(); err != nil {
		logger.Error("server run failed: " + err.Error())
		os.Exit(1)
	}
	logger.Info("server stopped")
}
