package entity

import (
	"fmt"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"time"
)

type PaymentAccount struct {
	RouteScore     float64         `json:"-"`
	ID             int64           `json:"id"`
	Name           string          `json:"name"`            // 名字标识
	Remark         string          `json:"remark"`          // 描述
	AppNo          string          `json:"app_no"`          // 应用编号
	MchNo          string          `json:"mch_no"`          // 商户编号
	Channel        string          `json:"channel"`         // 支付渠道：Wechat 微信 | Alipay 支付宝 | Lakala 拉卡拉 | Fuiou 富有
	Status         enum.MchStatus  `json:"status"`          // 1 上线 2 下线
	Extend         string          `json:"extend"`          // 各个渠道的私有配置
	MaxLimit       int64           `json:"max_limit"`       // 权重
	ValidateStatus int64           `json:"validate_status"` // 是否验证 0 没有 1 验证通过
	AccountNo      string          `json:"account_no"`      // 账户编号
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
	ChannelConfig  string          `json:"channel_config"` // 各个渠道的私有配置
	PaymentMethod  []PaymentMethod `json:"payment_method"`
}

type PaymentMethod struct {
	Method  string
	Product string
	Extend  string
}

func (p PaymentAccount) Support(method, product string) bool {
	for _, item := range p.PaymentMethod {
		if item.Method == method && item.Product == product {
			return true
		}
	}
	return false
}

func GenAppAccountVersion() string {
	return fmt.Sprintf("%d", time.Now().UnixMilli())
	//version := ""
	//versiongList := make([]string, 0, len(accounts))
	//sort.Slice(accounts, func(i, j int) bool {
	//	return accounts[i].ID < accounts[j].ID
	//})
	//for _, account := range accounts {
	//	versiongList = append(versiongList, fmt.Sprintf("%d", account.ID))
	//}
	//version = strings.Join(versiongList, ",")
	//version = fmt.Sprintf("%x", version)
}
