package event

import (
	"fmt"
	"github.com/google/uuid"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/pay-gateway/plugin/payment/utils"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/lihongsheng/payment-sdk/enum/refund"
	"net/http"
	"time"
)

// 事件类型常量（统一管理，避免硬编码）
const (
	EventTypePaymentOrderStatus = "payment:status"
	EventTypeRefundStatus       = "refund:status"
	EventTypeCallbackPayment    = "callback:payment"
	EventTypeCallbackRefund     = "callback:refund"
	EventTypeRefundNotifyRetry  = "refund:notify:retry"
	EventTypePaymentNotifyRetry = "payment:notify:retry"
)

// Event 定义领域事件发布时使用的消息键。
type Event interface {
	// GetEventKey 返回发布消息时使用的事件键，具体组成由事件类型决定。
	GetEventKey() string
}

// Base 所有支付领域事件共享的标识信息。
type Base struct {
	EventType string `json:"event_type"` // 供消费者识别的事件类型
	EventId   string `json:"event_id"`   // 事件编号，消费去重时与事件类型和消费组一起使用
}

// GetEventKey 使用事件 ID 作为默认消息键。
func (e Base) GetEventKey() string {
	return e.EventId
}

// PaymentOrderStatusEvent 支付状态变更时的订单快照。
type PaymentOrderStatusEvent struct {
	Base                     // 事件编号与类型
	MchNo     string         `json:"mch_no"`     // 商户编号，与应用编号共同限定数据范围
	OrderNo   string         `json:"order_no"`   // 商户订单号，在商户和应用范围内定位订单
	TradeNo   string         `json:"trade_no"`   // 网关支付交易号
	AppNo     string         `json:"app_no"`     // 商户下的应用编号
	OldStatus payment.Status `json:"old_status"` // 变更前的交易状态
	NewStatus payment.Status `json:"new_status"` // 本次变更后的交易状态
	Amount    int64          `json:"amount"`     // 支付金额，单位为分
	ErrCode   int            `json:"err_code"`   // 支付失败的业务错误码
	AccountNo string         `json:"account_no"` // 收单账号编号
	CreateAt  time.Time      `json:"create_at"`  // 支付单创建时间，用于确定统计归属日
	Retry     int64          `json:"retry"`      // 已记录的支付重试次数
	ID        int64          `json:"id"`         // 支付订单主键
}

// GetEventKey 按顺序拼接商户号、应用号和支付单号，作为支付状态消息键。
func (e PaymentOrderStatusEvent) GetEventKey() string {
	return fmt.Sprintf("%s%s%s", e.MchNo, e.AppNo, e.OrderNo)
}

// RefundOrderStatusEvent 退款状态变化及原支付单标识。
type RefundOrderStatusEvent struct {
	Base                        // 事件编号与类型
	MchNo         string        `json:"mch_no"`          // 商户编号，与应用编号共同限定数据范围
	OrderNo       string        `json:"order_no"`        // 商户订单号，在商户和应用范围内定位订单
	RefundNo      string        `json:"refund_no"`       // 本次退款的商户退款单号
	RefundTradeNo string        `json:"refund_trade_no"` // 网关退款交易号
	AppNo         string        `json:"app_no"`          // 商户下的应用编号
	OldStatus     refund.Status `json:"old_status"`      // 变更前的交易状态
	NewStatus     refund.Status `json:"new_status"`      // 本次变更后的交易状态
	AccountNo     string        `json:"account_no"`      // 收单账号编号
	Amount        int64         `json:"amount"`          // 本次退款金额，单位为分
}

// GetEventKey 按顺序拼接商户号、应用号和退款单号，作为退款状态消息键。
func (e RefundOrderStatusEvent) GetEventKey() string {
	return fmt.Sprintf("%s%s%s", e.MchNo, e.AppNo, e.RefundNo)
}

// GetRefundOrderStatusEvent 用退款交易号和目标状态确定事件编号，便于消费者识别重复投递。
func GetRefundOrderStatusEvent(refundInfo *model.RefundOrder, newStatus refund.Status) *RefundOrderStatusEvent {
	return &RefundOrderStatusEvent{
		Base: Base{
			EventType: EventTypeRefundStatus,
			EventId:   fmt.Sprintf("%s_%d", refundInfo.RefundTradeNo, newStatus),
		},
		MchNo:         refundInfo.MchNo,
		OrderNo:       refundInfo.OrderNo,
		RefundNo:      refundInfo.RefundNo,
		RefundTradeNo: refundInfo.RefundTradeNo,
		AppNo:         refundInfo.AppNo,
		OldStatus:     refund.Status(refundInfo.Status),
		NewStatus:     newStatus,
		AccountNo:     refundInfo.PaymentAccountNo,
		Amount:        refundInfo.RefundAmount,
	}
}

// PaymentCallbackEvent 用于异步还原支付回调的原始请求。
type PaymentCallbackEvent struct {
	Base                // 事件编号与类型
	MchNo   string      `json:"mch_no"`   // 商户编号，与应用编号共同限定数据范围
	AppNo   string      `json:"app_no"`   // 商户下的应用编号
	OrderNo string      `json:"order_no"` // 商户订单号，在商户和应用范围内定位订单
	Header  http.Header `json:"header"`   // 渠道回调的原始 HTTP 请求头
	Method  string      `json:"method"`   // 原始回调的 HTTP 方法
	Body    []byte      `json:"body"`     // 渠道回调的原始请求体
	Url     string      `json:"url"`      // 渠道回调原始地址，含查询参数
	Channel string      `json:"channel"`  // 支付渠道编码
	IsTest  bool        `json:"is_test"`  // 是否为账号验证用的测试回调
}

// NewPaymentCallbackEvent 保留请求头、原始正文、方法和地址，供异步消费者还原渠道请求。
func NewPaymentCallbackEvent(req *http.Request, mchNo, appNo, Channel, orderNo string, isTest bool) *PaymentCallbackEvent {
	body, _ := utils.GetRequestBody(req)
	return &PaymentCallbackEvent{
		Base: Base{
			EventType: EventTypeCallbackPayment,
			EventId:   fmt.Sprintf("%s_%s", uuid.NewString(), Channel),
		},
		MchNo:   mchNo,
		AppNo:   appNo,
		OrderNo: orderNo,
		Header:  req.Header,
		Method:  req.Method,
		Body:    body,
		Url:     req.URL.String(),
	}
}

// RefundCallbackEvent 用于异步还原退款回调的原始请求。
type RefundCallbackEvent struct {
	Base                      // 事件编号与类型
	MchNo         string      `json:"mch_no"`          // 商户编号，与应用编号共同限定数据范围
	AppNo         string      `json:"app_no"`          // 商户下的应用编号
	RefundTradeNo string      `json:"refund_trade_no"` // 网关退款交易号
	Header        http.Header `json:"header"`          // 渠道回调的原始 HTTP 请求头
	Method        string      `json:"method"`          // 原始回调的 HTTP 方法
	Body          []byte      `json:"body"`            // 渠道回调的原始请求体
	Url           string      `json:"url"`             // 渠道回调原始地址，含查询参数
	Channel       string      `json:"channel"`         // 支付渠道编码
}

func NewRefundCallbackEvent(req *http.Request, mchNo, appNo, Channel, RefundTradeNo string) *RefundCallbackEvent {
	body, _ := utils.GetRequestBody(req)
	return &RefundCallbackEvent{
		Base: Base{
			EventType: EventTypeCallbackRefund,
			EventId:   fmt.Sprintf("%s_%s", uuid.NewString(), Channel),
		},
		MchNo:         mchNo,
		AppNo:         appNo,
		RefundTradeNo: RefundTradeNo,
		Header:        req.Header,
		Method:        req.Method,
		Body:          body,
		Url:           req.URL.String(),
	}
}

// UserLoginLimitEvent 用户登录限制
type UserLoginLimitEvent struct {
	Base                // 事件编号与类型
	MchNo     string    `json:"mch_no"`        // 商户编号，与应用编号共同限定数据范围
	AppNo     string    `json:"app_no"`        // 商户下的应用编号
	Amount    int64     `json:"amount"`        // 支付金额，单位为分
	UserLimit bool      `json:"payment_limit"` // 钱包用户登录是否受限
	ErrMsg    string    `json:"err_msg"`       // 钱包登录受限的原因
	AccountNo string    `json:"account_no"`    // 收单账号编号
	CreateAt  time.Time `json:"create_at"`     // 记录钱包登录限制的时间
}

// PaymentNotifyRetryEvent 领取商户支付通知重试任务所需的标识。
type PaymentNotifyRetryEvent struct {
	Base               // 事件编号与类型
	NotifyID    int64  `json:"notify_id"`    // 待重试的通知记录主键
	MchNo       string `json:"mch_no"`       // 商户编号，与应用编号共同限定数据范围
	AppNo       string `json:"app_no"`       // 商户下的应用编号
	OrderNo     string `json:"order_no"`     // 商户订单号，在商户和应用范围内定位订单
	TradeNo     string `json:"trade_no"`     // 网关支付交易号
	NotifyCount int    `json:"notify_count"` // 本次应领取的通知轮次，用于排除重复消息
}

// RefundNotifyRetryEvent 领取商户退款通知重试任务所需的标识。
type RefundNotifyRetryEvent struct {
	Base                 // 事件编号与类型
	NotifyID      int64  `json:"notify_id"`       // 待重试的通知记录主键
	MchNo         string `json:"mch_no"`          // 商户编号，与应用编号共同限定数据范围
	AppNo         string `json:"app_no"`          // 商户下的应用编号
	RefundNo      string `json:"refund_no"`       // 商户退款单号，同一退款请求重试时保持不变
	RefundTradeNo string `json:"refund_trade_no"` // 网关退款交易号
	NotifyCount   int    `json:"notify_count"`    // 本次应领取的通知轮次，用于排除重复消息
	TradeNo       string `json:"trade_no"`        // 网关支付交易号
}
