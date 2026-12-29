package application

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/lihongsheng/pay-gateway/plugin/routing/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/routing/dto"
	"github.com/lihongsheng/pay-gateway/plugin/routing/enum"
	"github.com/lihongsheng/pay-gateway/plugin/routing/repo"
)

// RoutingRuleService 路由规则服务接口
type RoutingRuleService interface {
	// Page 返回规则分页明细及所属商户、应用的状态概览。
	Page(ctx context.Context, req *dto.RoutingRuleQueryRequest) (*dto.RoutingRulePageResult, error)
	// GetByID 在 scope 指定的商户范围内查询规则，平台可传空范围。
	GetByID(ctx context.Context, id int64, scope string) (*dto.RoutingRuleResponse, error)
	// Create 校验条件、执行动作和账号后保存规则，返回操作提示。
	Create(ctx context.Context, req *dto.RoutingRuleCreateRequest) (string, error)
	// Update 只修改已停用规则，保留原规则编号与商户归属。
	Update(ctx context.Context, req *dto.RoutingRuleCreateRequest) (string, error)
	// ToggleStatus 核对商户范围，启用前重新检查规则编译结果与账号可用性。
	ToggleStatus(ctx context.Context, req *dto.RoutingRuleStatusRequest, scope string) error
	// ListAvailableAccounts 返回当前应用可绑定的账号，编辑时排除本规则自身的占用。
	ListAvailableAccounts(ctx context.Context, ruleID int64, merchant, app string) ([]dto.AvailableAccount, error)
}

type routingRuleService struct {
	accounts repo.AccountReader
	ruleRepo repo.RoutingRuleRepo
}

// NewRoutingRuleService 创建路由规则服务
func NewRoutingRuleService(accounts repo.AccountReader, ruleRepo repo.RoutingRuleRepo) RoutingRuleService {
	return &routingRuleService{
		accounts: accounts, ruleRepo: ruleRepo,
	}
}

// Page 分页查询路由规则
func (s *routingRuleService) Page(ctx context.Context, req *dto.RoutingRuleQueryRequest) (*dto.RoutingRulePageResult, error) {
	if req.PageSize < 1 {
		req.PageSize = 10
	}
	if req.Page < 1 {
		req.Page = 1
	}

	rules, total, err := s.ruleRepo.Page(ctx, req)
	if err != nil {
		return nil, err
	}

	// 获取统计摘要
	summary, err := s.ruleRepo.Summary(ctx, req)
	if err != nil {
		return nil, err
	}

	// 转换为响应格式
	rows := make([]dto.RoutingRuleResponse, 0, len(rules))
	for _, r := range rules {
		resp, err := toResponse(r)
		if err != nil {
			return nil, err
		}
		rows = append(rows, *resp)
	}

	return &dto.RoutingRulePageResult{
		Rows:    rows,
		Total:   total,
		Summary: *summary,
	}, nil
}

// GetByID 获取路由规则详情
func (s *routingRuleService) GetByID(ctx context.Context, id int64, scope string) (*dto.RoutingRuleResponse, error) {
	rule, err := s.ruleRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := rule.CheckScope(scope); err != nil {
		return nil, err
	}
	return toResponse(rule)
}

// Create 新增路由规则
func (s *routingRuleService) Create(ctx context.Context, req *dto.RoutingRuleCreateRequest) (string, error) {
	rule, err := s.validateRule(ctx, req)
	if err != nil {
		return "", err
	}

	// 生成规则编号
	ruleNo, err := s.ruleRepo.NextRuleNo(ctx)
	if err != nil {
		return "", err
	}

	rule.RuleNo = ruleNo
	rule.RuleStatus = enum.RuleStatusInactive

	if err := s.ruleRepo.Create(ctx, rule); err != nil {
		return "", err
	}

	return "创建成功", nil
}

// Update 更新路由规则
func (s *routingRuleService) Update(ctx context.Context, req *dto.RoutingRuleCreateRequest) (string, error) {
	if req.ID <= 0 {
		return "", errors.New("规则ID不能为空")
	}

	existing, err := s.ruleRepo.GetByID(ctx, req.ID)
	if err != nil {
		return "", errors.New("规则不存在")
	}

	if err := existing.CheckEditable(req.MchNo); err != nil {
		return "", err
	}

	rule, err := s.validateRule(ctx, req)
	if err != nil {
		return "", err
	}

	// 保留已有编号、状态和审计字段，只替换本次校验通过的可编辑内容。
	existing.Engine, existing.EngineVersion, existing.SchemaVersion = rule.Engine, rule.EngineVersion, rule.SchemaVersion
	existing.AppNo, existing.RuleName, existing.RuleDesc = rule.AppNo, rule.RuleName, rule.RuleDesc
	existing.RuleJSON, existing.RuleDSL, existing.ThenJSON = rule.RuleJSON, rule.RuleDSL, rule.ThenJSON
	existing.Priority = rule.Priority

	if err := s.ruleRepo.Update(ctx, existing); err != nil {
		return "", err
	}

	return "更新成功", nil
}

// ToggleStatus 切换规则状态
func (s *routingRuleService) ToggleStatus(ctx context.Context, req *dto.RoutingRuleStatusRequest, scope string) error {
	existing, err := s.ruleRepo.GetByID(ctx, req.ID)
	if err != nil {
		return errors.New("规则不存在")
	}

	if err := existing.CheckScope(scope); err != nil {
		return err
	}
	targetStatus := enum.RuleStatusFromString(req.RuleStatus)

	// 如果已经是目标状态，直接返回
	if existing.RuleStatus == targetStatus {
		return nil
	}

	// 保存后账号可能已停用或被占用，激活前重新编译并检查当前可用性。
	if targetStatus == enum.RuleStatusActive {
		program, err := compileRule(existing)
		if err != nil {
			return err
		}
		if err = s.checkAccounts(ctx, existing.MchNo, existing.AppNo, existing.ID, program.then.Accounts); err != nil {
			return err
		}
	}
	return s.ruleRepo.UpdateStatus(ctx, req.ID, targetStatus)
}

// ListAvailableAccounts 获取可用收单账号
func (s *routingRuleService) ListAvailableAccounts(ctx context.Context, ruleID int64, merchant, app string) ([]dto.AvailableAccount, error) {
	if ruleID > 0 {
		rule, err := s.ruleRepo.GetByID(ctx, ruleID)
		if err != nil {
			return nil, err
		}
		if err := rule.CheckScope(merchant); err != nil {
			return nil, err
		}
		merchant = rule.MchNo
		if app == "" {
			app = rule.AppNo
		}
	}
	if merchant == "" || app == "" {
		return []dto.AvailableAccount{}, nil
	}
	return s.accounts.Available(ctx, merchant, app, ruleID)
}

// validateRule 校验规则
func (s *routingRuleService) validateRule(ctx context.Context, req *dto.RoutingRuleCreateRequest) (*entity.Rule, error) {
	if req.MchNo == "" {
		return nil, errors.New("请选择商户")
	}
	if req.AppNo == "" {
		return nil, errors.New("请选择应用")
	}
	if req.RuleName == "" {
		return nil, errors.New("规则名称不能为空")
	}

	// 校验规则 JSON 结构
	if req.Engine == "" {
		if req.ID > 0 {
			return nil, errors.New("编辑规则时请明确选择引擎")
		}
		req.Engine = "builtin"
	}
	if req.Rules == nil {
		return nil, errors.New("请填写规则条件")
	}

	rule, err := validateEngine(req)
	if err != nil {
		return nil, err
	}
	if err = s.checkAccounts(ctx, req.MchNo, req.AppNo, req.ID, req.Then.Accounts); err != nil {
		return nil, err
	}
	rule.MchNo, rule.AppNo = req.MchNo, req.AppNo
	rule.RuleName, rule.RuleDesc, rule.Priority = req.RuleName, req.RuleDesc, req.Priority
	return rule, nil
}

func (s *routingRuleService) checkAccounts(ctx context.Context, merchant, app string, id int64, selected []string) error {
	if len(selected) == 0 {
		return nil
	}
	if s.accounts == nil {
		return errors.New("收单账号不可用")
	}
	// 查询时排除本条规则的绑定，允许编辑时保留原账号，再逐一核对提交的账号。
	accounts, err := s.accounts.Available(ctx, merchant, app, id)
	if err != nil {
		return err
	}
	available := make(map[string]bool, len(accounts))
	for _, a := range accounts {
		available[a.AccountNo] = true
	}
	for _, no := range selected {
		if !available[no] {
			return errors.New("所选收单账号不可用或已被其他规则绑定")
		}
	}
	return nil
}

// toResponse 将数据库模型转换为前端响应格式
func toResponse(m *entity.Rule) (*dto.RoutingRuleResponse, error) {
	resp := &dto.RoutingRuleResponse{
		Engine: m.Engine, EngineVersion: m.EngineVersion, SchemaVersion: m.SchemaVersion,
		ID:         m.ID,
		RuleNo:     m.RuleNo,
		MchNo:      m.MchNo,
		AppNo:      m.AppNo,
		RuleName:   m.RuleName,
		RuleDesc:   m.RuleDesc,
		RuleStatus: m.RuleStatus.String(),
		Priority:   m.Priority,
		CreateTime: m.CreatedAt.Format("2006-01-02 15:04:05"),
		UpdateTime: m.UpdatedAt.Format("2006-01-02 15:04:05"),
	}

	// 解析 RuleJSON
	if m.RuleJSON != "" && m.RuleJSON != "{}" {
		var rules map[string]any
		if err := json.Unmarshal([]byte(m.RuleJSON), &rules); err == nil {
			resp.Rules = rules
		}
	}

	if err := json.Unmarshal([]byte(m.ThenJSON), &resp.Then); err != nil {
		return nil, errors.New("路由执行动作解析失败")
	}
	return resp, nil
}
