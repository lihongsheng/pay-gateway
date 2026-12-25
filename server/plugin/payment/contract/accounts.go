// Package contract publishes the payment capabilities available to other plugins.
package contract

import "context"

type Account struct {
	Number  string
	Channel string
	Name    string
}
type Accounts interface {
	Enabled(ctx context.Context, merchant, app string) ([]Account, error)
}
