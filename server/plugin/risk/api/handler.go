package api

import (
	"github.com/gin-gonic/gin"
	"github.com/lihongsheng/pay-gateway/enum"
	"github.com/lihongsheng/pay-gateway/plugin/risk/application"
	"github.com/lihongsheng/pay-gateway/plugin/risk/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/risk/dto"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"github.com/lihongsheng/pay-gateway/utils/jwt"
	"github.com/lihongsheng/pay-gateway/utils/response"
	"strconv"
)

type Handler struct{ Service *application.Service }

func (h *Handler) Platform(c *gin.Context) {
	user, err := jwt.GetUser(c.Request.Context())
	if err != nil || user.SystemType != enum.SystemTypePlatform || user.ID == 0 {
		c.Abort()
		response.Fail(c, "仅平台可管理风控")
		return
	}
	if h.Service == nil {
		c.Abort()
		response.Fail(c, "风控服务尚未就绪")
		return
	}
	c.Next()
}

// @Summary 查询风控字段及应用
// @Tags Risk
// @Security BearerAuth
// @Produce json
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/risk/schema [get]
func (h *Handler) Schema(c *gin.Context) {

	apps, err := h.Service.Data.Applications(c.Request.Context())
	if err != nil {
		response.Fail(c, "应用查询失败")
		return
	}
	response.OK(c, gin.H{"engines": []string{"builtin", "expr"}, "schemaVersion": 1, "engineVersion": "v1", "applications": apps, "definitionSchema": rules.Schema()})
}

// @Summary 查询风控规则
// @Tags Risk
// @Security BearerAuth
// @Produce json
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/risk/rule/search [get]
func (h *Handler) List(c *gin.Context) {

	rows, err := h.Service.Store.List(c.Request.Context(), "", "")
	if err != nil {
		response.Fail(c, "规则查询失败")
		return
	}
	response.OK(c, rows)
}

// @Summary 保存风控规则
// @Tags Risk
// @Security BearerAuth
// @Produce json
// @Accept json
// @Param data body entity.Policy true "操作参数"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/risk/rule [post]
func (h *Handler) Save(c *gin.Context) {
	var req entity.Policy
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "请求参数无效")
		return
	}
	if err := h.Service.Save(c.Request.Context(), req); err != nil {
		response.Fail(c, "保存失败，请检查应用、规则条件与版本，编辑前需先停用")
		return
	}
	response.OKMsg(c, "已保存，启用后生效")
}

// @Summary 启停风控规则
// @Tags Risk
// @Security BearerAuth
// @Produce json
// @Accept json
// @Param data body dto.Toggle true "操作参数"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/risk/rule/status [post]
func (h *Handler) Toggle(c *gin.Context) {
	var req dto.Toggle
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "请求参数无效")
		return
	}
	if err := h.Service.Toggle(c.Request.Context(), req.ID, req.Version, *req.Enabled); err != nil {
		response.Fail(c, "规则已变化或配置无效，请刷新后重试")
		return
	}
	response.OKMsg(c, "状态已更新")
}

// @Summary 查询风控记录
// @Tags Risk
// @Security BearerAuth
// @Produce json
// @Param page query int false "页码"
// @Param keyword query string false "订单、商户或应用编号"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/risk/case/search [get]
func (h *Handler) Cases(c *gin.Context) {

	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 || page > 1000000 {
		response.Fail(c, "页码无效")
		return
	}
	rows, total, err := h.Service.Store.Cases(c.Request.Context(), c.Query("keyword"), page)
	if err != nil {
		response.Fail(c, "记录查询失败")
		return
	}
	response.OK(c, gin.H{"rows": rows, "total": total})
}

// @Summary 处理待复核订单
// @Tags Risk
// @Security BearerAuth
// @Produce json
// @Accept json
// @Param data body dto.Review true "操作参数"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/risk/case/review [post]
func (h *Handler) Review(c *gin.Context) {
	var req dto.Review
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "请求参数无效")
		return
	}
	// 复核人取自当前登录身份，客户端只提交记录编号和复核结论。
	user, _ := jwt.GetUser(c.Request.Context())
	if err := h.Service.Store.Review(c.Request.Context(), req.ID, user.ID, req.Status); err != nil {
		response.Fail(c, "复核失败，请刷新记录")
		return
	}
	response.OKMsg(c, "复核完成")
}
