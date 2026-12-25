package repo

import (
	"context"

	"github.com/lihongsheng/pay-gateway/plugin/cashier/domain"
)

// Themes resolves an application override or its merchant default within an authenticated scope.
type Themes interface {
	Lookup(ctx context.Context, merchantNo, appNo string) (domain.Theme, error)
}
