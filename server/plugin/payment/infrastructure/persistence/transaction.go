package persistence

import (
	"context"
	"errors"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"gorm.io/gorm"
)

type transactionKey struct{}

var errNoTransaction = errors.New("payment write requires a transaction")

type UnitOfWork struct{ DB *gorm.DB }

func (u UnitOfWork) Within(ctx context.Context, fn func(context.Context) error) error {
	if _, ok := ctx.Value(transactionKey{}).(*gorm.DB); ok {
		return fn(ctx)
	}
	return u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(context.WithValue(ctx, transactionKey{}, tx))
	})
}
func normalize(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return repo.ErrNotFound
	}
	return err
}
