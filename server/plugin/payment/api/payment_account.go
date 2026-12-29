package api

import (
	"github.com/lihongsheng/pay-gateway/plugin/payment/bootstrap"
	"strconv"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/utils/response"
)

// GetPaymentAccount 查询支付渠道
// @Tags 支付管理
// @Summary 查询支付渠道
// @Security BearerAuth
// @Produce json
// @Param id query int true "id"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/payment_account [get]
func GetPaymentAccount(c *gin.Context) {
	ID := c.Query("id")
	id, err := strconv.Atoi(ID)
	if err != nil {
		zap.L().Error("参数错误!", zap.Error(err))
		response.Fail(c, "参数错误")
		return
	}
	user := GetUserInfo(c)
	info, err := enter.ServiceApiApp.PaymentAccount.Get(c.Request.Context(), int64(id))
	if err := user.ISHaveMchID(info.MchNo); err != nil {
		response.Fail(c, err.Error())
		return
	}
	if err != nil {
		zap.L().Error("查询失败!", zap.Error(err))
		response.Fail(c, "查询失败")
		return
	}
	response.OK(c, info)
}

// SavePaymentAccount 保存支付渠道
// @Tags 支付管理
// @Summary 保存支付渠道
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param data body dto.PaymentAccountCreateRequest true "请求参数"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/payment_account [post]
func SavePaymentAccount(c *gin.Context) {
	var req dto.PaymentAccountCreateRequest
	err := c.ShouldBindJSON(&req)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	user := GetUserInfo(c)
	// 商户不能通过请求体改变账号归属，服务层还会核对目标应用所属商户。
	if user.ISMch() {
		req.MchNo = user.HaveMchNo
	}
	err = enter.ServiceApiApp.PaymentAccount.Save(c.Request.Context(), &req)
	if err != nil {
		zap.L().Error("保存失败!", zap.Error(err), zap.Any("data", req))
		response.Fail(c, "保存失败"+err.Error())
		return
	}
	response.OKMsg(c, "保存成功")
}

// AccountList 查询应用渠道列表
// @Tags 支付管理
// @Summary 查询应用渠道列表
// @Security BearerAuth
// @Produce json
// @Param app_no query string true "app_no"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/payment_account/list [get]
func AccountList(c *gin.Context) {
	appNO := c.Query("app_no")
	if appNO == "" {
		response.Fail(c, "参数错误")
		return
	}
	user := GetUserInfo(c)

	info, err := enter.ServiceApiApp.PaymentAccount.GetAccountByAppNo(c.Request.Context(), appNO)
	if err != nil {
		zap.L().Error("查询失败!", zap.Error(err))
		response.Fail(c, "查询失败")
		return
	}
	for _, v := range info {
		if err := user.ISHaveMchID(v.MchNo); err != nil {
			response.Fail(c, err.Error())
			return
		}
	}
	response.OK(c, info)
}

// GetChannelConfig 获取渠道配置
// @Tags 支付管理
// @Summary 获取渠道配置
// @Security BearerAuth
// @Produce json
// @Param app_no query string true "app_no"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/payment_account/channel/config [get]
func GetChannelConfig(c *gin.Context) {
	appNO := c.Query("app_no")
	if appNO == "" {
		response.Fail(c, "参数错误")
		return
	}
	info, err := enter.ServiceApiApp.PaymentAccount.GetApplicationChannelConfig(c.Request.Context(), appNO)
	if err != nil {
		zap.L().Error("查询失败!", zap.Error(err))
		response.Fail(c, "查询失败")
		return
	}
	response.OK(c, info)
}

// GetChannelPaymentMethod 获取支付方式
// @Tags 支付管理
// @Summary 获取支付方式
// @Security BearerAuth
// @Produce json
// @Param channel query string true "channel"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/payment_account/channel/payment [get]
func GetChannelPaymentMethod(c *gin.Context) {
	channel := c.Query("channel")
	if channel == "" {
		response.Fail(c, "参数错误")
		return
	}
	info, err := enter.ServiceApiApp.PaymentAccount.GetPaymentProduct(channel)
	if err != nil {
		zap.L().Error("查询失败!", zap.Error(err))
		response.Fail(c, "查询失败")
		return
	}
	response.OK(c, info)
}

// GetTestQrCode 生成渠道测试二维码
// @Tags 支付管理
// @Summary 生成渠道测试二维码
// @Security BearerAuth
// @Produce json
// @Param app_no query string true "app_no"
// @Param account_no query string true "account_no"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/payment_account/test/qrcode [get]
func GetTestQrCode(c *gin.Context) {
	appNO := c.Query("app_no")
	accNO := c.Query("account_no")
	if appNO == "" || accNO == "" {
		response.Fail(c, "参数错误")
		return
	}
	u, order, err := enter.ServiceApiApp.Aggregate.GenTestQrCode(c.Request.Context(), appNO, accNO)
	if err != nil {
		zap.L().Error("GetQrCode", zap.Error(err))
		response.Fail(c, "获取二维码失败："+err.Error())
		return
	}
	response.OK(c, gin.H{"qr_link": u, "order_no": order})
}
