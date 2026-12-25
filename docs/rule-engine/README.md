# 路由与风控规则引擎

[共享引擎](../../server/shared/rules) 提供 `builtin/v1` 和 `expr/v1`。两个插件共用 [JSON Schema](../../server/shared/rules/rule.schema.json)、输入类型、参数绑定、比较函数和执行状态。设计参考 [Expr 路由方案](../expr.md)。

| 职责 | 代码位置 |
| --- | --- |
| 条件树校验、三值逻辑、Expr 编译、受限数值公式 | `server/shared/rules` |
| 路由保存与加载、订单和账号输入、指定账号、候选过滤与排序 | `server/plugin/routing/application` |
| 支付方式与账号可用性、硬限制、最终选路、收银台展示顺序 | `server/plugin/payment` |
| 风控输入、失败数查询、拒绝与复核决策、复核记录 | `server/plugin/risk/application` |

## 条件和返回值

插件为每次执行构造 `rules.InputCtx`。字符串、整数分别用 `String`、`Int` 写入。缺失值不写入，零值可以作为已知整数传递。引擎按规则的 `id` 或 `fn` 获取当前输入。`in` 和 `not_in` 支持 1 至 64 个互不重复的同类型值。金额使用币种最小单位，成功率使用基点。

~~~json
{"id":"order_amount_minor","operator":"in","value":[100,500,1000]}
~~~

`Program.Evaluate` 返回 `hit`、`miss`、`unknown` 或 `failed`，附带规则号、版本、缺失字段和耗时。引擎不执行动作。调用方在命中后填充 `Result.Action` 并生成 `Decision`。缺失数据时，两种引擎都用同一套三值逻辑，AND 中明确不匹配、OR 中明确匹配均能确定结果。执行异常和取消请求返回错误。

### 订单条件

| 字段 | 场景 | 可用值 |
| --- | --- | --- |
| `country` 账单国家 | 路由、风控 | ISO 3166-1 两位大写代码，如 CN、US、CA |
| `device` 设备 | 路由、风控 | PC、H5、APP、Wechat、Alipay、WechatLite、AlipayLite |
| `payment_method` 支付方式 | 仅路由 | Wechat、Alipay |

以上条件支持 `equal`、`not_equal`、`in`、`not_in`。普通支付从 `order.country`、`scene_info.device` 和 `payment_method` 读取。支付接口仍按 SDK 使用数字 1（支付宝）和 2（微信），规则使用枚举名称。收银台沿用签名创建的订单国家，按支付钱包确定设备。聚合授权预选和支付提交均可传顶层 `country` 和 `device`，调用方应保持一致。不要根据 IP 或币种推算国家。缺失值返回 `unknown`。风控复核绑定当时的国家和设备，变更后不能复用原复核结果。

## 路由保存和执行

1. `pay_routing_rule.rule_json` 保存编辑器条件树，`rule_dsl` 保存内置引擎的规范化 JSON 或 Expr 参数化表达式。保存和切换引擎时由服务端生成 DSL。加载时检查 DSL 与条件树一致。输入和常量单独传入，页面不能提交任意条件脚本。
2. 支付插件先按商户、应用、启用状态、产品、额度及排除名单筛选。路由按优先级降序、规则号升序处理启用规则，逐账号匹配，使用首条命中规则。指定账号必须可用。支付提交时关键条件不确定会阻止选路。
3. 保存接口只接收一个 `then` 对象，写入 `pay_routing_rule.then_action`。命中后没有可用账号则停止选路，不能放宽范围或改用下一条规则。没有规则命中时按默认公式排序。
4. 选择账号发生在渠道调用之前。授权阶段已绑定的账号仍须通过全部检查，支付时不再抽签。渠道调用结果不确定时沿用占单与幂等保护，不自动跨渠道重发。

### THEN 执行模式

结合 [Expr 排序方案](../expr.md) 和 [账号调度方案](../expr-rule.md)，`mode` 确定允许的候选范围，`dispatch` 决定如何从范围内选取账号。基础信息区没有第二个模式开关。

| 执行模式 | `then.mode` | 必填参数 | 命中后行为 |
| --- | --- | --- | --- |
| 默认分配 | `AUTO_ASSIGN` | 无 | 所有合格账号参与调度 |
| 指定收单账号 | `SPECIFY_ACCOUNT` | `accounts` | 按选择顺序取首个可用账号，不参与渠道调权 |
| 指定支付方式 | `SPECIFY_METHOD` | `payment_methods` | 只允许列表中的支付方式 |
| 指定支付渠道 | `SPECIFY_CHANNEL` | `channels` | 只允许列表中的渠道 |
| 指定支付方式和渠道 | `SPECIFY_METHOD_CHANNEL` | `payment_methods`、`channels` | 同一列表内任选其一，两个列表之间取交集 |

显式的 `{"mode":"AUTO_ASSIGN"}` 表示按默认策略执行，会阻止后续低优先级规则继续匹配。缺少模式、指定项为空或提交模式外字段时拒绝保存。开发库中没有 `mode` 的旧动作需要重新配置。

指定账号时，支付插件通过 `contract.Accounts` 返回当前商户、应用下 `payment_account` 表的启用账号。路由插件排除已被其他规则绑定的账号，编辑时保留本规则的选择。保存、启用时都检查账号范围。运行时仍检查支付产品、可用性、额度和排除名单。

~~~json
{"then":{"mode":"SPECIFY_ACCOUNT","accounts":["A001","A002"]}}
~~~

### 评分与加权随机

- `TOP_SCORE` 是默认调度策略。按评分降序排列，分数相同时保留原顺序。收银台展示只读取各钱包可用账号的评分，不执行随机抽取。
- `WEIGHTED_RANDOM` 每个可用渠道只参与一次抽取，抽中后使用该渠道评分最高的账号。关闭自定义评分时按基础权重抽取。开启时取各渠道最高账号评分作为权重，限制在 0 至 10000。全部非正时，各可用渠道等概率分配。
- 渠道基础权重为 1 至 10000 的整数，未设置时统一使用 **50**。前端从 `schema.defaultChannelWeight` 获取默认值，`base_weights` 仅需保存覆盖值。指定渠道时只能调整所选渠道。
- 以下示例中，当两个渠道均可用，且都支持当前支付产品时，微信直连与富友的抽取概率分别为 70% 和 30%。单个渠道有多个账号也不会重复计权。

~~~json
{
  "then": {
    "mode": "SPECIFY_METHOD_CHANNEL",
    "payment_methods": ["Wechat"],
    "channels": ["Wechat", "Fuiou"],
    "dispatch": "WEIGHTED_RANDOM",
    "base_weights": {"Wechat": 70, "Fuiou": 30}
  }
}
~~~

- 默认公式为 `base_weight + success_rate / 100`。`total_requests`、`success_requests` 来自当日账号统计。新账号无历史数据时仅评分使用 9500 基点，成功率条件仍为未知。
- 自定义公式仅开放上述四个指标、数字、括号、四则运算和 `clamp`，最多 512 字节、128 个语法节点。公式预编译，非法表达式不能保存，执行失败或非有限结果会阻止选路。当前没有风险分、延迟或费率数据源。
- 路由缓存按完整规则内容区分。风控缓存按策略编号、版本和完整定义区分。风控评估所有启用策略，拒绝优先于复核，无法确定时停止下单。详见[风控插件](risk.md)。

## 开发库重建和验证

新库启动时由 GORM 建表。已有开发库先停止后端，确认目标库后执行 [支付路由重建脚本](reset-routing-dev.sql)，再启动后端。脚本会删除路由规则、旧条件表和路由日志，不涉及支付订单、商户、账号或风控。后端启动时不会自动删表，也不转换历史规则。

`pay_routing_rule` 以 `rule_json` 保存 WHEN 条件树，`rule_dsl` 保存目标引擎的可执行条件，`then_action` 保存 THEN 配置。三列必填，条件树内的 AND / OR 决定组合逻辑。`idx_route_active` 按商户、应用、状态、删除时间、优先级降序和规则编号升序支持选路查询。

[路由示例](routing.example.json)和[风控示例](risk.example.json)可用于共享引擎编译验证。在 `server` 目录执行

~~~sh
go test -buildvcs=false ./plugin/risk/... ./shared/rules ./plugin/payment/... ./plugin/routing/...
go test -buildvcs=false ../docs/rule-engine/ports.go ../docs/rule-engine/ports_test.go
~~~
