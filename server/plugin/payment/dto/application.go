package dto

import (
	"fmt"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
)

// ApplicationCacheInfo 支付应用及其所属商户的缓存数据。
type ApplicationCacheInfo struct {
	ID               int64                    `json:"id"`                           // 记录主键
	AppName          string                   `json:"app_name,omitempty"`           // 应用名称
	Secret           string                   `json:"secret,omitempty"`             // 应用验签密钥，仅供内部使用
	AppNo            string                   `json:"app_no,omitempty"`             // 商户下的应用编号
	MchNo            string                   `json:"mch_no,omitempty"`             // 商户编号，与应用编号共同限定数据范围
	PaymentTitle     string                   `json:"payment_title,omitempty"`      // 付款页面展示的标题
	PayIcon          string                   `json:"pay_icon,omitempty"`           // 付款页面展示的图标
	Status           enum.MchStatus           `json:"status,omitempty"`             // 启停状态，1 启用，2 停用
	IsCustomerDomain int64                    `json:"is_customer_domain,omitempty"` // 是否使用自定义域名，1 表示启用
	CustomerDomain   string                   `json:"customer_domain,omitempty"`    // 应用自定义域名地址
	ProxyHost        string                   `json:"proxy_host,omitempty"`         // 出站代理主机
	ProxyPort        int64                    `json:"proxy_port,omitempty"`         // 出站代理端口
	ProxyUser        string                   `json:"proxy_user,omitempty"`         // 代理认证用户名
	ProxyPwd         string                   `json:"proxy_pwd,omitempty"`          // 代理认证密码，禁止写入日志
	MchInfo          *ApplicationMchCacheInfo `json:"mch_info,omitempty"`           // 所属商户的缓存摘要
}

// ApplicationMchCacheInfo 应用缓存中的商户摘要。
type ApplicationMchCacheInfo struct {
	ID      int64          `json:"id"`                 // 记录主键
	MchName string         `json:"mch_name,omitempty"` // 商户名称
	MchNo   string         `json:"mch_no,omitempty"`   // 商户编号，与应用编号共同限定数据范围
	Status  enum.MchStatus `json:"status,omitempty"`   // 启停状态，1 启用，2 停用
}

// ApplicationCreateRequest 创建或编辑支付应用的参数。
type ApplicationCreateRequest struct {
	ID               int64          `json:"id"`                                      // 编辑时传应用主键，新增时为 0
	AppName          string         `json:"app_name" binding:"required,min=2"`       // 应用名称
	MchNo            string         `json:"mch_no"  binding:"omitempty,min=2"`       // 商户编号，与应用编号共同限定数据范围
	Desc             string         `json:"desc"`                                    // 应用描述
	PaymentTitle     string         `json:"payment_title"`                           // 付款页面展示的标题
	PayIcon          string         `json:"pay_icon"`                                // 付款页面展示的图标
	Status           enum.MchStatus `json:"status" binding:"required"`               // 启停状态，1 启用，2 停用
	IsCustomerDomain int64          `json:"is_customer_domain"`                      // 是否使用自定义域名，1 表示启用
	CustomerDomain   string         `json:"customer_domain" binding:"omitempty,url"` // 应用自定义域名地址
	ProxyHost        string         `json:"proxy_host"`                              // 出站代理主机
	ProxyPort        int64          `json:"proxy_port"`                              // 出站代理端口
	ProxyUser        string         `json:"proxy_user"`                              // 代理认证用户名
	ProxyPwd         string         `json:"proxy_pwd"`                               // 代理认证密码，禁止写入日志
	MultiChannel     int64          `json:"multi_channel"`                           // 是否启用多渠道收款
}

// Validate 检查应用归属和名称，启用自定义域名时还检查域名和代理参数。
func (a ApplicationCreateRequest) Validate() error {
	// 启用自定义域名时同时要求提供域名和代理地址，避免只配置入口却缺少出站代理参数。
	if a.IsCustomerDomain == 1 {
		if a.CustomerDomain == "" {
			return fmt.Errorf("代理模式下域名必须设置")
		}
		if a.ProxyHost == "" {
			return fmt.Errorf("代理模式下proxy_host 必须设置")
		}
		if a.ProxyPort == 0 {
			return fmt.Errorf("代理模式下proxy_port 必须设置")
		}
	}
	if a.MchNo == "" {
		return fmt.Errorf("商户编号不能为空")
	}
	if a.AppName == "" {
		return fmt.Errorf("应用名称不能为空")
	}
	return nil
}

// ApplicationQueryRequest 后台应用列表的筛选与分页条件。
type ApplicationQueryRequest struct {
	AppName  string         `json:"app_name" form:"app_name"`                       // 应用名称
	Status   enum.MchStatus `json:"status" form:"status"`                           // 启停状态，1 启用，2 停用
	MchNo    string         `json:"mch_no" form:"mch_no" binding:"omitempty,min=2"` // 商户编号，与应用编号共同限定数据范围
	AppNo    string         `json:"app_no" form:"app_no" binding:"omitempty,min=2"` // 商户下的应用编号
	AppNos   []string       `json:"app_nos" form:"app_nos"`                         // 限定查询的应用编号集合
	PageSize int            `json:"page_size" form:"page_size"`                     // 每页记录数
	Page     int            `json:"page" form:"page"`                               // 页码，从 1 开始
}

// ApplicationStatusRequest 切换支付应用启停状态的请求。
type ApplicationStatusRequest struct {
	ID     int64          `json:"id" form:"id" binding:"required,gt=0"`         // 记录主键
	Status enum.MchStatus `json:"status" form:"status" binding:"required,gt=0"` // 启停状态，1 启用，2 停用
}
