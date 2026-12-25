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
	// 分页查询路由规则
	Page(ctx context.Context, req *dto.RoutingRuleQueryRequest) (*dto.RoutingRulePageResult, error)
	// 获取路由规则详情
	GetByID(ctx context.Context, id int64, scope string) (*dto.RoutingRuleResponse, error)
	// 新增路由规则
	Create(ctx context.Context, req *dto.RoutingRuleCreateRequest) (string, error)
	// 更新路由规则
	Update(ctx context.Context, req *dto.RoutingRuleCreateRequest) (string, error)
	// 切换规则状态
	ToggleStatus(ctx context.Context, req *dto.RoutingRuleStatusRequest, scope string) error
	// 获取可用收单账号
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
	dsl, err := s.validateRule(ctx, req)
	if err != nil {
		return "", err
	}

	// 生成规则编号
	ruleNo, err := s.ruleRepo.NextRuleNo(ctx)
	if err != nil {
		return "", err
	}

	// 序列化规则 JSON
	ruleJSON, err := json.Marshal(req.Rules)
	if err != nil {
		return "", errors.New("规则JSON序列化失败")
	}

	thenJSON, err := json.Marshal(req.Then)
	if err != nil {
		return "", errors.New("执行动作序列化失败")
	}

	rule := &entity.Rule{
		Engine: req.Engine, EngineVersion: req.EngineVersion, SchemaVersion: req.SchemaVersion,
		RuleNo:     ruleNo,
		MchNo:      req.MchNo,
		AppNo:      req.AppNo,
		RuleName:   req.RuleName,
		RuleDesc:   req.RuleDesc,
		RuleStatus: enum.RuleStatusInactive, // 新建默认未激活
		RuleJSON:   string(ruleJSON),
		RuleDSL:    dsl,
		ThenJSON:   string(thenJSON),
		Priority:   req.Priority,
	}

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

	dsl, err := s.validateRule(ctx, req)
	if err != nil {
		return "", err
	}

	// 序列化规则 JSON
	ruleJSON, err := json.Marshal(req.Rules)
	if err != nil {
		return "", errors.New("规则JSON序列化失败")
	}

	thenJSON, err := json.Marshal(req.Then)
	if err != nil {
		return "", errors.New("执行动作序列化失败")
	}

	existing.Engine, existing.EngineVersion, existing.SchemaVersion = req.Engine, req.EngineVersion, req.SchemaVersion
	existing.MchNo = req.MchNo
	existing.AppNo = req.AppNo
	existing.RuleName = req.RuleName
	existing.RuleDesc = req.RuleDesc
	existing.RuleJSON = string(ruleJSON)
	existing.RuleDSL = dsl
	existing.ThenJSON = string(thenJSON)
	existing.Priority = req.Priority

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
func (s *routingRuleService) validateRule(ctx context.Context, req *dto.RoutingRuleCreateRequest) (string, error) {
	if req.MchNo == "" {
		return "", errors.New("请选择商户")
	}
	if req.AppNo == "" {
		return "", errors.New("请选择应用")
	}
	if req.RuleName == "" {
		return "", errors.New("规则名称不能为空")
	}

	// 校验规则 JSON 结构
	if req.Engine == "" {
		if req.ID > 0 {
			return "", errors.New("编辑规则时请明确选择引擎")
		}
		req.Engine = "builtin"
	}
	if req.Rules == nil {
		return "", errors.New("请填写规则条件")
	}

	dsl, err := validateEngine(req)
	if err != nil {
		return "", err
	}
	if err = s.checkAccounts(ctx, req.MchNo, req.AppNo, req.ID, req.Then.Accounts); err != nil {
		return "", err
	}
	return dsl, nil
}

func (s *routingRuleService) checkAccounts(ctx context.Context, merchant, app string, id int64, selected []string) error {
	if len(selected) == 0 {
		return nil
	}
	if s.accounts == nil {
		return errors.New("收单账号不可用")
	}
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
