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
	Lookup(context.Context, rules.RiskRequest) (*entity.Case, error)
	Record(context.Context, entity.Case) (*entity.Case, error)
	Cases(context.Context, string, int) ([]entity.Case, int64, error)
	Review(context.Context, uint, uint, string) error
}
