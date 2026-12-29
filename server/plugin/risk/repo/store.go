package repo

import (
	"context"
	"github.com/lihongsheng/pay-gateway/plugin/risk/domain/entity"
	"github.com/lihongsheng/pay-gateway/shared/rules"
)

type Store interface {
	List(context.Context, string, string) ([]entity.Policy, error)
	Save(context.Context, entity.Policy) error
	Toggle(context.Context, uint, uint, bool) error
	// Lookup 返回该商户和应用下订单最新的复核记录，无记录时返回 nil, nil。
	Lookup(context.Context, rules.RiskRequest) (*entity.Case, error)
	// Record 返回实际生效的记录，并发提交时可能与传入的候选记录不同。
	Record(context.Context, entity.Case) (*entity.Case, error)
	Cases(context.Context, string, int) ([]entity.Case, int64, error)
	Review(context.Context, uint, uint, string) error
}
