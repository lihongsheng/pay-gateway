package repo

import (
	"context"
	"github.com/lihongsheng/pay-gateway/plugin/routing/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/routing/dto"
	"github.com/lihongsheng/pay-gateway/plugin/routing/enum"
)

// RoutingRuleRepo 路由规则仓储接口
type RoutingRuleRepo interface {
	// 分页查询
	Page(ctx context.Context, req *dto.RoutingRuleQueryRequest) ([]*entity.Rule, int64, error)
	// 统计摘要
	Summary(ctx context.Context, req *dto.RoutingRuleQueryRequest) (*dto.RoutingRuleSummary, error)
	// 根据ID获取
	GetByID(ctx context.Context, id int64) (*entity.Rule, error)
	// 创建
	Create(ctx context.Context, rule *entity.Rule) error
	// 更新
	Update(ctx context.Context, rule *entity.Rule) error
	// 切换状态
	UpdateStatus(ctx context.Context, id int64, status enum.RuleStatus) error
	// 生成规则编号
	NextRuleNo(ctx context.Context) (string, error)
}

type AccountReader interface {
	Available(ctx context.Context, mchNo, appNo string, exceptRule int64) ([]dto.AvailableAccount, error)
}

type ActiveRules interface {
	Active(ctx context.Context, merchant, app string) ([]*entity.Rule, error)
}
