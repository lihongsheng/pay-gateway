package entity

import (
	"fmt"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"time"
)

// PaymentAccount 选路和调用渠道所需的收单账号配置。
type PaymentAccount struct {
	RouteScore     float64         `json:"-"`               // 当前请求的路由评分，仅用于候选排序
	ID             int64           `json:"id"`              // 记录主键
	Name           string          `json:"name"`            // 收单账号名称
	Remark         string          `json:"remark"`          // 内部备注
	AppNo          string          `json:"app_no"`          // 商户下的应用编号
	MchNo          string          `json:"mch_no"`          // 商户编号，与应用编号共同限定数据范围
	Channel        string          `json:"channel"`         // 支付渠道编码
	Status         enum.MchStatus  `json:"status"`          // 启停状态，1 启用，2 停用
	Extend         string          `json:"extend"`          // 渠道扩展配置
	MaxLimit       int64           `json:"max_limit"`       // 当日成功支付笔数上限，非正数表示不限
	ValidateStatus int64           `json:"validate_status"` // 账号支付验证状态，1 表示测试支付已通过
	AccountNo      string          `json:"account_no"`      // 收单账号编号
	CreatedAt      time.Time       `json:"created_at"`      // 记录创建时间
	UpdatedAt      time.Time       `json:"updated_at"`      // 最近一次更新时间
	ChannelConfig  string          `json:"channel_config"`  // 渠道账号配置 JSON，可能包含密钥
	PaymentMethod  []PaymentMethod `json:"payment_method"`  // 账号支持的支付方式与产品组合
}

// PaymentMethod 账号支持的一组支付方式和产品。
type PaymentMethod struct {
	Method  string // 支付方式编码
	Product string // 支付产品编码，如 JSAPI
	Extend  string // 渠道扩展配置
}

// Support 检查账号是否配置了指定支付方式和产品的组合。
func (p PaymentAccount) Support(method, product string) bool {
	for _, item := range p.PaymentMethod {
		if item.Method == method && item.Product == product {
			return true
		}
	}
	return false
}

// GenAppAccountVersion 用毫秒时间戳标记账号配置变更，供应用账号列表缓存比较版本。
func GenAppAccountVersion() string {
	return fmt.Sprintf("%d", time.Now().UnixMilli())
}
