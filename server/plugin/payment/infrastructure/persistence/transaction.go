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

// Within 嵌套调用时沿用上下文里的事务，最终由最外层根据返回错误统一提交或回滚。
func (u UnitOfWork) Within(ctx context.Context, fn func(context.Context) error) error {
	if _, ok := ctx.Value(transactionKey{}).(*gorm.DB); ok {
		return fn(ctx)
	}
	return u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(context.WithValue(ctx, transactionKey{}, tx))
	})
}

// normalize 将数据库的未找到错误转换为仓储契约，应用层无需识别 GORM 错误。
func normalize(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return repo.ErrNotFound
	}
	return err
}
