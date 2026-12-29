package repo

import (
	"context"

	"github.com/lihongsheng/pay-gateway/plugin/cashier/domain"
)

// Themes resolves an application override or its merchant default within an authenticated scope.
type Themes interface {
	// Lookup 优先查找商户下指定应用的主题，未配置时回退到该商户的默认主题。
	Lookup(ctx context.Context, merchantNo, appNo string) (domain.Theme, error)
}
