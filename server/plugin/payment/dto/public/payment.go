package public

import (
	errors2 "github.com/lihongsheng/pay-gateway/plugin/payment/errors"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"github.com/lihongsheng/payment-sdk/driver/dto"
	"github.com/lihongsheng/payment-sdk/enum"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/lihongsheng/payment-sdk/enum/refund"
	"time"
)

// Order 商户提交的订单信息。
type Order struct {
	Country string `json:"country,omitempty"` // 账单国家的两位大写代码，如 CN、US

	OrderNo  string    `json:"order_no"`  // 商户订单号，重试时须保持一致
	Amount   Amount    `json:"amount"`    // 订单支付金额与币种
	Goods    []Goods   `json:"goods"`     // 订单商品明细
	Subject  string    `json:"subject"`   // 订单标题
	Desc     string    `json:"desc"`      // 订单描述
	CreateAt time.Time `json:"create_at"` // 商户侧下单时间
}

// Amount 以币种最小单位表示的金额。
type Amount struct {
	Total    int64  `json:"total"`    // 金额数值，使用币种最小单位，人民币以分计
	Currency string `json:"currency"` // 结算币种代码，如 CNY
}

// Goods 商户提交的商品明细。
type Goods struct {
	Name     string `json:"name"`     // 商品名称
	Sku      string `json:"sku"`      // 商户商品规格编号
	Price    int64  `json:"price"`    // 商品单价，单位为分
	Quantity int    `json:"quantity"` // 购买数量
	Desc     string `json:"desc"`     // 商品描述
}

// PaymentOrder 商户直连支付请求，包含交易信息和渠道调用参数。
type PaymentOrder struct {
	Order          Order                  `json:"order"`            // 商户订单信息
	Payer          Payer                  `json:"payer"`            // 付款人在钱包中的身份信息
	RedirectUrl    string                 `json:"redirect_url"`     // 支付完成后浏览器返回的地址
	TimeExpire     int64                  `json:"time_expire"`      // 支付截止时间，Unix 秒，建单时传 0 使用默认有效期
	NotifyUrl      string                 `json:"notify_url"`       // 商户接收异步结果通知的地址
	PassBackParams string                 `json:"pass_back_params"` // 商户随交易提交的透传参数
	AlipayExtra    *AlipayPaymentExtra    `json:"alipay_extra"`     // 支付宝专用扩展参数
	PaymentMethod  payment.Payment        `json:"payment_method"`   // 支付方式，如微信或支付宝
	PaymentProduct payment.PaymentProduct `json:"payment_product"`  // 支付产品，如 JSAPI、H5 或 APP
	SceneInfo      *SceneInfo             `json:"scene_info"`       // 付款设备与客户端应用信息
	AccountNo      string                 `json:"account_no"`       // 收单账号编号
	AppNo          string                 `json:"app_no"`           // 商户下的应用编号
	MchNo          string                 `json:"-"`                // 服务端从应用归属确定的商户编号
	RequestID      string                 `json:"request_id"`       // 请求追踪编号，用于关联调用日志
}

// Device 从场景信息提取设备类型，缺少场景时返回空值。
func (p *PaymentOrder) Device() enum.Device {
	if p.SceneInfo == nil {
		return ""
	}
	return p.SceneInfo.Device
}

// validateContext 允许调用方省略国家和设备，一旦提供就按路由与风控共用的枚举检查。
func validateContext(country string, device enum.Device) error {
	if country != "" && !rules.ValidChoice("country", country) {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "账单国家需使用两位大写国家代码")
	}
	if device != "" && !rules.ValidChoice("device", string(device)) {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "无效的设备类型")
	}
	return nil
}

// Validate 检查订单金额、付款人身份、应用及支付场景。
func (p *PaymentOrder) Validate() error {
	if err := validateContext(p.Order.Country, p.Device()); err != nil {
		return err
	}
	if p.PaymentMethod == 0 {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "请传入 payment_method")
	}
	if p.PaymentProduct == 0 {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "请传入 payment_product")
	}
	if p.Order.OrderNo == "" {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "请传入 order_no")
	}
	if p.Order.Subject == "" {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "请传入 订单标题")
	}
	if p.Order.Amount.Total <= 0 {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "请传入 amount")
	}
	if p.Payer.OpenID == "" && p.Payer.UnionID == "" {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "请传入 open_id")
	}
	if p.AppNo == "" {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "请传入 app_no")
	}
	return nil
}

// PaymentOrderResponse 支付结果和付款人需要继续执行的动作。
type PaymentOrderResponse struct {
	OrderNo     string         `json:"order_no"`     // 商户订单号，在商户和应用范围内定位订单
	TradeNo     string         `json:"trade_no"`     // 网关支付交易号
	OutTradeNo  string         `json:"out_trade_no"` // 支付渠道返回的交易流水号
	Amount      Amount         `json:"amount"`       // 支付金额和币种
	Status      payment.Status `json:"status"`       // 订单支付状态
	Action      *dto.Action    `json:"action"`       // 客户端下一步应执行的支付动作及参数
	RedirectURL string         `json:"redirect_url"` // 支付完成后的页面跳转地址
}

// QueryPaymentRequest 在应用内按商户订单号或网关交易号查单。
type QueryPaymentRequest struct {
	OrderNo string `json:"order_no" form:"order_no"` // 商户订单号，与网关支付交易号至少提供一个
	TradeNo string `json:"trade_no" form:"trade_no"` // 网关支付交易号
	AppNo   string `json:"app_no" form:"app_no"`     // 商户下的应用编号
	MchNo   string `json:"-" form:"mch_no"`          // 服务端从应用归属确定的商户编号
}

// Validate 要求提供应用编号及至少一种订单标识。
func (q *QueryPaymentRequest) Validate() error {
	if q.OrderNo == "" && q.TradeNo == "" {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "请传入 order_no 或者 trade_no")
	}
	if q.AppNo == "" {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "请传入 app_no")
	}

	return nil
}

// Payer 钱包渠道识别付款人所需的信息。
type Payer struct {
	UnionID string `json:"union_id"` // 付款人在同一开放平台下的跨应用标识
	OpenID  string `json:"open_id"`  // 钱包应用内的用户标识
	AppID   string `json:"app_id"`   // 钱包渠道的应用 ID，富友和拉卡拉需配合 OpenID 传递
}

// AlipayPaymentExtra 支付宝产品专用参数。
type AlipayPaymentExtra struct {
	// ProductCode 透传商家与支付宝签约的产品码，当面付快捷版使用 OFFLINE_PAYMENT。
	ProductCode string `json:"product_code,omitempty"`
}

// SceneInfo 支付发生时的客户端环境。
type SceneInfo struct {
	ClientIp        string           `json:"client_ip"`        // 付款客户端 IP 地址
	DeviceID        string           `json:"device_id"`        // 客户端设备标识
	Device          enum.Device      `json:"device"`           // 发起支付的设备或钱包环境
	System          enum.System      `json:"system"`           // 付款设备的操作系统
	ApplicationInfo *ApplicationInfo `json:"application_info"` // 发起支付的客户端应用信息
}

// ApplicationInfo 发起支付的客户端应用标识。
type ApplicationInfo struct {
	AppName    string `json:"app_name"`    // 应用名称
	Url        string `json:"url"`         // 客户端应用地址
	AppPackage string `json:"app_package"` // 客户端应用包名
}

// PaymentOrderDetail 支付查询返回的订单、渠道交易号和支付状态。
type PaymentOrderDetail struct {
	Order          Order          `json:"order"`            // 商户订单信息
	RedirectUrl    string         `json:"redirect_url"`     // 支付完成后浏览器返回的地址
	NotifyUrl      string         `json:"notify_url"`       // 商户接收异步结果通知的地址
	PassBackParams string         `json:"pass_back_params"` // 商户随交易提交的透传参数
	Status         payment.Status `json:"status"`           // 订单支付状态
	TradeNo        string         `json:"trade_no"`         // 网关支付交易号
	OutTradeNo     string         `json:"out_trade_no"`     // 支付渠道返回的交易流水号
	Create         time.Time      `json:"create"`           // 支付单创建时间
}

// CashierCreateOrder 商户验签后创建收银台订单的参数。
type CashierCreateOrder struct {
	Order          Order  `json:"order"`            // 商户订单信息
	RedirectUrl    string `json:"redirect_url"`     // 支付完成后浏览器返回的地址
	TimeExpire     int64  `json:"time_expire"`      // 支付截止时间，Unix 秒，建单时传 0 使用默认有效期
	NotifyUrl      string `json:"notify_url"`       // 商户接收异步结果通知的地址
	PassBackParams string `json:"pass_back_params"` // 商户随交易提交的透传参数
	AppNo          string `json:"app_no"`           // 商户下的应用编号
	MchNo          string `json:"-"`                // 服务端从应用归属确定的商户编号
	RequestID      string `json:"request_id"`       // 请求追踪编号，用于关联调用日志
}

// Validate 检查收银台建单所需的应用、订单信息和金额。
func (p *CashierCreateOrder) Validate() error {
	if err := validateContext(p.Order.Country, ""); err != nil {
		return err
	}
	if p.Order.OrderNo == "" {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "请传入 order_no")
	}
	if p.Order.Subject == "" {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "请传入 订单标题")
	}
	if p.Order.Amount.Total <= 0 {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "请传入 amount")
	}
	if p.AppNo == "" {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "请传入 app_no")
	}
	//if p.RedirectUrl == "" {
	//	return errors2.NewError(errors2.ErrCodeInvalidParam, "请传入 redirect_url")
	//}
	return nil
}

// CashierCreateOrderResponse 商户建单后获得的访问链接和订单摘要。
type CashierCreateOrderResponse struct {
	OrderNo         string         `json:"order_no"`          // 商户订单号，在商户和应用范围内定位订单
	OpenURL         string         `json:"open_url"`          // 收银台访问链接
	Amount          Amount         `json:"amount"`            // 支付金额和币种
	TradeNo         string         `json:"trade_no"`          // 网关支付交易号
	OrderExpireTime time.Time      `json:"order_expire_time"` // 订单支付截止时间
	Status          payment.Status `json:"status"`            // 订单支付状态
}

// CashierPaymentOrder 付款人在收银台选定钱包后提交的支付参数。
type CashierPaymentOrder struct {
	OrderNo        string                 `json:"order_no"`        // 商户订单号，在商户和应用范围内定位订单
	OpenId         string                 `json:"open_id"`         // 付款人在钱包应用内的用户标识
	AlipayExtra    *AlipayPaymentExtra    `json:"alipay_extra"`    // 支付宝专用扩展参数
	PaymentMethod  payment.Payment        `json:"payment_method"`  // 支付方式，如微信或支付宝
	PaymentProduct payment.PaymentProduct `json:"payment_product"` // 支付产品，如 JSAPI、H5 或 APP
	SceneInfo      *SceneInfo             `json:"scene_info"`      // 付款设备与客户端应用信息
	AccountNo      string                 `json:"account_no"`      // 收单账号编号
	RequestID      string                 `json:"request_id"`      // 请求追踪编号，用于关联调用日志
	Token          string                 `json:"token"`           // 必须与当前订单号匹配的收银台令牌
}

// Validate 检查钱包支付参数、用户标识及订单信息。
func (p *CashierPaymentOrder) Validate() error {
	if p.PaymentMethod == 0 {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "请传入 payment_method")
	}
	if p.PaymentProduct == 0 {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "请传入 payment_product")
	}
	if p.OrderNo == "" {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "请传入 order_no")
	}
	if p.OpenId == "" {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "请传入 open_id")
	}
	if p.AccountNo == "" {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "请传入 account_no")
	}
	if p.Token == "" {
		return errors2.NewError(errors2.ErrCodeInvalidParam, "请传入 token")
	}
	return nil
}

// CashierQueryOrder 收银台查询订单所需的令牌和订单号。
type CashierQueryOrder struct {
	OrderNo string `json:"order_no" form:"order_no"` // 商户订单号，在商户和应用范围内定位订单
	Token   string `json:"token" form:"token"`       // 必须与当前订单号匹配的收银台令牌
}

// NotifyPaymentRequest 发送给商户的支付结果通知。
type NotifyPaymentRequest struct {
	AppNo      string         `json:"app_no" form:"app_no"`             // 商户下的应用编号
	MchNo      string         `json:"mch_no" form:"mch_no"`             // 商户编号，与应用编号共同限定数据范围
	OrderNo    string         `json:"order_no" form:"order_no"`         // 商户订单号，在商户和应用范围内定位订单
	TradeNo    string         `json:"trade_no" form:"trade_no"`         // 网关支付交易号
	OutTradeNo string         `json:"out_trade_no" form:"out_trade_no"` // 支付渠道返回的交易流水号
	Status     payment.Status `json:"status" form:"status"`             // 订单支付状态
}

// NotifyRefundRequest 发送给商户的退款结果通知。
type NotifyRefundRequest struct {
	AppNo         string        `json:"app_no" form:"app_no"`                   // 商户下的应用编号
	MchNo         string        `json:"mch_no" form:"mch_no"`                   // 商户编号，与应用编号共同限定数据范围
	OrderNo       string        `json:"order_no" form:"order_no"`               // 商户订单号，在商户和应用范围内定位订单
	RefundNo      string        `json:"refund_no" form:"refund_no"`             // 商户退款单号，同一退款请求重试时保持不变
	RefundTradeNo string        `json:"refund_trade_no" form:"refund_trade_no"` // 网关退款交易号
	OutTradeNo    string        `json:"out_trade_no" form:"out_trade_no"`       // 渠道退款流水号
	Status        refund.Status `json:"status" form:"status"`                   // 退款处理状态
}
