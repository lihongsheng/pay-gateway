package example

import (
	dtoExample "github.com/lihongsheng/pay-gateway/plugin/example/dto"
	serviceExample "github.com/lihongsheng/pay-gateway/plugin/example/service"
	"strconv"

	"github.com/lihongsheng/pay-gateway/utils/response"

	"github.com/gin-gonic/gin"
)

// @Summary 新增笔记
// @Tags 示例插件
// @Accept json
// @Produce json
// @Param body body dtoExample.NoteCreateReq true "笔记"
// @Success 200 {object} response.Body
// @Security BearerAuth
// @Router /private/v1/plugin/example/note [post]
func create(c *gin.Context) {
	var req dtoExample.NoteCreateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, err.Error())
		return
	}
	n, err := serviceExample.DefaultNote.Create(req)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OK(c, n)
}

// @Summary 删除笔记
// @Tags 示例插件
// @Produce json
// @Param id path int true "笔记 ID"
// @Success 200 {object} response.Body
// @Security BearerAuth
// @Router /private/v1/plugin/example/note/{id} [delete]
func del(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	// 先排除负数和零，再转成无符号主键交给服务层。
	if err != nil || id <= 0 {
		response.Fail(c, "invalid id")
		return
	}
	if err := serviceExample.DefaultNote.Delete(uint(id)); err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OKMsg(c, "ok")
}

// @Summary 获取笔记列表
// @Tags 示例插件
// @Produce json
// @Success 200 {object} response.Body
// @Security BearerAuth
// @Router /private/v1/plugin/example/note/list [get]
func list(c *gin.Context) {
	ns, err := serviceExample.DefaultNote.List()
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OK(c, gin.H{"list": ns, "total": len(ns)})
}
