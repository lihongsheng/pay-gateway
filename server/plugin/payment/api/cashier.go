package api

import (
	"github.com/gin-gonic/gin"
	"github.com/lihongsheng/pay-gateway/plugin/payment/bootstrap"

	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/errors"
	"github.com/lihongsheng/pay-gateway/utils/response"
)

func CashierRedirectUrl(c *gin.Context) {
	var req public.AggregateRedirectUrlRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		FailMessage(errors.ErrCodeInvalidParam, err.Error(), c)
		return
	}
	r, err := enter.ServiceApiApp.Aggregate.GetRedirectUrl(c.Request.Context(), &req, enum.CashierPayment)
	if err != nil {
		FailErrMessage(err, c)
		return
	}
	response.OK(c, r)
}

func CashierCreate(c *gin.Context) {
	var req public.CashierCreateOrder
	if err := c.ShouldBindJSON(&req); err != nil {
		FailMessage(errors.ErrCodeInvalidParam, err.Error(), c)
		return
	}
	r, err := enter.ServiceApiApp.CashierService.Create(c.Request.Context(), &req)
	if err != nil {
		FailErrMessage(err, c)
		return
	}
	response.OK(c, r)
}

func CashierPayment(c *gin.Context) {
	var req public.CashierPaymentOrder
	if err := c.ShouldBindJSON(&req); err != nil {
		FailMessage(errors.ErrCodeInvalidParam, err.Error(), c)
		return
	}
	r, err := enter.ServiceApiApp.CashierService.Payment(c.Request.Context(), &req)
	if err != nil {
		FailErrMessage(err, c)
		return
	}
	response.OK(c, r)
}

func CashierQuery(c *gin.Context) {
	var req public.CashierQueryOrder
	if err := c.ShouldBindQuery(&req); err != nil {
		FailMessage(errors.ErrCodeInvalidParam, err.Error(), c)
		return
	}
	r, err := enter.ServiceApiApp.CashierService.Query(c.Request.Context(), &req)
	if err != nil {
		FailErrMessage(err, c)
		return
	}
	response.OK(c, r)
}

// CashierSession godoc
// @Summary 获取收银台订单、可用钱包和支付状态
// @Tags 收银台
// @Param token query string true "订单令牌"
// @Param order_no query string true "商户订单号"
// @Param status_only query bool false "跳过支付方式筛选"
// @Success 200 {object} response.Body{data=public.CashierSession}
// @Router /public/v1/cashier/session [get]
func CashierSession(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req public.CashierQueryOrder
	if err := c.ShouldBindQuery(&req); err != nil {
		FailMessage(errors.ErrCodeInvalidParam, "订单参数无效", c)
		return
	}
	r, err := enter.ServiceApiApp.CashierService.Session(c.Request.Context(), &req, c.Query("status_only") == "true")
	if err != nil {
		FailErrMessage(err, c)
		return
	}
	response.OK(c, r)
}
