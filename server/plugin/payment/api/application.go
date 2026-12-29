package api

import (
	"github.com/gin-gonic/gin"
	"github.com/lihongsheng/pay-gateway/plugin/payment/bootstrap"
	"go.uber.org/zap"

	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	payUtils "github.com/lihongsheng/pay-gateway/plugin/payment/utils"
	"github.com/lihongsheng/pay-gateway/utils/response"
)

func GenAppSecret(c *gin.Context) {
	secret, err := payUtils.GenAesHexStr(32)
	if err != nil {
		response.Fail(c, "生成密钥失败")
		return
	}
	response.OK(c, secret)
}

// GetAppInfo 查询应用
// @Tags 支付管理
// @Summary 查询应用
// @Security BearerAuth
// @Produce json
// @Param app_no query string true "app_no"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/application [get]
func GetAppInfo(c *gin.Context) {
	appNO := c.Query("app_no")
	if appNO == "" {
		response.Fail(c, "参数错误")
		return
	}
	user := GetUserInfo(c)
	info, err := enter.ServiceApiApp.AppService.Get(c.Request.Context(), appNO)
	if err != nil {
		zap.L().Error("查询失败!", zap.Error(err))
		response.Fail(c, "查询失败")
		return
	}
	// 验证用户是否有权限访问此应用
	if err := user.ISHaveMchID(info.MchNo); err != nil {
		response.Fail(c, "无权限")
		return
	}

	response.OK(c, info)
}

// SearchApplication 查询应用列表
// @Tags 支付管理
// @Summary 查询应用列表
// @Security BearerAuth
// @Produce json
// @Param data query dto.ApplicationQueryRequest true "请求参数"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/application/search [get]
func SearchApplication(c *gin.Context) {
	var req dto.ApplicationQueryRequest
	err := c.ShouldBindQuery(&req)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	if req.PageSize < 1 {
		req.PageSize = 10
	}
	if req.Page < 1 {
		req.Page = 1
	}
	user := GetUserInfo(c)
	// 商户登录时用当前身份覆盖查询参数，列表与总数共用这一商户范围。
	if user.ISMch() {
		req.MchNo = user.HaveMchNo
	}
	info, err := enter.ServiceApiApp.AppService.Search(c.Request.Context(), &req)
	if err != nil {
		zap.L().Error("查询失败!", zap.Error(err))
		response.Fail(c, "查询失败")
		return
	}
	count, err := enter.ServiceApiApp.AppService.Count(c.Request.Context(), &req)
	response.OK(c, PageResult{
		List:     info,
		Total:    count,
		Page:     req.Page,
		PageSize: req.PageSize,
	})
}

// SaveApplication 保存应用
// @Tags 支付管理
// @Summary 保存应用
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param data body dto.ApplicationCreateRequest true "请求参数"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/application [post]
func SaveApplication(c *gin.Context) {
	var req dto.ApplicationCreateRequest
	err := c.ShouldBindJSON(&req)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	user := GetUserInfo(c)
	if user.ISMch() {
		req.MchNo = user.HaveMchNo
	}
	if enter.ServiceApiApp == nil {
		response.Fail(c, "请先注册插件")
		return
	}
	_, err = enter.ServiceApiApp.AppService.Save(c.Request.Context(), &req)
	if err != nil {
		zap.L().Error("保存失败!", zap.Error(err))
		response.Fail(c, "保存失败")
		return
	}
	response.OKMsg(c, "更新成功")
}

// ChangeAppStatus 修改应用状态
// @Tags 支付管理
// @Summary 修改应用状态
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param data body dto.ApplicationStatusRequest true "请求参数"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/application/status [post]
func ChangeAppStatus(c *gin.Context) {
	var req dto.ApplicationStatusRequest
	err := c.ShouldBindJSON(&req)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	user := GetUserInfo(c)
	err = enter.ServiceApiApp.AppService.ChangeStatus(c.Request.Context(), req.ID, req.Status, user)
	if err != nil {
		zap.L().Error("改变失败!", zap.Error(err))
		response.Fail(c, "改变失败")
		return
	}
	response.OKMsg(c, "更新成功")
}

// GetQrCode 生成应用二维码
// @Tags 支付管理
// @Summary 生成应用二维码
// @Security BearerAuth
// @Produce json
// @Param app_no query string true "app_no"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/application/qrcode [get]
func GetQrCode(c *gin.Context) {
	appNO := c.Query("app_no")
	if appNO == "" {
		response.Fail(c, "参数错误")
		return
	}

	u, err := enter.ServiceApiApp.Aggregate.GenQrCode(c.Request.Context(), appNO)
	if err != nil {
		zap.L().Error("GetQrCode", zap.Error(err))
		response.Fail(c, "获取二维码失败："+err.Error())
		return
	}
	response.OK(c, u)
}
