package router

import (
	"github.com/lihongsheng/pay-gateway/api/v1/base"
	"github.com/lihongsheng/pay-gateway/api/v1/system"
	"github.com/lihongsheng/pay-gateway/middleware"

	"github.com/gin-gonic/gin"
)

// BusinessRouter 统一注册业务路由。登录和验证码保留原公开地址。
func BusinessRouter(r *gin.Engine) {
	publicPluginRouter(r.Group("/public/v1"))
	public := r.Group("/api/v1/base", middleware.InstallGuard())
	public.GET("/captcha", base.Captcha)
	public.POST("/login", base.Login)

	private := r.Group("/private/v1", middleware.InstallGuard(), middleware.JWTAuth())
	b := private.Group("/base")
	b.POST("/logout", base.Logout)
	b.GET("/info", base.Info)
	b.GET("/menu", base.Menu)
	b.POST("/upload", base.Upload)
	b.GET("/system/types", base.GetSystemTypeInfo)

	authorized := private.Group("", middleware.CasbinAuth())
	systemRouter(authorized.Group("/system"))
	pluginRouter(authorized.Group("/plugin"))
}

func systemRouter(s *gin.RouterGroup) {
	s.POST("/user", system.UserCreate)
	s.PUT("/user", system.UserUpdate)
	s.DELETE("/user/:id", system.UserDelete)
	s.GET("/user/list", system.UserList)

	s.POST("/role", system.RoleCreate)
	s.PUT("/role", system.RoleUpdate)
	s.DELETE("/role/:id", system.RoleDelete)
	s.GET("/role/list", system.RoleList)
	s.POST("/role/auth", system.RoleAuth)
	s.GET("/role/auth/:id", system.RoleAuthDetail)
	s.PUT("/role/:id/default-router", system.RoleSetDefaultRouter)

	s.POST("/menu", system.MenuCreate)
	s.PUT("/menu", system.MenuUpdate)
	s.DELETE("/menu/:id", system.MenuDelete)
	s.GET("/menu/tree", system.MenuTree)

	s.POST("/mch", system.MchCreate)
	s.PUT("/mch", system.MchUpdate)
	s.PUT("/mch/status", system.MchChangeStatus)
	s.GET("/mch/:id", system.MchDetail)
	s.GET("/mch/no/:mchNo", system.MchDetailByNo)
	s.GET("/mch/list", system.MchList)
}
