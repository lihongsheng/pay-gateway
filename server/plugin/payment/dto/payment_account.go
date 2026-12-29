package dto

import (
	"errors"
	"github.com/lihongsheng/payment-sdk/driver/iface"
	"time"

	"github.com/lihongsheng/payment-sdk/enum/payment"
)

// ---------- 支付账户 DTO ----------

// PaymentAccountCreateRequest 收单账号配置和关联支付产品的保存参数。
type PaymentAccountCreateRequest struct {
	ID            int64                `json:"id"`                                 // 编辑时传账号主键，新增时为 0
	Name          string               `json:"name"  binding:"required"`           // 收单账号名称
	Remark        string               `json:"remark"`                             // 内部备注
	AppNo         string               `json:"app_no"  binding:"required"`         // 商户下的应用编号
	MchNo         string               `json:"mch_no"`                             // 商户编号，与应用编号共同限定数据范围
	Channel       string               `json:"channel"  binding:"required"`        // 支付渠道编码
	Status        int64                `json:"status"  binding:"required"`         // 启停状态，1 启用，2 停用
	Extend        string               `json:"extend"`                             // 渠道扩展配置
	PaymentMethod []PaymentMethod      `json:"payment_method"  binding:"required"` // 账号启用的支付方式与产品组合
	ChannelOption *iface.ChannelOption `json:"channel_option"`                     // SDK 提供的渠道配置表单定义
	ChannelConfig string               `json:"channel_config"  binding:"required"` // 渠道账号配置 JSON，可能包含密钥
	MaxLimit      int64                `json:"max_limit"`                          // 当日成功支付笔数上限，非正数表示不限
}

// Validate 检查账号名称、应用、渠道配置和支付方式列表。
func (c PaymentAccountCreateRequest) Validate() error {
	if c.Name == "" {
		return errors.New("名称不能为空")
	}
	if c.AppNo == "" {
		return errors.New("应用编号不能为空")
	}
	if c.Channel == "" {
		return errors.New("支付渠道不能为空")
	}
	if c.ChannelConfig == "" {
		return errors.New("支付渠道配置不能为空")
	}
	if len(c.PaymentMethod) == 0 {
		return errors.New("支付产品不能为空")
	}
	return nil
}

// PaymentMethod 账号支持的一组支付方式和产品。
type PaymentMethod struct {
	Method  string `json:"method"`  // 支付方式编码
	Product string `json:"product"` // 支付产品编码，如 JSAPI
	Extend  string `json:"extend"`  // 渠道扩展配置
}

// PaymentAccountQueryRequest 后台收单账号筛选条件。
type PaymentAccountQueryRequest struct {
	Name    string `json:"name" form:"name"`       // 收单账号名称
	AppNo   string `json:"app_no" form:"app_no"`   // 商户下的应用编号
	MchNo   string `json:"mch_no" form:"mch_no"`   // 商户编号，与应用编号共同限定数据范围
	Channel string `json:"channel" form:"channel"` // 支付渠道编码
	Status  int64  `json:"status" form:"status"`   // 账号启停状态筛选条件
}

// SearchRequest 仓储查询支付单时使用的筛选与分页条件。
type SearchRequest struct {
	UseCursor  bool           // 是否按创建时间和主键向前翻页
	BeforeID   int64          // 上一页末条订单主键，续页时与 before_time 同传
	BeforeTime time.Time      // 上一页末条订单创建时间，续页时与 before_id 同传
	OrderNo    string         `json:"order_no" form:"order_no"`     // 商户订单号，在商户和应用范围内定位订单
	TradeNo    string         `json:"trade_no" form:"trade_no"`     // 网关支付交易号
	AppNo      string         `json:"app_no" form:"app_no"`         // 商户下的应用编号
	MchNo      string         `json:"mch_no" form:"mch_no"`         // 商户编号，与应用编号共同限定数据范围
	StartTime  time.Time      `json:"start_time" form:"start_time"` // 查询区间起始时间
	EndTime    time.Time      `json:"end_time" form:"end_time"`     // 查询区间结束时间
	Status     payment.Status `form:"status"`                       // 支付状态筛选条件，零值表示不限
	Page       int            `json:"page" form:"page"`             // 页码，从 1 开始
	PageSize   int            `json:"page_size" form:"page_size"`   // 每页记录数
}

// Validate 补齐分页默认值并要求指定商户及起止时间。
func (q *SearchRequest) Validate() error {
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.PageSize <= 0 {
		q.PageSize = 10
	}
	if q.MchNo == "" {
		return errors.New("商户不能为空")
	}
	if q.StartTime.IsZero() {
		return errors.New("开始时间不能为空")
	}
	if q.EndTime.IsZero() {
		return errors.New("结束时间不能为空")
	}
	return nil
}

// ---------- 支付账户响应 DTO ----------

// PaymentAccountDetail 后台编辑收单账号所需的配置及渠道能力。
type PaymentAccountDetail struct {
	ID                  int64                 `json:"id"`                    // 记录主键
	Name                string                `json:"name"`                  // 收单账号名称
	Remark              string                `json:"remark"`                // 内部备注
	AppNo               string                `json:"app_no"`                // 商户下的应用编号
	MchNo               string                `json:"mch_no"`                // 商户编号，与应用编号共同限定数据范围
	AccountNo           string                `json:"account_no"`            // 收单账号编号
	Channel             string                `json:"channel"`               // 支付渠道编码
	ChannelName         string                `json:"channel_name"`          // 支付渠道显示名称
	Status              int                   `json:"status"`                // 启停状态，1 启用，2 停用
	Extend              string                `json:"extend"`                // 渠道扩展配置
	ChannelConfig       string                `json:"channel_config"`        // 渠道账号配置 JSON，可能包含密钥
	PaymentMethodConfig []PaymentMethodConfig `json:"payment_method_config"` // 支付方式及产品的可用和选中情况
	ChannelOption       *iface.ChannelOption  `json:"channel_option"`        // SDK 提供的渠道配置表单定义
	CreatedAt           time.Time             `json:"created_at"`            // 记录创建时间
	ValidateStatus      int64                 `json:"validate_status"`       // 账号支付验证状态，1 表示测试支付已通过
	MaxLimit            int64                 `json:"max_limit"`             // 当日成功支付笔数上限，非正数表示不限
}

// PaymentMethodConfig 某种支付方式下可配置的产品列表。
type PaymentMethodConfig struct {
	Method  string                 `json:"method"`  // 支付方式编码
	Label   string                 `json:"label"`   // 页面显示名称
	Product []PaymentProductConfig `json:"product"` // 当前支付方式下可用的产品及选中状态
}

// PaymentProductConfig 渠道支付产品及其选中状态。
type PaymentProductConfig struct {
	Product string `json:"product"` // 支付产品编码，如 JSAPI
	Label   string `json:"label"`   // 页面显示名称
	Used    bool   `json:"used"`    // 当前收单账号是否已启用该支付产品
}
