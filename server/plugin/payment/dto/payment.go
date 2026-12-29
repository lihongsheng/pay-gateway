package dto

import "github.com/lihongsheng/payment-sdk/enum/payment"

// RouterPaymentMethod 支付方式和可用收单账号的匹配结果。
type RouterPaymentMethod struct {
	PaymentMethod payment.Payment `json:"payment_method"` // 支付方式，如微信或支付宝
	AccountNo     string          `json:"account_no"`     // 收单账号编号
	Icon          string          `json:"icon"`           // 支付方式图标
}

// AggregateToken 聚合码和收银台链接加密前的载荷。
type AggregateToken struct {
	OrderNo   string `json:"o,omitempty"` // 收银台令牌绑定的商户订单号，通用聚合码留空
	AppNo     string `json:"a,omitempty"` // 商户下的应用编号
	CreatedAt int64  `json:"c,omitempty"` // 令牌创建时间戳，可省略
}
