package api

import (
	"github.com/gin-gonic/gin"
	"github.com/lihongsheng/pay-gateway/plugin/payment/bootstrap"

	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/utils/response"
)

// TotalRequest 统计请求量
// @Tags 支付管理
// @Summary 统计请求量
// @Security BearerAuth
// @Produce json
// @Param data query dto.MchTradeStatisticRequest true "请求参数"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/dashboard/total_request [get]
func TotalRequest(c *gin.Context) {
	var req dto.MchTradeStatisticRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.Fail(c, err.Error())
		return
	}
	user := GetUserInfo(c)
	if user.ISMch() {
		req.MchNo = user.HaveMchNo
	}
	data, err := enter.ServiceApiApp.TradeStatisticsService.GetAllRequestOrder(c.Request.Context(), req.MchNo, req.StartTime, req.EndTime)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OK(c, data)
}

// DashboardIndex 支付概览
// @Tags 支付管理
// @Summary 支付概览
// @Security BearerAuth
// @Produce json
// @Param data query dto.MchTradeStatisticRequest true "请求参数"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/dashboard/index [get]
func DashboardIndex(c *gin.Context) {
	var req dto.MchTradeStatisticRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.Fail(c, err.Error())
		return
	}
	user := GetUserInfo(c)
	if user.ISMch() {
		response.Fail(c, "无权限")
		return
	}
	data, err := enter.ServiceApiApp.TradeStatisticsService.CountGroup(c.Request.Context(), req.StartTime, req.EndTime)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OK(c, data)
}

// MchIndex 商户支付统计
// @Tags 支付管理
// @Summary 商户支付统计
// @Security BearerAuth
// @Produce json
// @Param data query dto.MchTradeStatisticRequest true "请求参数"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/dashboard/mch-index [get]
func MchIndex(c *gin.Context) {
	var req dto.MchTradeStatisticRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.Fail(c, err.Error())
		return
	}
	user := GetUserInfo(c)
	if user.ISMch() {
		req.MchNo = user.HaveMchNo
	}
	if err := user.Validate(); err != nil {
		response.Fail(c, err.Error())
		return
	}
	data, err := enter.ServiceApiApp.TradeStatisticsService.CountGroupMch(c.Request.Context(), req.MchNo, req.StartTime, req.EndTime)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OK(c, data)
}

// MchAppIndex 应用支付统计
// @Tags 支付管理
// @Summary 应用支付统计
// @Security BearerAuth
// @Produce json
// @Param data query dto.MchTradeStatisticRequest true "请求参数"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/dashboard/mch-app-index [get]
func MchAppIndex(c *gin.Context) {
	var req dto.MchTradeStatisticRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.Fail(c, err.Error())
		return
	}
	user := GetUserInfo(c)
	if user.ISMch() {
		req.MchNo = user.HaveMchNo
	}
	if err := user.Validate(); err != nil {
		response.Fail(c, err.Error())
		return
	}
	data, err := enter.ServiceApiApp.TradeStatisticsService.CountGroupMchApp(c.Request.Context(), req.MchNo, req.AppNo, req.StartTime, req.EndTime)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OK(c, data)
}

// MchAppAccountAllIndex 渠道支付统计
// @Tags 支付管理
// @Summary 渠道支付统计
// @Security BearerAuth
// @Produce json
// @Param data query dto.MchTradeStatisticRequest true "请求参数"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/dashboard/mch-app-account-all-index [get]
func MchAppAccountAllIndex(c *gin.Context) {
	var req dto.MchTradeStatisticRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.Fail(c, err.Error())
		return
	}
	user := GetUserInfo(c)
	if user.ISMch() {
		req.MchNo = user.HaveMchNo
	}
	if err := user.Validate(); err != nil {
		response.Fail(c, err.Error())
		return
	}
	data, err := enter.ServiceApiApp.TradeStatisticsService.CountGroupMchAppAccount(c.Request.Context(), req.MchNo, req.AppNo, req.StartTime, req.EndTime)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OK(c, data)
}

// SearchIndex 查询支付统计
// @Tags 支付管理
// @Summary 查询支付统计
// @Security BearerAuth
// @Produce json
// @Param data query dto.MchTradeStatisticRequest true "请求参数"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/dashboard/search [get]
func SearchIndex(c *gin.Context) {
	var req dto.MchTradeStatisticRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.Fail(c, err.Error())
		return
	}
	user := GetUserInfo(c)
	// 商户用户只能查询自身统计，平台用户保留请求中的商户筛选条件。
	if user.ISMch() {
		req.MchNo = user.HaveMchNo
	}
	if err := user.Validate(); err != nil {
		response.Fail(c, err.Error())
		return
	}
	data, err := enter.ServiceApiApp.TradeStatisticsService.SearchDashboard(c.Request.Context(), &req)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OK(c, data)
}
