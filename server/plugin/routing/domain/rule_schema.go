package domain

import (
	"encoding/json"

	"github.com/lihongsheng/pay-gateway/plugin/routing/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/routing/dto"
	"github.com/lihongsheng/pay-gateway/plugin/routing/enum"
	"github.com/lihongsheng/pay-gateway/shared/rules"
)

// RuleSchemaService 规则 schema 服务，供前端 QueryBuilder 使用
type RuleSchemaService struct{}

// NewRuleSchemaService 创建规则 schema 服务
func NewRuleSchemaService() *RuleSchemaService {
	return &RuleSchemaService{}
}

// 内嵌规则定义随程序发布，解析失败时立即暴露资源错误，避免编辑器展示残缺的定义。
func mustDecodeDefinition(raw json.RawMessage) map[string]any {
	var definition map[string]any
	if err := json.Unmarshal(raw, &definition); err != nil {
		panic(err)
	}
	return definition
}

// GetSchema 返回完整的规则 schema 定义
func (s *RuleSchemaService) GetSchema() *dto.RuleSchema {
	definition := mustDecodeDefinition(rules.Schema())
	// 枚举选项直接取自共享规则定义，让编辑器提交的值与引擎校验使用同一份字典。
	choice := func(id, label string) dto.FieldDefinition {
		options := rules.Choices(id)
		values := make([]dto.OptionItem, 0, len(options))
		for _, v := range options {
			values = append(values, dto.OptionItem{Label: v, Value: v})
		}
		return dto.FieldDefinition{ID: id, Label: label, Type: "string", Input: "select", Operators: []string{"equal", "not_equal", "in", "not_in"}, Values: values}
	}
	numeric := func(id, label string) dto.FieldDefinition {
		return dto.FieldDefinition{ID: id, Label: label, Type: "integer", Input: "text", Operators: []string{"equal", "not_equal", "less", "less_or_equal", "greater", "greater_or_equal", "in", "not_in"}, Validation: &dto.FieldValidation{Min: ptrFloat64(0), Step: ptrFloat64(1)}}
	}
	var channels []dto.OptionItem
	for _, code := range enum.ChannelCodes() {
		channels = append(channels, dto.OptionItem{Label: code, Value: code})
	}
	return &dto.RuleSchema{
		DefaultChannelWeight: entity.DefaultChannelWeight, MaxChannelWeight: entity.MaxChannelWeight,
		Channels:      channels,
		Engines:       []dto.OptionItem{{Label: "内置规则引擎", Value: "builtin"}, {Label: "Expr", Value: "expr"}},
		SchemaVersion: 1, EngineVersion: "v1", DefinitionSchema: definition,
		Fields: []dto.FieldDefinition{
			{ID: "currency", Label: "支付币种", Type: "string", Input: "select", Operators: []string{"equal", "not_equal", "in", "not_in"}, Values: currencies()},
			choice("country", "账单国家"), choice("device", "设备"), choice("payment_method", "支付方式"),
			numeric("order_amount_minor", "订单金额（最小货币单位）"),
			numeric("account.[].success_bps", "今日成功率（基点）"),
		},
		Operators:         s.GetOperatorDefinitions(),
		Conditions:        s.GetConditionDefinitions(),
		RuleStatusOptions: s.GetRuleStatusOptions(),
	}
}

// GetOperatorDefinitions 操作符定义
func (s *RuleSchemaService) GetOperatorDefinitions() []dto.OperatorDefinition {
	ops := enum.AllOperators()
	result := make([]dto.OperatorDefinition, 0, len(ops))
	for _, op := range ops {
		result = append(result, dto.OperatorDefinition{
			ID:     string(op),
			Label:  op.Label(),
			Accept: op.AcceptFieldTypes(),
		})
	}
	return result
}

// GetConditionDefinitions 条件逻辑定义 (AND/OR)
func (s *RuleSchemaService) GetConditionDefinitions() []dto.ConditionLogicDefinition {
	return []dto.ConditionLogicDefinition{
		{ID: "AND", Label: "且"},
		{ID: "OR", Label: "或"},
	}
}

// GetRuleStatusOptions 规则状态选项
func (s *RuleSchemaService) GetRuleStatusOptions() []dto.StatusOption {
	statuses := enum.AllRuleStatuses()
	result := make([]dto.StatusOption, 0, len(statuses))
	for _, status := range statuses {
		result = append(result, dto.StatusOption{
			Label: status.Label(),
			Value: status.String(),
			Type:  status.TagType(),
		})
	}
	return result
}

func currencies() []dto.OptionItem {
	return []dto.OptionItem{
		{Label: "CNY", Value: "CNY"},
		{Label: "USD", Value: "USD"},
		{Label: "EUR", Value: "EUR"},
		{Label: "CAD", Value: "CAD"},
		{Label: "GBP", Value: "GBP"},
		{Label: "AUD", Value: "AUD"},
	}
}

func ptrFloat64(v float64) *float64 {
	return &v
}
