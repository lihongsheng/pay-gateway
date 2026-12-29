package public

import (
	"errors"
	"github.com/lihongsheng/payment-sdk/enum"
	"github.com/lihongsheng/payment-sdk/enum/payment"
)

// TestQrcode 后台生成测试订单
type TestQrcode struct {
	AppNo          string                 `json:"app_no" form:"app_no"`                   // 商户下的应用编号
	OrderNo        string                 `json:"order_no" form:"order_no"`               // 商户订单号，在商户和应用范围内定位订单
	Amount         int64                  `json:"amount" form:"amount"`                   // 支付金额，单位为分
	OrderTitle     string                 `json:"order_title" form:"order_title"`         // 测试订单标题
	PaymentMethod  payment.Payment        `json:"payment_method" form:"payment_method"`   // 支付方式，如微信或支付宝
	PaymentProduct payment.PaymentProduct `json:"payment_product" form:"payment_product"` // 支付产品，如 JSAPI、H5 或 APP
	AccountNo      string                 `json:"account_no" form:"account_no"`           // 收单账号编号
}

// QueryCheckoutPaymentMethod 查询支持的支付方式
type QueryCheckoutPaymentMethod struct {
	Country string `json:"country,omitempty"` // 账单国家的两位大写代码，如 CN、US

	PaymentMethod  payment.Payment        `json:"payment_method"`  // 支付方式，如微信或支付宝
	PaymentProduct payment.PaymentProduct `json:"payment_product"` // 支付产品，如 JSAPI、H5 或 APP
	Device         enum.Device            `json:"device"`          // 发起支付的设备或钱包环境
	System         enum.System            `json:"system"`          // 付款设备的操作系统
	AppNo          string                 `json:"app_no"`          // 商户下的应用编号
}

// Validate 要求提供应用编号，以及设备或完整的支付方式与产品组合。
func (q QueryCheckoutPaymentMethod) Validate() error {
	if q.AppNo == "" {
		return errors.New("app_no不能为空")
	}
	if (q.PaymentMethod == 0 || q.PaymentProduct == 0) && q.Device == "" {
		return errors.New("请传入 device 或者 payment_method 和 payment_product")
	}
	return nil
}

// QueryCheckoutPaymentMethodResponse 收银台可展示的支付方式和对应账号。
type QueryCheckoutPaymentMethodResponse struct {
	PaymentMethod payment.Payment `json:"payment_method"` // 支付方式，如微信或支付宝
	AccountNo     string          `json:"account_no"`     // 收单账号编号
	Icon          string          `json:"icon"`           // 支付方式图标
}
