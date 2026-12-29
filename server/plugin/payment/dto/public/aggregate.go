package public

import (
	errors2 "github.com/lihongsheng/pay-gateway/plugin/payment/errors"
	"github.com/lihongsheng/payment-sdk/enum"
	"github.com/lihongsheng/payment-sdk/enum/payment"
)

// AggregateRedirectUrlRequest 聚合支付或收银台生成钱包授权地址的参数。
type AggregateRedirectUrlRequest struct {
	Country string `form:"country" json:"country,omitempty"` // 账单国家的两位大写代码，如 CN、US

	Token           string                 `form:"token" json:"token" binding:"required"`      // 绑定应用或订单的加密令牌
	PaymentMethod   payment.Payment        `form:"payment_method" json:"payment_method"`       // 支付方式，如微信或支付宝
	PaymentProduct  payment.PaymentProduct `form:"payment_product" json:"payment_product"`     // 支付产品，如 JSAPI、H5 或 APP
	Device          enum.Device            `form:"device" json:"device"`                       // 发起支付的设备或钱包环境
	OrderNo         string                 `json:"order_no" form:"order_no"`                   // 商户订单号，在商户和应用范围内定位订单
	FilterAccountNo string                 `json:"filter_account_no" form:"filter_account_no"` // 已排除的收单账号编号，多个编号用逗号分隔
	AccountNo       string                 `json:"account_no" form:"account_no"`               // 收单账号编号
	Retry           bool                   `json:"retry" form:"retry"`                         // 本次跳转是否为重试
}

// Validate 检查令牌、支付方式和产品，同时验证国家和设备枚举。
func (a AggregateRedirectUrlRequest) Validate() error {
	if err := validateContext(a.Country, a.Device); err != nil {
		return err
	}
	if a.PaymentMethod == 0 {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "未识别到支付方式")
	}
	if a.PaymentProduct == 0 {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "未识别到支付产品")
	}
	if a.Token == "" {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "无效token")
	}
	return nil
}

// AggregateUserOpenIDRequest 使用钱包授权码换取用户标识的请求。
type AggregateUserOpenIDRequest struct {
	Token          string                 `form:"token" json:"token" binding:"required"`  // 绑定应用或订单的加密令牌
	AuthCode       string                 `form:"auth_code" json:"auth_code"`             // 钱包授权后返回的临时授权码
	AccountNo      string                 `form:"account_no" json:"account_no"`           // 收单账号编号
	PaymentMethod  payment.Payment        `form:"payment_method" json:"payment_method"`   // 支付方式，如微信或支付宝
	PaymentProduct payment.PaymentProduct `form:"payment_product" json:"payment_product"` // 支付产品，如 JSAPI、H5 或 APP
	Device         enum.Device            `form:"device" json:"device"`                   // 发起支付的设备或钱包环境
}

// Validate 检查钱包授权所需的支付方式、令牌和账号。
func (a AggregateUserOpenIDRequest) Validate() error {
	if a.PaymentMethod == 0 {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "未识别到支付方式")
	}
	if a.Token == "" {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "无效token")
	}
	if a.AccountNo == "" {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "请传入 account_no")
	}
	return nil
}

// AggregateApplication 聚合付款页可以展示的应用信息。
type AggregateApplication struct {
	AppNo        string `json:"app_no"`        // 商户下的应用编号
	PayTitle     string `json:"pay_title"`     // 付款页面展示的标题
	PayIcon      string `json:"pay_icon"`      // 付款页面展示的图标
	MultiChannel bool   `json:"multi_channel"` // 是否启用多渠道收款
}

// AggregateOrder 通过通用聚合收款码发起支付的参数。
type AggregateOrder struct {
	Country string `json:"country,omitempty"` // 账单国家的两位大写代码，如 CN、US

	Token          string                 `json:"token"`           // 应用级聚合码令牌，不能使用已绑定订单的收银台令牌
	OrderNo        string                 `json:"order_no"`        // 商户订单号，在商户和应用范围内定位订单
	Amount         int64                  `json:"amount"`          // 付款人输入的金额，单位为分
	Device         enum.Device            `json:"device"`          // 发起支付的设备或钱包环境
	PaymentMethod  payment.Payment        `json:"payment_method"`  // 支付方式，如微信或支付宝
	PaymentProduct payment.PaymentProduct `json:"payment_product"` // 支付产品，如 JSAPI、H5 或 APP
	OpenID         string                 `json:"open_id"`         // 钱包应用内的用户标识
	AccountNo      string                 `json:"account_no"`      // 收单账号编号
	RequestID      string                 `json:"request_id"`      // 请求追踪编号，用于关联调用日志
}

// Validate 检查支付上下文、令牌、钱包身份和收单账号。
func (a *AggregateOrder) Validate() error {
	if err := validateContext(a.Country, a.Device); err != nil {
		return err
	}
	if a.Token == "" {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "无效token")
	}
	if a.PaymentMethod == 0 {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "未识别到支付方式")
	}
	if a.PaymentProduct == 0 {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "未识别到支付产品")
	}
	if a.OpenID == "" {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "未获取到用户")
	}
	if a.AccountNo == "" {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "未获取到支付账户")
	}
	return nil
}
