package public

import (
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/errors"
	"github.com/lihongsheng/payment-sdk/enum/refund"
)

// RefundRequest 商户对原支付单发起退款的参数。
type RefundRequest struct {
	OrderNo        string          `json:"order_no"`         // 商户订单号，在商户和应用范围内定位订单
	RefundNo       string          `json:"refund_no"`        // 商户退款单号，同一退款请求重试时保持不变
	Amount         Amount          `json:"amount"`           // 本次退款金额，币种留空时沿用原支付单
	Reason         string          `json:"reason"`           // 退款原因
	PassBackParams string          `json:"pass_back_params"` // 商户随交易提交的透传参数
	NotifyUrl      string          `json:"notify_url"`       // 商户接收异步结果通知的地址
	AppNo          string          `json:"app_no"`           // 商户下的应用编号
	MchNo          string          `json:"-"`                // 服务端从应用归属确定的商户编号
	RefundFrom     enum.RefundFrom `json:"-"`                // 退款发起来源，区分商户接口和管理后台
}

// Validate 检查应用、原订单、退款单号及正数退款金额。
func (r RefundRequest) Validate() error {
	if r.AppNo == "" {
		return errors.NewError(errors.ErrCodeInvalidParam, "app_no不能为空")
	}
	if r.OrderNo == "" {
		return errors.NewError(errors.ErrCodeInvalidParam, "order_no不能为空")
	}
	if r.RefundNo == "" {
		return errors.NewError(errors.ErrCodeInvalidParam, "refund_no不能为空")
	}
	if r.Amount.Total <= 0 {
		return errors.NewError(errors.ErrCodeInvalidParam, "amount.total不能小于0")
	}
	return nil
}

// RefundQueryRequest 在应用内按商户退款号或网关退款号查询。
type RefundQueryRequest struct {
	RefundTradeNo string `json:"refund_trade_no" form:"refund_trade_no"` // 网关退款交易号
	RefundNo      string `json:"refund_no" form:"refund_no"`             // 商户退款单号，与网关退款交易号至少提供一个
	AppNo         string `json:"app_no" form:"app_no"`                   // 商户下的应用编号
	MchNo         string `json:"-" form:"-"`                             // 服务端从应用归属确定的商户编号
}

// Validate 要求提供应用编号及至少一种退款单标识。
func (r RefundQueryRequest) Validate() error {
	if r.AppNo == "" {
		return errors.NewError(errors.ErrCodeInvalidParam, "app_no不能为空")
	}
	if r.RefundNo == "" && r.RefundTradeNo == "" {
		return errors.NewError(errors.ErrCodeInvalidParam, "trade_no或refund_no不能为空")
	}
	return nil
}

// RefundResponse 退款结果和对应的原支付金额。
type RefundResponse struct {
	OrderNo          string        `json:"order_no"`            // 商户订单号，在商户和应用范围内定位订单
	RefundNo         string        `json:"refund_no"`           // 商户退款单号，同一退款请求重试时保持不变
	Amount           Amount        `json:"amount"`              // 本次退款金额及币种
	Status           refund.Status `json:"refund_status"`       // 退款处理状态
	RefundTradeNo    string        `json:"refund_trade_no"`     // 网关退款交易号
	RefundOutTradeNo string        `json:"refund_out_trade_no"` // 退款渠道返回的退款流水号
	OrderAmount      Amount        `json:"order_amount"`        // 原支付单金额及币种
	PassBackParams   string        `json:"pass_back_params"`    // 商户随交易提交的透传参数
}
