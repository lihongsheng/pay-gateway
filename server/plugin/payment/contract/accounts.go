// Package contract publishes the read-only payment capabilities available to other plugins.
package contract

import "context"

type Account struct {
	Number string
	Name   string
}
type Accounts interface {
	Enabled(ctx context.Context, merchant, app string) ([]Account, error)
}
