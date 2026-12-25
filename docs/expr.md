本方案采用“统一规则匹配 + 多维度策略路由 + 可插拔动态权重打分引擎（expr 字节码）”的四层架构，在同一个引擎内同时支撑交易单笔最优路由（选最高权重通道）与收银台支付方式列表动态排序。

一、 场景与核心需求分析


1. 业务场景拆解

当前支付系统面临以下两类核心路由与展示诉求：
• 场景 A：收银台渲染（前置排序）
• 用户进入收银台时，需要过滤当前国家/币种/设备支持的支付方式（Apple Pay / Google Pay / Card），并按最优体验与成功率进行列表排序展示。
• 场景 B：支付下单路由（核心决策）
• 用户选定支付方式发起支付后，系统根据规则确定目标支付方式、指定支付渠道（Adyen / 空中云汇 Airwallex / Stripe）或自动分配，并对候选渠道执行动态打分，按权重降序排列并选出最高分渠道发起收单（次高分作为容灾降级备选）。

2. 核心设计目标

• 条件与动作解耦：WHEN 继续沿用多层嵌套 AND/OR 树；THEN 支持灵活组合“指定支付方式”、“指定渠道/权重池”或“全自动智能分配”。
• 打分公式可扩展：不仅支持当前的“成功率 + 风险分”动态调权，未来新增“通道费率成本”、“通道响应耗时”、“剩余额度健康度”等因子时，无需修改 Go 核心代码，只需注册指标字段即可通过 expr 公式动态扩展。
• 一鱼两吃（路由 + 排序复用）：通过统一的“候选实体打分排序管线”，收银台调用时输出完整有序列表，支付路由调用时取有序列表 Top 1（及降级序列）。

二、 总体架构设计

将整个系统划分为四个核心层级，保证配置灵活度与万级 QPS 下的微秒级响应：
1. 规则编译层（管理面）：
   • 自实现 AST 转换器将 WHEN 条件树转为防注入 expr 字符串并编译为 CondProgram。
   • 针对 THEN 动作，支持绑定可插拔的打分公式（ScoreExpr），预编译为 ScoreProgram。
2. 指标特征聚合层（数据面）：
   • 异步统计服务将各支付方式及渠道（Adyen / Airwallex / Stripe）的实时指标（近 1 小时成功率、费率基点、风控分、平均延迟、可用状态）写入本地缓存 / Redis。
3. 规则匹配与打分管线（执行面）：
   • Step 1（规则命中）：按优先级匹配首条命中的 RoutingRule，获取其 ThenAction。
   • Step 2（候选集过滤）：根据 ThenAction 中的目标支付方式（如 apple_pay）和限定渠道（如 ["adyen", "stripe"]）过滤出合法候选实体。
   • Step 3（动态算分与排序）：利用预编译的 ScoreProgram 对每个候选实体计算综合得分，按权重从高到低排序。
4. 业务适配输出层（接口面）：
   • 收银台接口：按 PaymentMethod 维度聚合最高分并输出有序支付方式列表。
   • 支付路由接口：按 Channel 维度输出排序后的渠道队列（首选最高分渠道，失败自动顺延第二名）。

三、 详细技术设计（数据模型与核心代码）


1. 领域模型与 THEN 动作协议

go
package paymentrouter

import "https://github.com"

// ConditionNode 上方条件区：多层嵌套 AND/OR
type ConditionNode struct {
Logic    string           `json:"logic,omitempty"`    // "AND" | "OR"
Children []*ConditionNode `json:"children,omitempty"`
Field    string           `json:"field,omitempty"`    // currency, amount, country, device_os, risk_score
Operator string           `json:"operator,omitempty"` // eq, neq, gt, lt, in
Value    interface{}      `json:"value,omitempty"`
}

// ThenAction 下方执行动作区（支持多维度限定 + 动态公式调权）
type ThenAction struct {
// 1. 支付方式限定（为空表示不限制，支持多选，如 ["applepay", "googlepay", "card"]）
PaymentMethods []string `json:"payment_methods,omitempty"`

	// 2. 渠道限定模式：
	// - "AUTO"            : 自动分配（从当前支持该支付方式的所有可用渠道中选）
	// - "SPECIFY_CHANNEL" : 指定渠道列表（如 ["adyen", "airwallex", "stripe"]）
	ChannelMode string   `json:"channel_mode"`
	Channels    []string `json:"channels,omitempty"`

	// 3. 静态基准权重配置（可选，给特定渠道加基础偏置分，如 {"adyen": 20, "stripe": 10}）
	BaseWeights map[string]int64 `json:"base_weights,omitempty"`

	// 4. 动态权重计算配置（可扩展公式）
	EnableDynamicScore bool   `json:"enable_dynamic_score"`
	ScoreExpr          string `json:"score_expr,omitempty"`
	// 示例公式: "clamp(base_weight + success_rate/100 - risk_score/2 - fee_bps/10, 1, 1000)"
}

// RoutingRule 完整路由规则
type RoutingRule struct {
ID            int64          `json:"id"`
Scene         string         `json:"scene"`          // "CHECKOUT_DISPLAY"(收银台排序) | "PAYMENT_ROUTE"(支付路由)
Priority      int            `json:"priority"`       // 优先级（降序）
ConditionTree *ConditionNode `json:"condition_tree"`
Action        ThenAction     `json:"action"`
Status        int            `json:"status"`

	CondExpr     string      `json:"cond_expr"`
	CondProgram  *vm.Program `json:"-"`
	ScoreProgram *vm.Program `json:"-"`
}
请谨慎使用此类代码。

2. 可扩展的打分上下文（为未来因子预留扩展位）

通过给结构体字段打上 expr 标签，未来每新增一个业务指标（如通道费率 FeeBps、响应耗时 LatencyMs），只需在此结构体追加字段即可在配置后台直接使用：
go
// RouteCandidate 候选路由实体（代表某个“支付方式 + 支付渠道”组合的实时画像）
type RouteCandidate struct {
PaymentMethod string `expr:"payment_method"` // applepay | googlepay | card
ChannelCode   string `expr:"channel_code"`   // adyen | airwallex | stripe
BaseWeight    int64  `expr:"base_weight"`    // 规则配置的静态基础权重

	// 实时动态因子（可随业务演进不断扩充）
	SuccessRate int64 `expr:"success_rate"` // 近1小时成功率（基点，96% = 9600）
	RiskScore   int64 `expr:"risk_score"`   // 综合风险评分（0~100）
	FeeBps      int64 `expr:"fee_bps"`      // 通道费率成本（基点，如 250 = 2.5%）
	LatencyMs   int64 `expr:"latency_ms"`   // 近10分钟平均响应耗时（毫秒）
	IsHealthy   bool  `expr:"is_healthy"`   // 通道熔断健康状态
}
请谨慎使用此类代码。

3. 核心引擎实现：匹配、过滤、动态打分与降序排序

go
package paymentrouter

import (
"fmt"
"reflect"
"sort"

	"https://github.com"
	"https://github.com"
)

// TxContext 交易/收银台请求上下文
type TxContext struct {
Country   string `expr:"country"`    // 国家，如 "US", "JP", "CN"
Currency  string `expr:"currency"`   // 币种，如 "USD", "JPY", "CNY"
Amount    int64  `expr:"amount"`     // 金额（分）
DeviceOS  string `expr:"device_os"`  // 设备系统: "ios" | "android" | "web"
RiskScore int64  `expr:"risk_score"` // 用户/订单风险分
}

// ScoredCandidate 经过规则过滤与动态计算后的候选结果
type ScoredCandidate struct {
PaymentMethod string
ChannelCode   string
FinalScore    int64
}

// CompileRule 编译条件与动态打分公式
func CompileRule(r *RoutingRule) error {
// 1. 编译 WHEN 条件树（使用前文防注入 BuildExpr）
condCode, err := BuildExpr(r.ConditionTree)
if err != nil {
return err
}
r.CondExpr = condCode
cPgm, err := expr.Compile(condCode, expr.Env(TxContext{}), expr.AsBool())
if err != nil {
return fmt.Errorf("compile cond failed: %w", err)
}
r.CondProgram = cPgm

	// 2. 编译 THEN 动态权重公式
	if r.Action.EnableDynamicScore && r.Action.ScoreExpr != "" {
		opts := []expr.Option{
			expr.Env(RouteCandidate{}),
			expr.AsKind(reflect.Int64),
			// 注册常用数学辅助函数，方便公式扩展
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
		sPgm, err := expr.Compile(r.Action.ScoreExpr, opts...)
		if err != nil {
			return fmt.Errorf("compile score expr failed: %w", err)
		}
		r.ScoreProgram = sPgm
	}
	return nil
}

// EvaluateAndRank 核心执行管线：匹配规则 -> 过滤候选集 -> 动态算分 -> 降序排列
func EvaluateAndRank(rules []*RoutingRule, tx TxContext, allCandidates []RouteCandidate) ([]ScoredCandidate, int64, error) {
// Step 1: 匹配优先级最高的首条规则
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

	// 若未命中任何规则，构造默认全自动兜底动作
	action := ThenAction{ChannelMode: "AUTO"}
	var matchedRuleID int64
	var scorePgm *vm.Program
	if hitRule != nil {
		action = hitRule.Action
		matchedRuleID = hitRule.ID
		scorePgm = hitRule.ScoreProgram
	}

	// Step 2: 根据 THEN 规则过滤合法的支付方式与支付渠道
	allowedMethods := toSet(action.PaymentMethods)
	allowedChannels := toSet(action.Channels)

	var results []ScoredCandidate
	for _, cand := range allCandidates {
		if !cand.IsHealthy {
			continue // 跳过熔断中的不可用渠道
		}
		// 过滤支付方式（applepay / googlepay / card）
		if len(allowedMethods) > 0 && !allowedMethods[cand.PaymentMethod] {
			continue
		}
		// 过滤指定支付渠道（adyen / airwallex / stripe）
		if action.ChannelMode == "SPECIFY_CHANNEL" && len(allowedChannels) > 0 && !allowedChannels[cand.ChannelCode] {
			continue
		}

		// 注入规则配置的静态基准权重
		if bw, ok := action.BaseWeights[cand.ChannelCode]; ok {
			cand.BaseWeight = bw
		}

		// Step 3: 动态计算最终权重得分
		var finalScore int64
		if action.EnableDynamicScore && scorePgm != nil {
			sOut, err := expr.Run(scorePgm, cand)
			if err == nil {
				finalScore = sOut.(int64)
			}
		} else {
			// 默认内置公式：基础权重 + 成功率(百分制) - 风险分
			finalScore = cand.BaseWeight + (cand.SuccessRate / 100) - cand.RiskScore
		}

		results = append(results, ScoredCandidate{
			PaymentMethod: cand.PaymentMethod,
			ChannelCode:   cand.ChannelCode,
			FinalScore:    finalScore,
		})
	}

	// Step 4: 按权重得分从高到低排序
	sort.Slice(results, func(i, j int) bool {
		return results[i].FinalScore > results[j].FinalScore
	})

	return results, matchedRuleID, nil
}

func toSet(items []string) map[string]bool {
if len(items) == 0 {
return nil
}
m := make(map[string]bool, len(items))
for _, item := range items {
m[item] = true
}
return m
}
请谨慎使用此类代码。

四、 两大业务场景调用方式对比

通过复用上述 EvaluateAndRank 管线，上游两个业务场景的接入极其简洁：

1. 场景 A：收银台支付方式列表排序（GetCheckoutPaymentMethods）

• 规则配置示例：WHEN device_os == "ios" && currency == "USD" -> THEN payment_methods: ["applepay", "card"], enable_dynamic_score: true, score_expr: "base_weight + success_rate/100 - fee_bps/10"。
• 聚合排序逻辑：调用 EvaluateAndRank 后，按 PaymentMethod 分组取每个支付方式下最高分渠道的得分作为该支付方式的展示分，输出给前端：go
// 伪代码：提取有序支付方式列表（去重并保持最高分顺序）
// 结果示例: ["applepay" (98分), "card" (89分), "googlepay" (被ios设备过滤)]
请谨慎使用此类代码。

2. 场景 B：支付下单选择最高权重渠道（RoutePaymentOrder）

• 规则配置示例：WHEN payment_method == "card" && amount > 10000 -> THEN channel_mode: "SPECIFY_CHANNEL", channels: ["adyen", "stripe", "airwallex"], score_expr: "clamp(base_weight + success_rate/100 - risk_score/2, 1, 100)"。
• 路由选择逻辑：调用 EvaluateAndRank 直接得到按权重降序排列的渠道队列：
• ranked[0]（如 adyen, 92分）：作为主路由通道发起收单。
• ranked[1]（如 stripe, 85分）：若主通道发生网络超时或技术性失败，无缝降级切换至第二高分渠道，提升整体支付成功率。

五、 扩展性与生产落地保障

1. 打分因子平滑扩展机制：
   • 在后台管理系统中维护一张“因子元数据字典表”（记录因子编码如 fee_bps、中文名称“通道费率基点”、数据类型及说明）。
   • 研发在 RouteCandidate 结构体新增字段后，运营即可在公式编辑器中直接引用新因子（如结合通道日限额使用率调整权重），无需改动任何路由匹配与排序主流程。
2. 防止低分饥饿与新渠道冷启动：
   • 新接入渠道（如刚上线的 airwallex）初期没有历史成功率数据时，指标聚合层应赋予默认保护成功率（如 9500 基点）或配置较高的 BaseWeight 探索权重，避免因冷启动指标为 0 导致永远排在末尾无法获得流量。
3. 决策快照与全链路追踪：
   • 每次调用 EvaluateAndRank 时，将命中的 matchedRuleID 以及所有候选渠道的 FinalScore 明细异步写入日志/ClickHouse，支持在运维后台直观回放任意一笔订单的排位打分过程。
   如果你想继续完善工程细节，可以告诉我：
   • 收银台排序时是否需要结合用户历史偏好（例如用户上次用过 Google Pay 支付成功，本次自动加 20 权重置顶）
   • 支付渠道故障时的自动熔断降权策略（例如连续失败 5 次自动将 IsHealthy 置为 false 或临时扣减 50 权重）
   我可以为你补充对应的用户偏好特征注入或基于滑动窗口的渠道熔断降权实现。
