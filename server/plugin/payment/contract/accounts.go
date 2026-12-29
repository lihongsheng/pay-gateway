// Package contract publishes the payment capabilities available to other plugins.
package contract

import "context"

// Account 提供给路由插件的已启用账号摘要。
type Account struct {
	Number  string // 收单账号编号
	Channel string // 支付渠道编码
	Name    string // 收单账号名称
}

// Accounts 向路由插件提供可选收单账号目录。
type Accounts interface {
	// Enabled 只返回指定商户和应用下已启用的账号摘要，不包含渠道凭据。
	Enabled(ctx context.Context, merchant, app string) ([]Account, error)
}
