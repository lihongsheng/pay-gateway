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
	_ = (*modelSys.SysMenu)(nil)
	_ = (*dtoSys.MenuTreeResp)(nil)
)

// MenuCreate 新增菜单
// @Summary      新增菜单
// @Tags         菜单管理
// @Accept       json
// @Produce      json
// @Param        body  body      dtoSys.MenuCreateReq  true  "菜单信息"
// @Success      200   {object}  response.Body{data=modelSys.SysMenu}
// @Security     BearerAuth
// @Router       /private/v1/system/menu [post]
func MenuCreate(c *gin.Context) {
	var req dtoSys.MenuCreateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, err.Error())
		return
	}
	// 如果前端没有传 system_type，从 JWT 中取（商户管理员）
	if req.SystemType == 0 {
		if u, err := jwt.GetUser(c.Request.Context()); err == nil {
			req.SystemType = u.SystemType
		}
	}
	m, err := serviceSys.DefaultMenu.Create(req)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OK(c, m)
}

// MenuUpdate 更新菜单
// @Summary      更新菜单
// @Tags         菜单管理
// @Accept       json
// @Produce      json
// @Param        body  body      dtoSys.MenuUpdateReq  true  "菜单信息"
// @Success      200   {object}  response.Body
// @Security     BearerAuth
// @Router       /private/v1/system/menu [put]
func MenuUpdate(c *gin.Context) {
	var req dtoSys.MenuUpdateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "invalid body")
		return
	}
	if err := serviceSys.DefaultMenu.Update(req); err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OKMsg(c, "ok")
}

// MenuDelete 递归删除菜单节点及全部子孙
// @Summary      删除菜单（递归删除子节点）
// @Tags         菜单管理
// @Produce      json
// @Param        id   path      int  true  "菜单ID"
// @Success      200  {object}  response.Body
// @Security     BearerAuth
// @Router       /private/v1/system/menu/{id} [delete]
func MenuDelete(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := serviceSys.DefaultMenu.Delete(id); err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OKMsg(c, "ok")
}

// MenuTree 指定系统类型的菜单树
// @Summary      获取指定系统类型的菜单树
// @Tags         菜单管理
// @Produce      json
// @Success      200  {object}  response.Body{data=dtoSys.MenuTreeResp}
// @Security     BearerAuth
// @Param        system_type  query  int  false  "系统类型（0 平台，1 商户，2 代理）"
// @Router       /private/v1/system/menu/tree [get]
func MenuTree(c *gin.Context) {
	var req dtoSys.MenuTreeReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.Fail(c, err.Error())
		return
	}
	user, err := jwt.GetUser(c.Request.Context())
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	if user.SystemType != enum.SystemTypePlatform {
		req.SystemType = int(user.SystemType)
	}
	resp, err := serviceSys.DefaultMenu.TreeBySystemType(req.SystemType)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OK(c, resp)
}
