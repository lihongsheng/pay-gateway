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
3. 动作和排序配置放在 `rule_attribute_value` 中。编辑接口使用同级的 `actions` 和 `ranking`。未命中时按默认公式给所有合格账号排序。命中后限定支付方式或渠道，过滤后为空则返回错误，不能退回已排除的账号。
4. 候选按评分降序排列，同分保留原顺序。支付选择首个符合约束的账号，已绑定账号仍需符合限制。收银台按每种支付方式最佳账号的评分排序。渠道调用结果不确定时，保留现有占单和幂等保护，不自动跨渠道重发。

编辑接口中的排序配置示例

~~~json
{
  "ranking": {
    "payment_methods": ["Wechat"],
    "channel_mode": "SPECIFY_CHANNEL",
    "channels": ["Wechat", "Fuiou"],
    "base_weights": {"Fuiou": 20},
    "enable_dynamic_score": true,
    "score_expr": "clamp(base_weight + success_rate / 100, 0, 120)"
  }
}
~~~

- `AUTO` 使用所有合格渠道。`SPECIFY_CHANNEL` 至少指定一个渠道。基础权重按渠道配置，范围 0 到 10000，默认 0。
- 默认公式为 `base_weight + success_rate / 100`。`total_requests`、`success_requests` 来自当日账号统计。新账号无历史数据时仅评分使用 9500 基点，成功率条件仍为未知。
- 自定义公式仅开放上述四个指标、数字、括号、四则运算和 `clamp`，最多 512 字节、128 个语法节点。公式预编译，非法表达式不能保存，执行失败或非有限结果会阻止选路。当前没有风险分、延迟或费率数据源。
- 路由缓存按完整规则内容区分。风控缓存按策略编号、版本和完整定义区分。风控评估所有启用策略，拒绝优先于复核，无法确定时停止下单。详见[风控插件](risk.md)。

## 旧规则和验证

存量 Grule v1 的读取兼容仅在持久化层处理。路由和风控保留结构化条件与动作，按 Expr v1 重新编译，忽略旧引擎 DSL。读取不会写库，下次编辑保存时写入新格式。未知版本、无效条件和新提交的旧引擎标识均拒绝执行。`legacy` 历史路由仍需平台选择引擎并保存后才参与选路。

[路由示例](routing.example.json)和[风控示例](risk.example.json)可用于共享引擎编译验证。在 `server` 目录执行

~~~sh
go test -buildvcs=false ./plugin/risk/... ./shared/rules ./plugin/payment/... ./plugin/routing/...
go test -buildvcs=false ../docs/rule-engine/ports.go ../docs/rule-engine/ports_test.go
~~~
