package api

import (
	"github.com/gin-gonic/gin"
	"github.com/lihongsheng/pay-gateway/plugin/cashier/application"
	"github.com/lihongsheng/pay-gateway/plugin/payment/contract"
	"github.com/lihongsheng/pay-gateway/utils/response"
)

type Handler struct {
	Orders  contract.Checkout
	Service application.Service
}

func reply(c *gin.Context, data any, err error) {
	if err == nil {
		response.OK(c, data)
		return
	}
	if e, ok := err.(*contract.PaymentError); ok {
		response.FailCode(c, e.Code, e.Message)
		return
	}
	response.Fail(c, "收银台服务暂不可用")
}

func (h *Handler) Redirect(c *gin.Context) {
	var req contract.CheckoutRedirect
	if err := c.ShouldBindQuery(&req); err != nil {
		response.FailCode(c, contract.InvalidParam, err.Error())
		return
	}
	result, err := h.Orders.Redirect(c.Request.Context(), &req)
	reply(c, result, err)
}

func (h *Handler) Payment(c *gin.Context) {
	var req contract.CheckoutPayment
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailCode(c, contract.InvalidParam, err.Error())
		return
	}
	result, err := h.Orders.Payment(c.Request.Context(), &req)
	reply(c, result, err)
}

func (h *Handler) Query(c *gin.Context) {
	var req contract.CheckoutQuery
	if err := c.ShouldBindQuery(&req); err != nil {
		response.FailCode(c, contract.InvalidParam, err.Error())
		return
	}
	result, err := h.Orders.Query(c.Request.Context(), &req)
	reply(c, result, err)
}

// Session godoc
// @Summary 获取收银台订单、主题、可用钱包和支付状态
// @Tags 收银台
// @Param token query string true "订单令牌"
// @Param order_no query string true "商户订单号"
// @Param status_only query bool false "跳过主题和支付方式筛选"
// @Success 200 {object} response.Body{data=application.Session}
// @Router /public/v1/cashier/session [get]
func (h *Handler) Session(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req contract.CheckoutQuery
	if err := c.ShouldBindQuery(&req); err != nil || req.Token == "" || req.OrderNo == "" {
		response.FailCode(c, contract.InvalidParam, "订单参数无效")
		return
	}
	ctx := c.Request.Context()
	statusOnly := c.Query("status_only") == "true"
	// 令牌和订单归属由支付服务校验，展示层只使用校验通过的快照。
	snapshot, err := h.Orders.Snapshot(ctx, &req, statusOnly)
	if err != nil {
		reply(c, nil, err)
		return
	}
	view, err := h.Service.Present(ctx, snapshot, statusOnly)
	reply(c, view, err)
}
