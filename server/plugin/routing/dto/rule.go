package dto

import "github.com/lihongsheng/pay-gateway/plugin/routing/domain/entity"

// RoutingRuleQueryRequest 路由规则分页查询请求
type RoutingRuleQueryRequest struct {
	RuleName   string `json:"ruleName" form:"ruleName"`     // 按规则名称模糊匹配
	RuleStatus string `json:"ruleStatus" form:"ruleStatus"` // 规则状态，active 启用或 inactive 停用

	MchNo     string `json:"mchNo" form:"mchNo"`         // 商户编号，与应用编号共同限定数据范围
	AppNo     string `json:"appNo" form:"appNo"`         // 商户下的应用编号
	BeginTime string `json:"beginTime" form:"beginTime"` // 创建日期下界，格式为 YYYY-MM-DD
	EndTime   string `json:"endTime" form:"endTime"`     // 创建日期上界，格式为 YYYY-MM-DD，包含当日
	Page      int    `json:"page" form:"page"`           // 页码，从 1 开始
	PageSize  int    `json:"pageSize" form:"pageSize"`   // 每页记录数
	OrderBy   string `json:"orderBy" form:"orderBy"`     // 排序字段，未识别的字段使用默认排序
	OrderDir  string `json:"orderDir" form:"orderDir"`   // 排序方向，asc 升序或 desc 降序
}

// RoutingRuleCreateRequest 新增/编辑路由规则请求
type RoutingRuleCreateRequest struct {
	Then          entity.ThenAction `json:"then"`          // 条件命中后执行的账号筛选与调度动作
	Engine        string            `json:"engine"`        // 规则引擎标识，支持 builtin 和 expr
	EngineVersion string            `json:"engineVersion"` // 规则引擎版本，默认 v1
	SchemaVersion int               `json:"schemaVersion"` // 规则定义结构版本，默认 1

	ID       int64  `json:"id"`                                // 编辑时传规则主键，新增时为 0
	MchNo    string `json:"mchNo"`                             // 商户编号，与应用编号共同限定数据范围
	AppNo    string `json:"appNo"`                             // 商户下的应用编号
	RuleName string `json:"ruleName" binding:"required,min=1"` // 路由规则名称
	RuleDesc string `json:"ruleDesc"`                          // 规则用途说明

	Priority int            `json:"priority"` // 匹配优先级，数值越大越先执行
	Rules    map[string]any `json:"rules"`    // 编辑器提交的 WHEN 条件树
}

// RoutingRuleStatusRequest 切换规则状态请求
type RoutingRuleStatusRequest struct {
	ID         int64  `json:"id" binding:"required,gt=0"`                          // 记录主键
	RuleStatus string `json:"ruleStatus" binding:"required,oneof=active inactive"` // 规则状态，active 启用或 inactive 停用
}

// RoutingRuleSummary 路由规则统计摘要
type RoutingRuleSummary struct {
	Total    int64 `json:"total"`    // 当前商户和应用范围内的未删除规则总数
	Active   int64 `json:"active"`   // 已启用规则数
	Inactive int64 `json:"inactive"` // 未启用规则数
}

// RoutingRuleResponse 路由规则响应（前端展示用）
type RoutingRuleResponse struct {
	Then          entity.ThenAction `json:"then"`          // 条件命中后执行的账号筛选与调度动作
	Engine        string            `json:"engine"`        // 规则引擎标识，支持 builtin 和 expr
	EngineVersion string            `json:"engineVersion"` // 规则引擎版本，默认 v1
	SchemaVersion int               `json:"schemaVersion"` // 规则定义结构版本，默认 1

	ID         int64  `json:"id"`         // 记录主键
	RuleNo     string `json:"ruleNo"`     // 网关生成的路由规则编号
	MchNo      string `json:"mchNo"`      // 商户编号，与应用编号共同限定数据范围
	AppNo      string `json:"appNo"`      // 商户下的应用编号
	RuleName   string `json:"ruleName"`   // 路由规则名称
	RuleDesc   string `json:"ruleDesc"`   // 规则用途说明
	RuleStatus string `json:"ruleStatus"` // 规则状态，active 启用或 inactive 停用

	Priority int            `json:"priority"`        // 匹配优先级，数值越大越先执行
	Rules    map[string]any `json:"rules,omitempty"` // 从已保存的条件 JSON 还原的编辑器条件树

	CreateTime string `json:"createTime"` // 创建时间，格式为 YYYY-MM-DD HH:mm:ss
	UpdateTime string `json:"updateTime"` // 最近更新时间，格式为 YYYY-MM-DD HH:mm:ss
}

// RoutingRulePageResult 路由规则分页结果
type RoutingRulePageResult struct {
	Rows    []RoutingRuleResponse `json:"rows"`    // 当前页的路由规则
	Total   int64                 `json:"total"`   // 符合筛选条件的总记录数
	Summary RoutingRuleSummary    `json:"summary"` // 商户和应用范围内的启停概览
}

// AvailableAccount 可用收单账号
type AvailableAccount struct {
	Channel      string `json:"channel"`      // 支付渠道编码
	AccountNo    string `json:"accountNo"`    // 收单账号编号
	AccountEmail string `json:"accountEmail"` // 收单账号关联邮箱，可为空
	AccountName  string `json:"accountName"`  // 收单账号名称
}
