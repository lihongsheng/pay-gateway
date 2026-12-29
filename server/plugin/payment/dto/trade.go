package dto

import (
	"errors"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/lihongsheng/payment-sdk/enum/refund"
	"time"
)

// TradeSearchRequest 后台支付单查询条件，支持页码和联合游标。
type TradeSearchRequest struct {
	UseCursor  bool           `json:"use_cursor" form:"use_cursor"`   // 是否按创建时间和主键向前翻页
	BeforeID   int64          `json:"before_id" form:"before_id"`     // 上一页末条订单主键，续页时与 before_time 同传
	BeforeTime time.Time      `json:"before_time" form:"before_time"` // 上一页末条订单创建时间，续页时与 before_id 同传
	MchNo      string         `json:"mch_no" form:"mch_no"`           // 商户编号，与应用编号共同限定数据范围
	AppNo      string         `json:"app_no" form:"app_no"`           // 商户下的应用编号
	TradeNo    string         `json:"trade_no" form:"trade_no"`       // 网关支付交易号
	OrderNo    string         `json:"order_no" form:"order_no"`       // 商户订单号，在商户和应用范围内定位订单
	StartTime  time.Time      `json:"start_time" form:"start_time"`   // 查询区间起始时间
	EndTime    time.Time      `json:"end_time" form:"end_time"`       // 查询区间结束时间
	Status     payment.Status `json:"status" form:"status"`           // 指定支付状态，零值表示不限
	Page       int            `json:"page" form:"page"`               // 页码，从 1 开始
	PageSize   int            `json:"page_size" form:"page_size"`     // 每页记录数
}

// Validate 校验商户、时间窗口和游标组合，补齐分页默认值。
func (t *TradeSearchRequest) Validate() error {
	// 游标首屏允许两个字段都为空，续页时必须同时传入上一页末条的时间和主键。
	if t.UseCursor && (t.BeforeID < 0 || (t.BeforeID == 0) != t.BeforeTime.IsZero()) {
		return errors.New("游标需同时提供 before_id 和 before_time")
	}
	if t.StartTime.IsZero() {
		return errors.New("开始时间不能为空")
	}
	if t.EndTime.IsZero() {
		return errors.New("结束时间不能为空")
	}
	// 开始时间和结束时不能大于两个月
	if t.EndTime.Sub(t.StartTime) > 60*24*time.Hour*2 {
		return errors.New("时间间隔不能超过两个月")
	}
	if t.Page <= 0 {
		t.Page = 1
	}
	if t.PageSize <= 0 {
		t.PageSize = 10
	}
	if t.MchNo == "" {
		return errors.New("商户号不能为空")
	}
	return nil
}

// TradeSearchResponse 后台支付单列表中的一条交易摘要。
type TradeSearchResponse struct {
	ID             int64          `json:"id,string"`                 // 记录主键
	MchNo          string         `json:"mch_no,omitempty"`          // 商户编号，与应用编号共同限定数据范围
	MchName        string         `json:"mch_name,omitempty"`        // 商户名称
	AppNo          string         `json:"app_no,omitempty"`          // 商户下的应用编号
	AppName        string         `json:"app_name,omitempty"`        // 应用名称
	TradeNo        string         `json:"trade_no,omitempty"`        // 网关支付交易号
	OrderNo        string         `json:"order_no,omitempty"`        // 商户订单号，在商户和应用范围内定位订单
	AccountNo      string         `json:"account_no,omitempty"`      // 收单账号编号
	AccountName    string         `json:"account_name,omitempty"`    // 收单账号名称
	PaymentMethod  string         `json:"payment_method,omitempty"`  // 支付方式，如微信或支付宝
	PaymentProduct string         `json:"payment_product,omitempty"` // 支付产品，如 JSAPI、H5 或 APP
	Amount         int64          `json:"amount,omitempty"`          // 支付金额，单位为分
	Status         payment.Status `json:"status,omitempty"`          // 订单支付状态
	CreatedAt      time.Time      `json:"created_at"`                // 记录创建时间
	OrderTime      time.Time      `json:"order_time"`                // 商户侧下单时间
	Subject        string         `json:"subject,omitempty"`         // 订单标题
}

// TradeOrderDetail 含渠道响应和商户通知状态的支付详情。
type TradeOrderDetail struct {
	MchNo          string         `json:"mch_no,omitempty"`           // 商户编号，与应用编号共同限定数据范围
	MchName        string         `json:"mch_name,omitempty"`         // 商户名称
	AppNo          string         `json:"app_no,omitempty"`           // 商户下的应用编号
	AppName        string         `json:"app_name,omitempty"`         // 应用名称
	TradeNo        string         `json:"trade_no,omitempty"`         // 网关支付交易号
	OrderNo        string         `json:"order_no,omitempty"`         // 商户订单号，在商户和应用范围内定位订单
	AccountNo      string         `json:"account_no,omitempty"`       // 收单账号编号
	AccountName    string         `json:"account_name,omitempty"`     // 收单账号名称
	PaymentMethod  string         `json:"payment_method,omitempty"`   // 支付方式，如微信或支付宝
	PaymentProduct string         `json:"payment_product,omitempty"`  // 支付产品，如 JSAPI、H5 或 APP
	OutMchTradeNo  string         `json:"out_mch_trade_no,omitempty"` // 渠道返回的支付流水号
	Amount         int64          `json:"amount,omitempty"`           // 支付金额，单位为分
	Status         payment.Status `json:"status,omitempty"`           // 订单支付状态
	CreatedAt      time.Time      `json:"created_at"`                 // 记录创建时间
	OrderTime      time.Time      `json:"order_time"`                 // 商户侧下单时间
	RedirectURL    string         `json:"redirect_url,omitempty"`     // 支付完成后的页面跳转地址
	NotifyUrl      string         `json:"notify_url,omitempty"`       // 商户接收异步结果通知的地址
	ExtParams      string         `json:"ext_params,omitempty"`       // 商户随订单提交的扩展参数
	ThirdMsg       string         `json:"third_msg,omitempty"`        // 渠道返回的结果说明
	ThirdCode      string         `json:"third_code,omitempty"`       // 渠道原始响应码
	Subject        string         `json:"subject,omitempty"`          // 订单标题
	Desc           string         `json:"desc,omitempty"`             // 订单描述
	NotifyStatus   int            `json:"notify_status"`              // 商户异步通知的发送状态，独立于交易状态
	UserOpenId     string         `json:"user_open_id,omitempty"`     // 付款人在渠道应用内的用户标识
}

// RefundSearchRequest 后台退款单的筛选与分页条件。
type RefundSearchRequest struct {
	MchNo     string         `json:"mch_no" form:"mch_no"`         // 商户编号，与应用编号共同限定数据范围
	AppNo     string         `json:"app_no" form:"app_no"`         // 商户下的应用编号
	TradeNo   string         `json:"trade_no" form:"trade_no"`     // 网关支付交易号
	OrderNo   string         `json:"order_no" form:"order_no"`     // 商户订单号，在商户和应用范围内定位订单
	RefundNo  string         `json:"refund_no" form:"refund_no"`   // 商户退款单号，同一退款请求重试时保持不变
	StartTime time.Time      `json:"start_time" form:"start_time"` // 查询区间起始时间
	EndTime   time.Time      `json:"end_time" form:"end_time"`     // 查询区间结束时间
	Status    payment.Status `json:"status" form:"status"`         // 退款状态筛选条件，零值表示不限
	Page      int            `json:"page" form:"page"`             // 页码，从 1 开始
	PageSize  int            `json:"page_size" form:"page_size"`   // 每页记录数
}

// Validate 检查商户和查询时间范围并补齐分页默认值。
func (t *RefundSearchRequest) Validate() error {
	if t.StartTime.IsZero() {
		return errors.New("开始时间不能为空")
	}
	if t.EndTime.IsZero() {
		return errors.New("结束时间不能为空")
	}
	// 开始时间和结束时不能大于两个月
	if t.EndTime.Sub(t.StartTime) > 60*24*time.Hour*2 {
		return errors.New("时间间隔不能超过两个月")
	}
	if t.Page <= 0 {
		t.Page = 1
	}
	if t.PageSize <= 0 {
		t.PageSize = 10
	}
	if t.MchNo == "" {
		return errors.New("商户号不能为空")
	}
	return nil
}

// RefundOrderDetail 后台退款详情及原支付单关联信息。
type RefundOrderDetail struct {
	MchNo         string        `json:"mch_no,omitempty"`           // 商户编号，与应用编号共同限定数据范围
	MchName       string        `json:"mch_name,omitempty"`         // 商户名称
	AppNo         string        `json:"app_no,omitempty"`           // 商户下的应用编号
	AppName       string        `json:"app_name,omitempty"`         // 应用名称
	RefundNo      string        `json:"refund_no,omitempty"`        // 商户退款单号，同一退款请求重试时保持不变
	RefundTradeNo string        `json:"refund_trade_no,omitempty"`  // 网关退款交易号
	TradeNo       string        `json:"trade_no,omitempty"`         // 网关支付交易号
	OrderNo       string        `json:"order_no,omitempty"`         // 商户订单号，在商户和应用范围内定位订单
	AccountNo     string        `json:"account_no,omitempty"`       // 收单账号编号
	AccountName   string        `json:"account_name,omitempty"`     // 收单账号名称
	OutMchTradeNo string        `json:"out_mch_trade_no,omitempty"` // 渠道返回的退款流水号
	RefundAmount  int64         `json:"refund_amount,omitempty"`    // 退款金额，单位为分
	PaymentAmount int64         `json:"payment_amount,omitempty"`   // 原支付金额，单位为分
	Status        refund.Status `json:"status,omitempty"`           // 退款处理状态
	NotifyUrl     string        `json:"notify_url,omitempty"`       // 商户接收异步结果通知的地址
	ExtParams     string        `json:"ext_params,omitempty"`       // 商户随订单提交的扩展参数
	Reason        string        `json:"reason,omitempty"`           // 退款原因
	NotifyStatus  int           `json:"notify_status"`              // 商户异步通知的发送状态，独立于交易状态
	CreatedAt     time.Time     `json:"created_at"`                 // 记录创建时间
	SuccessTime   time.Time     `json:"success_time"`               // 退款成功时间，未成功时可能为零值
	ThirdMsg      string        `json:"third_msg"`                  // 渠道返回的结果说明
	RefundFrom    string        `json:"refund_from"`                // 退款发起来源，区分商户接口和管理后台
}

// Refund 管理员对指定支付单发起退款的参数。
type Refund struct {
	Amount  int64  `json:"amount" form:"amount"`     // 本次申请退款金额，单位为分
	Reason  string `json:"reason" form:"reason"`     // 退款原因
	MchNo   string `json:"mch_no" form:"mch_no"`     // 商户编号，与应用编号共同限定数据范围
	AppNo   string `json:"app_no" form:"app_no"`     // 商户下的应用编号
	OrderNo string `json:"order_no" form:"order_no"` // 商户订单号，在商户和应用范围内定位订单
}

// Validate 要求退款金额为正，且提供原因及原支付订单的归属和编号。
func (t *Refund) Validate() error {
	if t.Amount <= 0 {
		return errors.New("金额不能小于0")
	}
	if t.Reason == "" {
		return errors.New("原因不能为空")
	}
	if t.OrderNo == "" {
		return errors.New("订单号不能为空")
	}
	if t.AppNo == "" {
		return errors.New("应用编号不能为空")
	}
	if t.MchNo == "" {
		return errors.New("商户编号不能为空")
	}
	return nil
}

// TradeStatistic 看板中按日期及所选维度汇总的交易指标。
type TradeStatistic struct {
	AppName           string `json:"app_name,omitempty"`     // 应用名称
	MchName           string `json:"mch_name,omitempty"`     // 商户名称
	AccountName       string `json:"account_name,omitempty"` // 收单账号名称
	AppNo             string `json:"app_no"`                 // 商户下的应用编号
	AccountNo         string `json:"account_no"`             // 收单账号编号
	MchNo             string `json:"mch_no"`                 // 商户编号，与应用编号共同限定数据范围
	StatisticDate     string `json:"statistic_date"`         // 交易统计归属日期
	TotalOrder        int64  `json:"total_order"`            // 发起支付的订单笔数
	SuccessOrder      int64  `json:"success_order"`          // 支付成功笔数
	TotalAmount       int64  `json:"total_amount"`           // 发起支付的总金额，单位为分
	SuccessAmount     int64  `json:"success_amount"`         // 成功支付金额，单位为分
	RefundOrder       int64  `json:"refund_order"`           // 成功退款笔数
	RefundAmount      int64  `json:"refund_amount"`          // 退款金额，单位为分
	TotalRequestOrder int64  `json:"total_request_order"`    // 首次创建的订单总数
}

// MchTradeStatisticRequest 数据看板的统计日期和业务范围。
type MchTradeStatisticRequest struct {
	MchNo     string    `json:"mch_no" form:"mch_no"`           // 商户编号，与应用编号共同限定数据范围
	AppNo     string    `json:"app_no"  form:"app_no"`          // 商户下的应用编号
	AccountNo string    `json:"account_no"   form:"account_no"` // 收单账号编号
	StartTime time.Time `json:"start_time" form:"start_time"`   // 查询区间起始时间
	EndTime   time.Time `json:"end_time" form:"end_time"`       // 查询区间结束时间
	Page      int       `json:"page" form:"page"`               // 页码，从 1 开始
	PageSize  int       `json:"page_size" form:"page_size"`     // 每页记录数
}
