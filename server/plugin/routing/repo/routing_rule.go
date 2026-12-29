package repo

import (
	"context"
	"github.com/lihongsheng/pay-gateway/plugin/routing/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/routing/dto"
	"github.com/lihongsheng/pay-gateway/plugin/routing/enum"
)

// RoutingRuleRepo 路由规则仓储接口
type RoutingRuleRepo interface {
	// Page 按查询条件和排序读取规则，返回当前页及匹配总数。
	Page(ctx context.Context, req *dto.RoutingRuleQueryRequest) ([]*entity.Rule, int64, error)
	// Summary 按商户和应用汇总规则总数与启停数量，不受列表分页影响。
	Summary(ctx context.Context, req *dto.RoutingRuleQueryRequest) (*dto.RoutingRuleSummary, error)
	// GetByID 按主键读取未删除的规则，商户范围由调用方核对。
	GetByID(ctx context.Context, id int64) (*entity.Rule, error)
	// Create 插入已校验的规则及编译后的 DSL。
	Create(ctx context.Context, rule *entity.Rule) error
	// Update 按主键保存规则实体及对应的条件、动作和 DSL。
	Update(ctx context.Context, rule *entity.Rule) error
	// UpdateStatus 仅切换未删除规则的启用状态。
	UpdateStatus(ctx context.Context, id int64, status enum.RuleStatus) error
	// NextRuleNo 按当前日期和记录数生成候选规则编号。
	NextRuleNo(ctx context.Context) (string, error)
}

// AccountReader 按规则绑定关系筛选可配置账号。
type AccountReader interface {
	// Available 查询已启用且未被其他规则绑定的账号，exceptRule 为编辑中的规则主键。
	Available(ctx context.Context, mchNo, appNo string, exceptRule int64) ([]dto.AvailableAccount, error)
}

// ActiveRules 提供订单决策所需的有序规则列表。
type ActiveRules interface {
	// Active 按优先级降序返回指定商户和应用的启用规则，同级按编号升序。
	Active(ctx context.Context, merchant, app string) ([]*entity.Rule, error)
}
