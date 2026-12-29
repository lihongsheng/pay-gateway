package api

import (
	"github.com/gin-gonic/gin"
	"github.com/lihongsheng/pay-gateway/plugin/payment/bootstrap"
	"go.uber.org/zap"

	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"github.com/lihongsheng/pay-gateway/utils/response"
)

// GetTradeOrder 订单详情
// @Tags 支付管理
// @Summary 订单详情
// @Security BearerAuth
// @Produce json
// @Param mch_no query string true "mch_no"
// @Param order_no query string true "order_no"
// @Param app_no query string true "app_no"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/trade [get]
func GetTradeOrder(c *gin.Context) {
	mchNo := c.Query("mch_no")
	orderNo := c.Query("order_no")
	appNo := c.Query("app_no")
	user := GetUserInfo(c)
	if user.ISMch() {
		mchNo = user.HaveMchNo
	}
	if mchNo == "" || orderNo == "" {
		response.Fail(c, "mch_no or order_no is empty")
		return
	}

	detail, err := enter.ServiceApiApp.TradeOrderService.Detail(c.Request.Context(), mchNo, appNo, orderNo)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OK(c, detail)
}

// SearchTradeOrder 查询订单列表
// @Tags 支付管理
// @Summary 查询订单列表
// @Security BearerAuth
// @Produce json
// @Param data query dto.TradeSearchRequest true "请求参数"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/trade/search [get]
func SearchTradeOrder(c *gin.Context) {
	var req dto.TradeSearchRequest
	err := c.ShouldBindQuery(&req)
	if err != nil {
		response.Fail(c, err.Error())
	}
	user := GetUserInfo(c)
	// 在查询明细和总数前统一限定商户范围，两个查询都以登录身份为准。
	if user.ISMch() {
		req.MchNo = user.HaveMchNo
	}
	if err := user.Validate(); err != nil {
		response.Fail(c, err.Error())
		return
	}
	detail, err := enter.ServiceApiApp.TradeOrderService.Search(c.Request.Context(), &req)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	count, err := enter.ServiceApiApp.TradeOrderService.Count(c.Request.Context(), &req)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OK(c, PageResult{
		List:     detail,
		Total:    count,
		Page:     req.Page,
		PageSize: req.PageSize,
	})
}

// TradeRefund 提交退款
// @Tags 支付管理
// @Summary 提交退款
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param data body dto.Refund true "请求参数"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/refund [post]
func TradeRefund(c *gin.Context) {
	l := log.WithCtx(c.Request.Context())
	var req dto.Refund
	err := c.ShouldBindJSON(&req)
	if err != nil {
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
	detail, err := enter.ServiceApiApp.TradeRefundService.Refund(c.Request.Context(), &req)
	if err != nil {
		l.Error("refundErr", zap.Error(err), zap.Any("req", req))
		response.Fail(c, err.Error())
		return
	}
	response.OK(c, detail)
}

// TradeRefundDetail 退款详情
// @Tags 支付管理
// @Summary 退款详情
// @Security BearerAuth
// @Produce json
// @Param mch_no query string true "mch_no"
// @Param trade_no query string true "trade_no"
// @Param app_no query string true "app_no"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/refund [get]
func TradeRefundDetail(c *gin.Context) {
	mchNo := c.Query("mch_no")
	tradeNo := c.Query("trade_no")
	appNO := c.Query("app_no")
	user := GetUserInfo(c)
	if user.ISMch() {
		mchNo = user.HaveMchNo
	}
	if mchNo == "" || tradeNo == "" || appNO == "" {
		response.Fail(c, "mch_no or trade_no is empty")
		return
	}
	detail, err := enter.ServiceApiApp.TradeRefundService.Detail(c.Request.Context(), mchNo, appNO, tradeNo)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OK(c, detail)
}

// TradeRefundSearch 查询退款列表
// @Tags 支付管理
// @Summary 查询退款列表
// @Security BearerAuth
// @Produce json
// @Param data query dto.RefundSearchRequest true "请求参数"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/refund/search [get]
func TradeRefundSearch(c *gin.Context) {
	var req dto.RefundSearchRequest
	err := c.ShouldBindQuery(&req)
	if err != nil {
		response.Fail(c, err.Error())
	}
	user := GetUserInfo(c)
	if user.ISMch() {
		req.MchNo = user.HaveMchNo
	}
	if err := user.Validate(); err != nil {
		response.Fail(c, err.Error())
		return
	}
	detail, err := enter.ServiceApiApp.TradeRefundService.Search(c.Request.Context(), &req)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	count, err := enter.ServiceApiApp.TradeRefundService.Count(c.Request.Context(), &req)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OK(c, PageResult{
		List:     detail,
		Total:    count,
		Page:     req.Page,
		PageSize: req.PageSize,
	})
}

// GetAvailableRefundAmount 查询可退金额
// @Tags 支付管理
// @Summary 查询可退金额
// @Security BearerAuth
// @Produce json
// @Param mch_no query string true "mch_no"
// @Param order_no query string true "order_no"
// @Param app_no query string true "app_no"
// @Success 200 {object} response.Body
// @Router /private/v1/plugin/payment/refund/amount [get]
func GetAvailableRefundAmount(c *gin.Context) {
	mchNo := c.Query("mch_no")
	orderNo := c.Query("order_no")
	appNo := c.Query("app_no")
	if mchNo == "" || orderNo == "" || appNo == "" {
		response.Fail(c, "mch_no or order_no is empty")
		return
	}
	amount, err := enter.ServiceApiApp.TradeRefundService.AvailableRefundAmount(c.Request.Context(), mchNo, appNo, orderNo)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OK(c, amount)
}
