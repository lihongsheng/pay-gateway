package entity

import (
	"fmt"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/errors"
	"github.com/lihongsheng/pay-gateway/plugin/payment/utils"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"time"
)

type PaymentOrder struct {
	Country              string                 `json:"country,omitempty"`
	ID                   int64                  `json:"id"`                  // 主键ID
	PaymentAccountNo     string                 `json:"payment_account_no"`  // payment_account_no
	AppNo                string                 `json:"app_no"`              // 应用编号
	MchNo                string                 `json:"mch_no"`              // 商户编号
	OrderSubject         string                 `json:"order_subject"`       // 订单标题
	PaymentMethod        payment.Payment        `json:"payment_method"`      // 支付方式：Wechat 微信 | Alipay 支付宝 | 云闪付
	PaymentProduct       payment.PaymentProduct `json:"payment_product"`     // 支付产品：H5 | JSAPI | LITE | APP | Qrcode | Card
	OrderNo              string                 `json:"order_no"`            // 订单号
	OutMchTradeNo        string                 `json:"out_mch_trade_no"`    // 渠道订单号：微信|支付宝
	TradeNo              string                 `json:"trade_no"`            // 支付系统交易号
	Device               string                 `json:"device"`              // 设备
	System               string                 `json:"system"`              // 操作系统
	OrderAmount          int64                  `json:"order_amount"`        // 订单金额分单位
	PaymentAmount        int64                  `json:"payment_amount"`      // 订单实付金额分单位
	UserPaymentAmount    int64                  `json:"user_payment_amount"` // 用户实付金额分单位
	Currency             string                 `json:"currency"`            // 币种
	Status               payment.Status         `json:"status"`              // 支付状态
	StatusFrom           string                 `json:"status_from"`         // 状态修改来源API|WEBHOOK||ADMIN
	TimeExpire           int64                  `json:"time_expire"`         // 支付过期时间
	OrderCreate          int64                  `json:"order_create"`        // 订单创建时间，时间戳
	ExtParam             string                 `json:"ext_param"`           // 支付扩展参数
	RedirectURL          string                 `json:"redirect_url"`        // 支付完成跳转url
	NotifyURL            string                 `json:"notify_url"`          // 异步通知url
	OrderDesc            string                 `json:"order_desc"`          // 订单描述
	ThirdCode            string                 `json:"third_code"`          // 三方接口原返回码code
	ThirdMsg             string                 `json:"third_msg"`           // 三方接口返回描述
	UserOpenid           string                 `json:"user_openid"`         // 三方用户标识
	NotifyStatus         int64                  `json:"notify_status"`       // 1 已经回调
	CreatedAt            time.Time              `json:"created_at"`          // 创建时间
	PaymentOrderProducts []Product              `json:"products"`
	Retry                int64                  `json:"retry"` // 重试次数
	event                *event.PaymentOrderStatusEvent
}

type Product struct {
	ID          int64  `json:"id"`
	ProductName string `json:"product_name"` // 订单标题
	AppNo       string `json:"app_no"`       // 应用编号
	MchNo       string `json:"mch_no"`       // 商户编号
	Quantity    int64  `json:"quantity"`     // 购买数量
	Price       int64  `json:"price"`        // 单价
	Sku         string `json:"sku"`          // 商品sku
	ProductDesc string `json:"product_desc"` // 商品描述
	URL         string `json:"url"`          // 商品链接
	OrderNo     string `json:"order_no"`     // 订单号
	TradeNo     string `json:"trade_no"`     // 支付单号
}

// IsTimeout 只判断未确认订单，终态订单即使超过付款期限也不能转为超时。
func (p *PaymentOrder) IsTimeout() bool {
	if p.IsConfirmed() {
		return false
	}
	return time.Now().Unix() > p.TimeExpire
}

func (p *PaymentOrder) Validate() error {
	if p.TradeNo == "" {
		return errors.NewError(errors.ErrCodeInvalidParam, "请传入 trade_no")
	}
	if p.AppNo == "" {
		return errors.NewError(errors.ErrCodeInvalidParam, "请传入 app_no")
	}
	if p.MchNo == "" {
		return errors.NewError(errors.ErrCodeInvalidParam, "请传入 mch_no")
	}
	if p.PaymentMethod == payment.Payment_Payment_UNKNOWN {
		return errors.NewError(errors.ErrCodeInvalidParam, "请传入 payment_method")
	}
	if p.PaymentProduct == payment.PaymentProduct_PaymentMethod_UNKNOWN {
		return errors.NewError(errors.ErrCodeInvalidParam, "请传入 payment_product")
	}
	if p.OrderNo == "" {
		return errors.NewError(errors.ErrCodeInvalidParam, "请传入 order_no")
	}
	if p.OrderSubject == "" {
		return errors.NewError(errors.ErrCodeInvalidParam, "请传入 order_subject")
	}
	if p.PaymentAmount <= 0 {
		return errors.NewError(errors.ErrCodeInvalidParam, "请传入 payment_amount")
	}
	return nil
}

func (p *PaymentOrder) SetTradeNo() {
	tradeNo, t := utils.GenTradeNo(p.MchNo)
	p.TradeNo = tradeNo
	p.CreatedAt = utils.GetGenIDTimestamp(t)
}

func (p *PaymentOrder) IsCreated() bool {
	return p.Status == payment.Status_Created
}

// IsPending 还包含等待确认、等待付款和临时失败，用于判断能否继续查单或处理回调。
func (p *PaymentOrder) IsPending() bool {
	return p.Status == payment.Status_Pending || p.Status == payment.Status_WaitConfirm || p.Status == payment.Status_WaitPay || p.Status == payment.Status_TempFailed
}

func (p *PaymentOrder) IsConfirmed() bool {
	return !(p.Status == payment.Status_Created || p.Status == payment.Status_Pending || p.Status == payment.Status_WaitConfirm || p.Status == payment.Status_WaitPay || p.Status == payment.Status_TempFailed)
}

// IsRetry 只允许初次创建和临时失败的订单发起支付，渠道正在处理时不能重发。
func (p *PaymentOrder) IsRetry() bool {
	return p.Status == payment.Status_Created || p.Status == payment.Status_TempFailed
}

func (p *PaymentOrder) SetStatus(status payment.Status) {
	old := p.Status
	p.Status = status
	// 同时记录前后状态，统计消费者据此判断本次变更是否应增加订单总数。
	p.event = &event.PaymentOrderStatusEvent{
		Base: event.Base{
			EventType: event.EventTypePaymentOrderStatus,
			EventId:   fmt.Sprintf("%s_%d", p.TradeNo, p.Status),
		},
		MchNo:     p.MchNo,
		OrderNo:   p.OrderNo,
		TradeNo:   p.TradeNo,
		AppNo:     p.AppNo,
		OldStatus: old,
		NewStatus: p.Status,
		Amount:    p.PaymentAmount,
		AccountNo: p.PaymentAccountNo,
		CreateAt:  p.CreatedAt,
		ID:        p.ID,
	}
}

func (p *PaymentOrder) SetErrStatus(status payment.Status, errCode int) {
	old := p.Status
	p.Status = status
	// 错误码用于区分渠道限付与普通失败，重试次数用于区分同一订单的多次失败。
	p.event = &event.PaymentOrderStatusEvent{
		Base: event.Base{
			EventType: event.EventTypePaymentOrderStatus,
			EventId:   fmt.Sprintf("%s_%d", p.TradeNo, p.Status),
		},
		MchNo:     p.MchNo,
		OrderNo:   p.OrderNo,
		TradeNo:   p.TradeNo,
		AppNo:     p.AppNo,
		OldStatus: old,
		NewStatus: p.Status,
		Amount:    p.PaymentAmount,
		ErrCode:   errCode,
		AccountNo: p.PaymentAccountNo,
		CreateAt:  p.CreatedAt,
		Retry:     p.Retry,
		ID:        p.ID,
	}
}

func (p *PaymentOrder) GetEvents() *event.PaymentOrderStatusEvent {
	if p.event != nil {
		return p.event
	}
	// 新建订单尚未发生状态切换时，补出创建事件。已落库的订单不重复生成。
	if p.ID == 0 && p.Status == payment.Status_Created {
		return &event.PaymentOrderStatusEvent{
			Base: event.Base{
				EventType: event.EventTypePaymentOrderStatus,
				EventId:   fmt.Sprintf("%s_%d", p.TradeNo, p.Status),
			},
			MchNo:     p.MchNo,
			OrderNo:   p.OrderNo,
			TradeNo:   p.TradeNo,
			AppNo:     p.AppNo,
			OldStatus: 0,
			NewStatus: payment.Status_Created,
			Amount:    p.PaymentAmount,
			AccountNo: p.PaymentAccountNo,
			CreateAt:  p.CreatedAt,
			ID:        p.ID,
		}
	}
	return nil
}
