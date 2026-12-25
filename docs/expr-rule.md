本方案采用“自实现条件树编译器 + expr 字节码双引擎 + 候选账号动态加权调度器”的三层架构，完整覆盖多层嵌套 AND/OR 条件匹配以及“自动分配、指定账号、指定权重池、动态成功率/风险调权”四种 THEN 执行动作。

一、 总体架构与业务闭环

针对支付路由场景，将单次路由请求拆分为 规则匹配（Rule Engine） 和 账号调度（Account Dispatcher） 两个阶段：
1. 配置编译层（管理面）：
   • WHEN（条件区）：自研 AST 树形转换器将前端多层嵌套 AND/OR JSON 递归翻译为防注入的 expr 布尔表达式，预编译为 CondProgram。
   • THEN（动作区）：支持四种账号选择模式。若开启“动态调权”（基于成功率与风险分计算权重），额外将调权公式预编译为 WeightProgram。
2. 内存无锁快照（运行面）：
   • 规则按 Priority 降序排列，通过 atomic.Value 托管内存快照，支持秒级热更新与零锁并发读取。
3. 两阶段路由执行：
   • 阶段一（规则命中）：遍历规则执行 CondProgram，按“首条命中”原则锁定唯一 RoutingRule。
   • 阶段二（账号调度）：根据命中规则的 ActionConfig，对候选收单账号池进行过滤、静态权重提取或动态公式打分，最终通过加权随机算法选出目标收单账号。

二、 核心数据模型设计（Go Struct & JSON 协议）


1. 完整规则与动作协议

go
package paymentrouter

import "https://github.com"

// ConditionNode 上方条件区：多层嵌套 AND/OR 树
type ConditionNode struct {
Logic    string           `json:"logic,omitempty"`    // "AND" | "OR"
Children []*ConditionNode `json:"children,omitempty"` // 嵌套子节点

	Field    string      `json:"field,omitempty"`    // 字段：currency, amount, payment_type, risk_score
	Operator string      `json:"operator,omitempty"` // 操作符：eq, neq, gt, gte, lt, lte, in
	Value    interface{} `json:"value,omitempty"`    // 归一化值（金额为分，比率为基点）
}

// AccountWeightItem 静态权重池配置项
type AccountWeightItem struct {
AccountID string `json:"account_id"`
Weight    int64  `json:"weight"` // 静态权重，如 80
}

// ActionConfig 下方执行动作区 (THEN)
type ActionConfig struct {
// 动作模式：
// 1. "AUTO_ASSIGN"     - 自动分配（按系统默认算法/动态权重筛选可用账号）
// 2. "SPECIFY_ACCOUNT" - 指定账号（直接返回指定账号列表，多账号时均分或按序降级）
// 3. "WEIGHT_POOL"     - 指定权重池（按配置的静态权重池进行加权随机）
Mode string `json:"mode"`

	// 模式 2 参数：指定收单账号 ID 列表
	AccountIDs []string `json:"account_ids,omitempty"`

	// 模式 3 参数：指定静态权重池
	WeightPool []AccountWeightItem `json:"weight_pool,omitempty"`

	// 增强开关（可与 AUTO_ASSIGN 或 WEIGHT_POOL 组合使用）：
	// 是否启用基于成功率与风险的动态权重调整
	EnableDynamicWeight bool   `json:"enable_dynamic_weight"`
	DynamicWeightExpr   string `json:"dynamic_weight_expr,omitempty"` // 例如: "clamp(base_weight + success_rate/100 - risk_score/2, 1, 100)"
}

// RoutingRule 完整支付路由规则
type RoutingRule struct {
ID            int64          `json:"id"`
Attribute     string         `json:"attribute"`      // 规则属性（如：指定支付方式）
Priority      int            `json:"priority"`       // 优先级（降序）
ConditionTree *ConditionNode `json:"condition_tree"` // 原始条件树
Action        ActionConfig   `json:"action"`         // 执行动作
Status        int            `json:"status"`         // 1:启用 0:停用

	// 编译期生成的运行时字节码
	CondExpr      string      `json:"expr_code"`
	CondProgram   *vm.Program `json:"-"`
	WeightProgram *vm.Program `json:"-"`
}
请谨慎使用此类代码。

2. 交易上下文与候选账号模型

go
// TxContext 交易请求上下文（用于评估 WHEN 条件）
type TxContext struct {
Currency    string `expr:"currency"`     // 支付币种，如 "CNY"
Amount      int64  `expr:"amount"`       // 订单金额（分）
PaymentType string `expr:"payment_type"` // 支付方式，如 "ALIPAY"
RiskScore   int64  `expr:"risk_score"`   // 交易风险分（0~100）
MerchantID  string `expr:"merchant_id"`  // 商户号
}

// CandidateAccount 候选收单账号实时画像（用于 THEN 阶段动态调权）
type CandidateAccount struct {
AccountID   string `expr:"account_id"`
BaseWeight  int64  `expr:"base_weight"`  // 账号默认基础权重（如 50）
SuccessRate int64  `expr:"success_rate"` // 账号近1小时成功率（基点，95% = 9500）
RiskScore   int64  `expr:"risk_score"`   // 综合风险分（交易风险 + 账号风控分）
RemainQuota int64  `expr:"remain_quota"` // 账号剩余可用额度（分）
}
请谨慎使用此类代码。

三、 核心引擎实现：双编译 + 四模式调度器


1. 规则编译器（管理面保存 & 节点热加载）

go
package paymentrouter

import (
"fmt"
"reflect"
"sort"

	"https://github.com"
)

// CompileRule 编译单条规则的 WHEN 条件与 THEN 动态权重公式
func CompileRule(r *RoutingRule) error {
// 1. 自实现树转 expr 字符串（复用前文防注入 BuildExpr 函数）
condCode, err := BuildExpr(r.ConditionTree)
if err != nil {
return fmt.Errorf("build cond expr error: %w", err)
}
r.CondExpr = condCode

	// 2. 编译 WHEN 条件（强制返回 bool）
	cPgm, err := expr.Compile(condCode, expr.Env(TxContext{}), expr.AsBool())
	if err != nil {
		return fmt.Errorf("compile cond error: %w", err)
	}
	r.CondProgram = cPgm

	// 3. 若开启动态调权，编译 THEN 权重公式（强制返回 int64）
	if r.Action.EnableDynamicWeight {
		if r.Action.DynamicWeightExpr == "" {
			return fmt.Errorf("dynamic weight enabled but formula is empty")
		}
		wOpts := []expr.Option{
			expr.Env(CandidateAccount{}),
			expr.AsKind(reflect.Int64),
			// 注入安全区间函数 clamp(val, min, max)，防止算出负数或 0 导致调度异常
			expr.Function("clamp", func(params ...any) (any, error) {
				v, minV, maxV := params[0].(int64), params[1].(int64), params[2].(int64)
				if v < minV {
					return minV, nil
				}
				if v > maxV {
					return maxV, nil
				}
				return v, nil
			}, new(func(int64, int64, int64) int64)),
		}
		wPgm, err := expr.Compile(r.Action.DynamicWeightExpr, wOpts...)
		if err != nil {
			return fmt.Errorf("compile dynamic weight formula error: %w", err)
		}
		r.WeightProgram = wPgm
	}
	return nil
}
请谨慎使用此类代码。

2. 账号调度器（支持 4 种 THEN 执行动作）

go
package paymentrouter

import (
"fmt"
"math/rand"

	"https://github.com"
)

// DispatchResult 最终路由调度结果
type DispatchResult struct {
MatchedRuleID   int64
SelectedAccount string
FinalWeight     int64
DispatchMode    string
}

// ExecuteRoute 执行完整路由：先匹配规则，再按动作模式选择账号
func ExecuteRoute(rules []*RoutingRule, tx TxContext, availableAccounts []*CandidateAccount) (*DispatchResult, error) {
// 第一阶段：按优先级从高到低匹配首条规则
var hitRule *RoutingRule
for _, r := range rules {
out, err := expr.Run(r.CondProgram, tx)
if err == nil {
if matched, ok := out.(bool); ok && matched {
hitRule = r
break
}
}
}

	// 未命中任何规则时，走系统默认兜底自动分配
	if hitRule == nil {
		return dispatchAutoAssign(0, ActionConfig{Mode: "AUTO_ASSIGN"}, nil, availableAccounts)
	}

	// 第二阶段：根据命中规则的 THEN 动作执行账号选择
	switch hitRule.Action.Mode {
	case "SPECIFY_ACCOUNT":
		return dispatchSpecifyAccount(hitRule.ID, hitRule.Action, availableAccounts)

	case "WEIGHT_POOL":
		return dispatchWeightPool(hitRule, availableAccounts)

	case "AUTO_ASSIGN":
		return dispatchAutoAssign(hitRule.ID, hitRule.Action, hitRule.WeightProgram, availableAccounts)

	default:
		return nil, fmt.Errorf("unknown action mode: %s", hitRule.Action.Mode)
	}
}

// 模式 1：指定账号（从指定账号列表中挑选首个可用且额度充足的账号）
func dispatchSpecifyAccount(ruleID int64, action ActionConfig, pool []*CandidateAccount) (*DispatchResult, error) {
accountMap := make(map[string]*CandidateAccount, len(pool))
for _, acc := range pool {
accountMap[acc.AccountID] = acc
}
for _, targetID := range action.AccountIDs {
if acc, exists := accountMap[targetID]; exists && acc.RemainQuota > 0 {
return &DispatchResult{
MatchedRuleID:   ruleID,
SelectedAccount: acc.AccountID,
FinalWeight:     100,
DispatchMode:    "SPECIFY_ACCOUNT",
}, nil
}
}
return nil, fmt.Errorf("specified accounts unavailable")
}

// 模式 2：指定权重池（支持静态权重，或叠加成功率/风险动态调权）
func dispatchWeightPool(rule *RoutingRule, pool []*CandidateAccount) (*DispatchResult, error) {
accountMap := make(map[string]*CandidateAccount, len(pool))
for _, acc := range pool {
accountMap[acc.AccountID] = acc
}

	var weightedCandidates []CandidateAccount
	for _, item := range rule.Action.WeightPool {
		acc, exists := accountMap[item.AccountID]
		if !exists || acc.RemainQuota <= 0 {
			continue
		}
		// 复制一份账号指标，将配置池中的权重设为 BaseWeight
		cand := *acc
		cand.BaseWeight = item.Weight

		// 如果开启了动态调权，用 expr 公式重新计算最终权重
		if rule.Action.EnableDynamicWeight && rule.WeightProgram != nil {
			wOut, err := expr.Run(rule.WeightProgram, cand)
			if err == nil {
				cand.BaseWeight = wOut.(int64)
			}
		}
		weightedCandidates = append(weightedCandidates, cand)
	}

	return weightedRandomSelect(rule.ID, "WEIGHT_POOL", weightedCandidates)
}

// 模式 3：自动分配（对所有可用账号按默认评分或动态公式计算权重后抽签）
func dispatchAutoAssign(ruleID int64, action ActionConfig, weightPgm interface{}, pool []*CandidateAccount) (*DispatchResult, error) {
var candidates []CandidateAccount
for _, acc := range pool {
if acc.RemainQuota <= 0 {
continue
}
cand := *acc
if action.EnableDynamicWeight && weightPgm != nil {
// 使用规则配置的动态公式计算权重
wOut, err := expr.Run(weightPgm.(*vm.Program), cand)
if err == nil {
cand.BaseWeight = wOut.(int64)
}
} else {
// 默认内置评分：成功率基点/100 - 风险分
defaultW := cand.SuccessRate/100 - cand.RiskScore
if defaultW < 1 {
defaultW = 1
}
cand.BaseWeight = defaultW
}
candidates = append(candidates, cand)
}
return weightedRandomSelect(ruleID, "AUTO_ASSIGN", candidates)
}

// 加权随机核心算法
func weightedRandomSelect(ruleID int64, mode string, candidates []CandidateAccount) (*DispatchResult, error) {
if len(candidates) == 0 {
return nil, fmt.Errorf("no available candidate accounts")
}
var totalWeight int64
for _, c := range candidates {
if c.BaseWeight > 0 {
totalWeight += c.BaseWeight
}
}
if totalWeight <= 0 {
// 所有权重均 <= 0 时退化为等概率随机
picked := candidates[rand.Intn(len(candidates))]
return &DispatchResult{MatchedRuleID: ruleID, SelectedAccount: picked.AccountID, FinalWeight: 1, DispatchMode: mode}, nil
}

	target := rand.Int63n(totalWeight)
	var current int64
	for _, c := range candidates {
		if c.BaseWeight <= 0 {
			continue
		}
		current += c.BaseWeight
		if target < current {
			return &DispatchResult{
				MatchedRuleID:   ruleID,
				SelectedAccount: c.AccountID,
				FinalWeight:     c.BaseWeight,
				DispatchMode:    mode,
			}, nil
		}
	}
	return nil, fmt.Errorf("weighted selection failed")
}
请谨慎使用此类代码。

四、 四种场景配置示例（前后端交互 JSON）


业务配置需求	ActionConfig JSON 示例	执行逻辑说明
1. 指定单个/主备账号	{"mode": "SPECIFY_ACCOUNT", "account_ids": ["ACC_01", "ACC_02"]}	优先选 ACC_01；若 ACC_01 额度不足或通道熔断，自动顺延降级至 ACC_02。
2. 静态权重池	{"mode": "WEIGHT_POOL", "weight_pool": [{"account_id":"ACC_01","weight":70}, {"account_id":"ACC_02","weight":30}], "enable_dynamic_weight": false}	严格按 70% : 30% 的固定比例在指定账号池内分配流量。
3. 权重池 + 动态调权	{"mode": "WEIGHT_POOL", "weight_pool": [...], "enable_dynamic_weight": true, "dynamic_weight_expr": "clamp(base_weight + (success_rate - 9000)/100 - risk_score/2, 5, 100)"}	以运营配置的 base_weight 为基准，通道成功率高于 90% 自动加权，风险分高则自动减权。
4. 全自动智能分配	{"mode": "AUTO_ASSIGN", "enable_dynamic_weight": true, "dynamic_weight_expr": "clamp(success_rate/100 - risk_score, 1, 100)"}	扫描当前币种/支付方式下所有可用账号，实时按成功率与风险分算分后加权调度。

四、 四种场景配置示例（前后端交互 JSON）导出到 Google 表格中

五、 生产环境关键工程规范

1. 实时指标缓存与批量注入：
   • 候选账号的 SuccessRate（近 1 小时成功率基点）和 RemainQuota（剩余日限额）由异步统计服务每 5~10 秒写入 Redis Hash 或本地内存缓存。
   • 单次支付请求进入路由引擎前，一次性批量拉取当前支付方式下的可用账号列表（通常 3~15 个账号），组装成 []*CandidateAccount 传入 ExecuteRoute，避免在 expr 表达式内部逐个发起网络 I/O。
2. 全链路审计日志（可观测性）：
   • 每次路由调度完成后，异步记录一条决策快照（包含：order_id、matched_rule_id、cond_expr、各候选账号计算出的 FinalWeight 以及最终选中的 SelectedAccount），方便运营与研发排查“某笔订单为什么没走 A 账号而走了 B 账号”。
3. 前端交互防呆校验：
   • 当用户在界面勾选“启用动态调权”时，前端提供预设公式模板（如“成功率优先型”、“风控保守型”）并调用后端 /api/rules/validate 接口进行 expr.Compile 预检，防止语法错误提交入库。
   如果你想继续完善工程细节，可以告诉我：
   • 是否需要支持「账号熔断与降级兜底」（例如当指定账号池全部不可用时，是直接报错还是自动回退到全自动分配池）
   • 具体的数据库表结构与 MySQL + Redis 热更新监听器代码
   我可以为你补充对应的容灾降级策略或完整的项目目录脚手架。
