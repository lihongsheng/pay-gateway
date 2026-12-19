package system

import (
	dtoSys "github.com/lihongsheng/pay-gateway/dto/system"
	"github.com/lihongsheng/pay-gateway/enum"
	modelSys "github.com/lihongsheng/pay-gateway/model/system"
	serviceSys "github.com/lihongsheng/pay-gateway/service/system"
	"github.com/lihongsheng/pay-gateway/utils/jwt"
	"github.com/lihongsheng/pay-gateway/utils/response"

	"github.com/gin-gonic/gin"
)

// swagger type hints
var (
	_ = (*modelSys.SysRole)(nil)
	_ = (*dtoSys.RoleListResp)(nil)
	_ = (*dtoSys.RoleAuthDetailResp)(nil)
)

// RoleCreate 新增角色
// @Summary      新增角色
// @Tags         角色管理
// @Accept       json
// @Produce      json
// @Param        body  body      dtoSys.RoleCreateReq  true  "角色信息"
// @Success      200   {object}  response.Body{data=modelSys.SysRole}
// @Security     BearerAuth
// @Router       /private/v1/system/role [post]
func RoleCreate(c *gin.Context) {
	var req dtoSys.RoleCreateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, err.Error())
		return
	}
	u, err := jwt.GetUser(c.Request.Context())
	if err != nil {
		response.FailHTTP(c, 401, response.CodeUnauthorized, err.Error())
		return
	}
	mchID := u.MchID
	sysType := u.SystemType
	if u.SystemType == enum.SystemTypePlatform {
		if req.MchID > 0 {
			mchID = req.MchID
		}
		if req.SystemType > 0 {
			sysType = req.SystemType
		}
	}
	r, err := serviceSys.DefaultRole.Create(req, mchID, sysType)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OK(c, r)
}

// RoleUpdate 更新角色
// @Summary      更新角色
// @Tags         角色管理
// @Accept       json
// @Produce      json
// @Param        body  body      dtoSys.RoleUpdateReq  true  "角色信息"
// @Success      200   {object}  response.Body
// @Security     BearerAuth
// @Router       /private/v1/system/role [put]
func RoleUpdate(c *gin.Context) {
	var req dtoSys.RoleUpdateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "invalid body")
		return
	}
	if err := serviceSys.DefaultRole.Update(req); err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OKMsg(c, "ok")
}

// RoleDelete 删除角色
// @Summary      删除角色
// @Tags         角色管理
// @Produce      json
// @Param        id   path      int  true  "角色ID"
// @Success      200  {object}  response.Body
// @Security     BearerAuth
// @Router       /private/v1/system/role/{id} [delete]
func RoleDelete(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := serviceSys.DefaultRole.Delete(id); err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OKMsg(c, "ok")
}

// RoleList 角色列表
// @Summary      角色列表
// @Tags         角色管理
// @Produce      json
// @Success      200  {object}  response.Body{data=dtoSys.RoleListResp}
// @Security     BearerAuth
// @Param        system_type  query  int  false  "系统类型（0 平台，1 商户，2 代理）"
// @Param        mch_id       query  int  false  "商户 ID"
// @Router       /private/v1/system/role/list [get]
func RoleList(c *gin.Context) {
	u, err := jwt.GetUser(c.Request.Context())
	if err != nil {
		response.FailHTTP(c, 401, response.CodeUnauthorized, err.Error())
		return
	}
	var req dtoSys.RoleListReq
	_ = c.ShouldBindQuery(&req)
	if req.SystemType == 0 {
		req.SystemType = int(u.SystemType)
	}
	if req.MchID == 0 {
		req.MchID = u.MchID
	}
	resp, err := serviceSys.DefaultRole.List(req)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OK(c, resp)
}

// RoleAuth 设置角色的菜单/API 权限
// @Summary      设置角色的菜单/API 权限
// @Tags         角色管理
// @Accept       json
// @Produce      json
// @Param        body  body      dtoSys.RoleAuthReq  true  "授权参数"
// @Success      200   {object}  response.Body
// @Security     BearerAuth
// @Router       /private/v1/system/role/auth [post]
func RoleAuth(c *gin.Context) {
	var req dtoSys.RoleAuthReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, err.Error())
		return
	}
	if err := serviceSys.DefaultRole.Auth(req); err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OKMsg(c, "ok")
}

// RoleAuthDetail 查询角色已分配的菜单/API
// @Summary      查询角色已分配的菜单/API
// @Tags         角色管理
// @Produce      json
// @Param        id   path      int  true  "角色ID"
// @Success      200  {object}  response.Body{data=dtoSys.RoleAuthDetailResp}
// @Security     BearerAuth
// @Router       /private/v1/system/role/auth/{id} [get]
func RoleAuthDetail(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	resp, err := serviceSys.DefaultRole.AuthDetail(id)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OK(c, resp)
}

// RoleSetDefaultRouter 设置角色默认首页路由
// @Summary      设置角色默认首页路由
// @Tags         角色管理
// @Accept       json
// @Produce      json
// @Param        id    path      int                          true  "角色ID"
// @Param        body  body      dtoSys.RoleSetDefaultRouterReq  true  "默认路由"
// @Success      200   {object}  response.Body
// @Security     BearerAuth
// @Router       /private/v1/system/role/{id}/default-router [put]
func RoleSetDefaultRouter(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req dtoSys.RoleSetDefaultRouterReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, err.Error())
		return
	}
	if err := serviceSys.DefaultRole.SetDefaultRouter(id, req.DefaultRouter); err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OKMsg(c, "ok")
}
