package persistence

import (
	"context"
	"fmt"
	"github.com/lihongsheng/pay-gateway/plugin/routing/domain/entity"

	"time"

	"github.com/lihongsheng/pay-gateway/plugin/routing/dto"
	"github.com/lihongsheng/pay-gateway/plugin/routing/enum"
	"github.com/lihongsheng/pay-gateway/plugin/routing/infrastructure/persistence/model"
	"gorm.io/gorm"
)

type routingRuleRepoImpl struct {
	db *gorm.DB
}

// NewRoutingRuleRepo 创建路由规则仓储
func NewRoutingRuleRepo(db *gorm.DB) *routingRuleRepoImpl {
	return &routingRuleRepoImpl{db: db}
}

// Page 分页查询路由规则
func (r *routingRuleRepoImpl) Page(ctx context.Context, req *dto.RoutingRuleQueryRequest) ([]*entity.Rule, int64, error) {
	var rules []*model.PayRoutingRule
	var total int64

	query := r.buildQuery(ctx, req)

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if req.PageSize < 1 {
		req.PageSize = 10
	}
	if req.Page < 1 {
		req.Page = 1
	}

	offset := (req.Page - 1) * req.PageSize
	query = query.Offset(offset).Limit(req.PageSize)

	// 默认按优先级降序、创建时间降序
	orderBy := "priority DESC, created_at DESC"
	columns := map[string]string{"id": "id", "ruleNo": "rule_no", "ruleName": "rule_name", "priority": "priority", "ruleStatus": "rule_status", "createTime": "created_at", "updateTime": "updated_at", "created_at": "created_at", "updated_at": "updated_at", "rule_name": "rule_name", "rule_status": "rule_status", "rule_no": "rule_no"}
	if column, ok := columns[req.OrderBy]; ok {
		dir := "ASC"
		if req.OrderDir == "desc" || req.OrderDir == "DESC" {
			dir = "DESC"
		}
		orderBy = fmt.Sprintf("%s %s, priority DESC, created_at DESC", column, dir)
	}
	query = query.Order(orderBy)

	if err := query.Find(&rules).Error; err != nil {
		return nil, 0, err
	}

	out := make([]*entity.Rule, 0, len(rules))
	for _, v := range rules {
		out = append(out, toEntity(v))
	}
	return out, total, nil
}

// Summary 统计摘要
func (r *routingRuleRepoImpl) Summary(ctx context.Context, req *dto.RoutingRuleQueryRequest) (*dto.RoutingRuleSummary, error) {
	baseQuery := r.db.WithContext(ctx).Model(&model.PayRoutingRule{}).Where("deleted_at IS NULL")

	if req.MchNo != "" {
		baseQuery = baseQuery.Where("mch_no = ?", req.MchNo)
	}
	if req.AppNo != "" {
		baseQuery = baseQuery.Where("app_no = ?", req.AppNo)
	}
	baseQuery = baseQuery.Session(&gorm.Session{})
	var summary dto.RoutingRuleSummary

	// 总数
	if err := baseQuery.Count(&summary.Total).Error; err != nil {
		return nil, err
	}

	// 激活中
	if err := baseQuery.
		Where("rule_status = ? AND deleted_at IS NULL", enum.RuleStatusActive).
		Count(&summary.Active).Error; err != nil {
		return nil, err
	}

	// 未激活
	summary.Inactive = summary.Total - summary.Active

	// 单商户规则
	if err := baseQuery.
		Where("rule_attribute = ? AND deleted_at IS NULL", "single_merchant").
		Count(&summary.SingleMerchant).Error; err != nil {
		return nil, err
	}

	// 多商户规则
	if err := baseQuery.
		Where("rule_attribute = ? AND deleted_at IS NULL", "multi_merchant").
		Count(&summary.MultiMerchant).Error; err != nil {
		return nil, err
	}

	return &summary, nil
}

// GetByID 根据ID获取路由规则
func (r *routingRuleRepoImpl) GetByID(ctx context.Context, id int64) (*entity.Rule, error) {
	var rule model.PayRoutingRule
	err := r.db.WithContext(ctx).
		Where("id = ? AND deleted_at IS NULL", id).
		First(&rule).Error
	if err != nil {
		return nil, err
	}
	return toEntity(&rule), nil
}

// Create 创建路由规则
func (r *routingRuleRepoImpl) Create(ctx context.Context, rule *entity.Rule) error {
	return r.db.WithContext(ctx).Create(toRow(rule)).Error
}

// Update 更新路由规则
func (r *routingRuleRepoImpl) Update(ctx context.Context, rule *entity.Rule) error {
	return r.db.WithContext(ctx).Save(toRow(rule)).Error
}

// UpdateStatus 切换规则状态
func (r *routingRuleRepoImpl) UpdateStatus(ctx context.Context, id int64, status enum.RuleStatus) error {
	return r.db.WithContext(ctx).Model(&model.PayRoutingRule{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Update("rule_status", status).Error
}

// NextRuleNo 生成规则编号
func (r *routingRuleRepoImpl) NextRuleNo(ctx context.Context) (string, error) {
	var count int64
	if err := r.db.WithContext(ctx).Model(&model.PayRoutingRule{}).Count(&count).Error; err != nil {
		return "", err
	}
	now := time.Now()
	return fmt.Sprintf("RR%s%04d", now.Format("20060102"), count+1), nil
}

// buildQuery 构建查询条件
func (r *routingRuleRepoImpl) buildQuery(ctx context.Context, req *dto.RoutingRuleQueryRequest) *gorm.DB {
	query := r.db.WithContext(ctx).Model(&model.PayRoutingRule{}).Where("deleted_at IS NULL")

	if req.RuleName != "" {
		query = query.Where("rule_name LIKE ?", "%"+req.RuleName+"%")
	}
	if req.RuleStatus != "" {
		status := enum.RuleStatusFromString(req.RuleStatus)
		query = query.Where("rule_status = ?", status)
	}
	if req.RuleAttribute != "" {
		query = query.Where("rule_attribute = ?", req.RuleAttribute)
	}
	if req.MchNo != "" {
		query = query.Where("mch_no = ?", req.MchNo)
	}
	if req.AppNo != "" {
		query = query.Where("app_no = ?", req.AppNo)
	}
	if req.BeginTime != "" {
		query = query.Where("created_at >= ?", req.BeginTime+" 00:00:00")
	}
	if req.EndTime != "" {
		query = query.Where("created_at <= ?", req.EndTime+" 23:59:59")
	}

	return query
}

func toRow(v *entity.Rule) *model.PayRoutingRule {
	return &model.PayRoutingRule{ID: v.ID, Engine: v.Engine, EngineVersion: v.EngineVersion, SchemaVersion: v.SchemaVersion,
		RuleNo:         v.RuleNo,
		RuleName:       v.RuleName,
		RuleDesc:       v.RuleDesc,
		RuleStatus:     v.RuleStatus,
		RuleAttribute:  v.RuleAttribute,
		ConditionLogic: v.ConditionLogic,
		RuleJSON:       v.RuleJSON, RuleDSL: v.RuleDSL,
		RuleAttributeValue: v.RuleAttributeValue,
		Priority:           v.Priority,
		CreateBy:           v.CreateBy,
		UpdateBy:           v.UpdateBy,
		Remark:             v.Remark,
		MchNo:              v.MchNo,
		AppNo:              v.AppNo,
		CreatedAt:          v.CreatedAt,
		UpdatedAt:          v.UpdatedAt,
		DeletedAt:          v.DeletedAt}
}
func toEntity(v *model.PayRoutingRule) *entity.Rule {
	engine, dsl := v.Engine, v.RuleDSL
	// Recompile retired v1 rules from the editor tree. Never execute the old DSL.
	if engine == "grule" && v.EngineVersion == "v1" {
		engine, dsl = "expr", ""
	}
	return &entity.Rule{ID: v.ID, Engine: engine, EngineVersion: v.EngineVersion, SchemaVersion: v.SchemaVersion,
		RuleNo:         v.RuleNo,
		RuleName:       v.RuleName,
		RuleDesc:       v.RuleDesc,
		RuleStatus:     v.RuleStatus,
		RuleAttribute:  v.RuleAttribute,
		ConditionLogic: v.ConditionLogic,
		RuleJSON:       v.RuleJSON, RuleDSL: dsl,
		RuleAttributeValue: v.RuleAttributeValue,
		Priority:           v.Priority,
		CreateBy:           v.CreateBy,
		UpdateBy:           v.UpdateBy,
		Remark:             v.Remark,
		MchNo:              v.MchNo,
		AppNo:              v.AppNo,
		CreatedAt:          v.CreatedAt,
		UpdatedAt:          v.UpdatedAt,
		DeletedAt:          v.DeletedAt}
}

func (r *routingRuleRepoImpl) Active(ctx context.Context, merchant, app string) ([]*entity.Rule, error) {
	var rows []*model.PayRoutingRule
	err := r.db.WithContext(ctx).Where("mch_no = ? AND app_no = ? AND deleted_at IS NULL AND rule_status = ? AND engine <> ?", merchant, app, enum.RuleStatusActive, "legacy").Order("priority DESC,rule_no ASC").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	result := make([]*entity.Rule, 0, len(rows))
	for _, row := range rows {
		result = append(result, toEntity(row))
	}
	return result, nil
}
