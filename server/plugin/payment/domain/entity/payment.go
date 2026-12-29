package entity

import (
	"fmt"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/errors"
	"github.com/lihongsheng/pay-gateway/plugin/payment/utils"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"time"
)

// PaymentOrder 支付订单的归属、交易状态和渠道信息。
type PaymentOrder struct {
	Country              string                         `json:"country,omitempty"`   // 账单国家的两位大写代码，如 CN、US
	ID                   int64                          `json:"id"`                  // 记录主键
	PaymentAccountNo     string                         `json:"payment_account_no"`  // 实际处理订单的收单账号编号
	AppNo                string                         `json:"app_no"`              // 商户下的应用编号
	MchNo                string                         `json:"mch_no"`              // 商户编号，与应用编号共同限定数据范围
	OrderSubject         string                         `json:"order_subject"`       // 商户订单标题
	PaymentMethod        payment.Payment                `json:"payment_method"`      // 支付方式，如微信或支付宝
	PaymentProduct       payment.PaymentProduct         `json:"payment_product"`     // 支付产品，如 JSAPI、H5 或 APP
	OrderNo              string                         `json:"order_no"`            // 商户订单号，在商户和应用范围内定位订单
	OutMchTradeNo        string                         `json:"out_mch_trade_no"`    // 渠道返回的支付流水号
	TradeNo              string                         `json:"trade_no"`            // 网关支付交易号
	Device               string                         `json:"device"`              // 发起支付的设备或钱包环境
	System               string                         `json:"system"`              // 付款设备的操作系统
	OrderAmount          int64                          `json:"order_amount"`        // 商户订单金额，单位为分
	PaymentAmount        int64                          `json:"payment_amount"`      // 订单实付金额，单位为分
	UserPaymentAmount    int64                          `json:"user_payment_amount"` // 用户实际付款金额，单位为分
	Currency             string                         `json:"currency"`            // 结算币种代码，如 CNY
	Status               payment.Status                 `json:"status"`              // 订单支付状态
	StatusFrom           string                         `json:"status_from"`         // 最近一次状态变更的来源
	TimeExpire           int64                          `json:"time_expire"`         // 支付截止时间，Unix 秒，建单时传 0 使用默认有效期
	OrderCreate          int64                          `json:"order_create"`        // 商户侧订单创建时间，Unix 秒
	ExtParam             string                         `json:"ext_param"`           // 商户提交的扩展参数
	RedirectURL          string                         `json:"redirect_url"`        // 支付完成后的页面跳转地址
	NotifyURL            string                         `json:"notify_url"`          // 商户接收异步支付结果的地址
	OrderDesc            string                         `json:"order_desc"`          // 商户订单描述
	ThirdCode            string                         `json:"third_code"`          // 渠道原始响应码
	ThirdMsg             string                         `json:"third_msg"`           // 渠道返回的结果说明
	UserOpenid           string                         `json:"user_openid"`         // 付款人在渠道应用内的用户标识
	NotifyStatus         int64                          `json:"notify_status"`       // 商户异步通知的发送状态，独立于交易状态
	CreatedAt            time.Time                      `json:"created_at"`          // 记录创建时间
	PaymentOrderProducts []Product                      `json:"products"`            // 订单中的商品明细
	Retry                int64                          `json:"retry"`               // 已记录的支付重试次数
	event                *event.PaymentOrderStatusEvent // 最近一次状态变更生成的领域事件
}

// Product 支付订单关联的商品明细。
type Product struct {
	ID          int64  `json:"id"`           // 记录主键
	ProductName string `json:"product_name"` // 商品名称
	AppNo       string `json:"app_no"`       // 商户下的应用编号
	MchNo       string `json:"mch_no"`       // 商户编号，与应用编号共同限定数据范围
	Quantity    int64  `json:"quantity"`     // 购买数量
	Price       int64  `json:"price"`        // 商品单价，单位为分
	Sku         string `json:"sku"`          // 商户商品规格编号
	ProductDesc string `json:"product_desc"` // 商品描述
	URL         string `json:"url"`          // 商品详情链接
	OrderNo     string `json:"order_no"`     // 商户订单号，在商户和应用范围内定位订单
	TradeNo     string `json:"trade_no"`     // 网关支付交易号
}

// IsTimeout 只判断未确认订单，终态订单即使超过付款期限也不能转为超时。
func (p *PaymentOrder) IsTimeout() bool {
	if p.IsConfirmed() {
		return false
	}
	return time.Now().Unix() > p.TimeExpire
}

// Validate 在占单前检查交易标识、归属、支付产品及正数金额。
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

// SetTradeNo 按商户生成网关交易号并从编号时间戳回填创建时间。
func (p *PaymentOrder) SetTradeNo() {
	tradeNo, t := utils.GenTradeNo(p.MchNo)
	p.TradeNo = tradeNo
	p.CreatedAt = utils.GetGenIDTimestamp(t)
}

// IsCreated 判断是否仍处于初始建单状态。
func (p *PaymentOrder) IsCreated() bool {
	return p.Status == payment.Status_Created
}

// IsPending 还包含等待确认、等待付款和临时失败，用于判断能否继续查单或处理回调。
func (p *PaymentOrder) IsPending() bool {
	return p.Status == payment.Status_Pending || p.Status == payment.Status_WaitConfirm || p.Status == payment.Status_WaitPay || p.Status == payment.Status_TempFailed
}

// IsConfirmed 判断订单是否已离开创建和待处理状态。
func (p *PaymentOrder) IsConfirmed() bool {
	return !(p.Status == payment.Status_Created || p.Status == payment.Status_Pending || p.Status == payment.Status_WaitConfirm || p.Status == payment.Status_WaitPay || p.Status == payment.Status_TempFailed)
}

// IsRetry 只允许初次创建和临时失败的订单发起支付，渠道正在处理时不能重发。
func (p *PaymentOrder) IsRetry() bool {
	return p.Status == payment.Status_Created || p.Status == payment.Status_TempFailed
}

// SetStatus 更新支付状态并保留新旧状态对应的事件快照。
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

// SetErrStatus 更新失败状态并在事件中记录错误码和重试次数。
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

// GetEvents 返回最近的状态变更事件，尚未入库的新单可生成创建事件。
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
