package repo

import (
	"context"
	"github.com/lihongsheng/pay-gateway/plugin/risk/domain/entity"
	"github.com/lihongsheng/pay-gateway/shared/rules"
)

// Store 管理风控策略版本和人工复核记录。
type Store interface {
	// List 按商户和应用读取启用策略，两者均为空时返回管理端完整列表。
	List(context.Context, string, string) ([]entity.Policy, error)
	// Save 新建策略或按版本更新已停用的策略，禁止更改归属。
	Save(context.Context, entity.Policy) error
	// Toggle 按策略主键和预期版本切换启用状态，冲突时返回错误。
	Toggle(context.Context, uint, uint, bool) error
	// Lookup 按商户、应用和订单号返回最新复核记录，无记录时返回 nil 和空错误。
	Lookup(context.Context, rules.RiskRequest) (*entity.Case, error)
	// Record 保存命中快照并返回实际生效的记录，并发写入时可能与提交值不同。
	Record(context.Context, entity.Case) (*entity.Case, error)
	// Cases 按订单号、商户或应用检索复核记录，返回指定页和总数。
	Cases(context.Context, string, int) ([]entity.Case, int64, error)
	// Review 按记录主键和复核人主键提交批准或驳回结论，仅允许处理待复核记录。
	Review(context.Context, uint, uint, string) error
}
