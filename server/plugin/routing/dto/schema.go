package dto

// FieldDefinition 条件字段定义
type FieldDefinition struct {
	ID         string           `json:"id"`                   // 条件字段标识，对应规则输入中的键
	Label      string           `json:"label"`                // 页面显示名称
	Type       string           `json:"type"`                 // 条件字段的数据类型
	Input      string           `json:"input"`                // 编辑器使用的输入控件类型
	Values     []OptionItem     `json:"values,omitempty"`     // 可选的枚举值及对应标签
	Operators  []string         `json:"operators"`            // 当前字段支持的操作符标识
	Validation *FieldValidation `json:"validation,omitempty"` // 可选的输入值校验约束
}

// OptionItem 选项键值对
type OptionItem struct {
	Label string `json:"label"` // 页面显示名称
	Value any    `json:"value"` // 选中后提交的实际值
}

// FieldValidation 字段校验规则
type FieldValidation struct {
	Min  *float64 `json:"min,omitempty"`  // 允许的最小值，空指针表示未设置下限
	Step *float64 `json:"step,omitempty"` // 输入步长，空指针表示未指定
}

// OperatorDefinition 操作符定义
type OperatorDefinition struct {
	ID     string   `json:"id"`     // 操作符编码
	Label  string   `json:"label"`  // 页面显示名称
	Accept []string `json:"accept"` // 操作符适用的数据类型
}

// ConditionLogicDefinition 条件逻辑定义 (AND/OR)
type ConditionLogicDefinition struct {
	ID    string `json:"id"`    // 条件组连接符，如 AND 或 OR
	Label string `json:"label"` // 页面显示名称
}

// StatusOption 规则状态选项
type StatusOption struct {
	Label string `json:"label"` // 页面显示名称
	Value string `json:"value"` // 状态编码
	Type  string `json:"type"`  // 状态标签的显示样式
}

// RuleSchema 完整的规则 schema 定义
type RuleSchema struct {
	DefaultChannelWeight int64                      `json:"defaultChannelWeight"` // 渠道未单独配置时使用的基础权重
	MaxChannelWeight     int64                      `json:"maxChannelWeight"`     // 单个渠道允许的最大基础权重
	Channels             []OptionItem               `json:"channels"`             // 可选择的支付渠道
	Engines              []OptionItem               `json:"engines"`              // 已注册的规则引擎选项
	DefinitionSchema     map[string]any             `json:"definitionSchema"`     // 供编辑器校验规则定义的 JSON Schema
	SchemaVersion        int                        `json:"schemaVersion"`        // 规则定义结构版本，默认 1
	EngineVersion        string                     `json:"engineVersion"`        // 规则引擎版本，默认 v1
	Fields               []FieldDefinition          `json:"fields"`               // 可参与条件判断的字段及输入约束
	Operators            []OperatorDefinition       `json:"operators"`            // 编辑器支持的操作符及适用类型
	Conditions           []ConditionLogicDefinition `json:"conditions"`           // 条件组支持的逻辑连接方式
	RuleStatusOptions    []StatusOption             `json:"ruleStatusOptions"`    // 列表和表单可选的规则状态
}

// RuleContext 路由评估使用的订单数据与账号集合。
type RuleContext struct {
	Data     map[string]any       `json:"data,omitempty"`     // 按字段标识组织的订单事实
	Accounts []RuleAccountContext `json:"accounts,omitempty"` // 可参与评估的收单账号上下文
}

// RuleAccountContext 单个候选账号的评估数据。
type RuleAccountContext struct {
	AccountNo string  `json:"account_no,omitempty"` // 收单账号编号
	DayAmount float64 `json:"day_amount,omitempty"` // 账号当日累计交易金额
}
