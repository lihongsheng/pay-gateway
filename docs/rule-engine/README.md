# 路由与风控规则引擎选型及迁移方案

## 当前实现

本次已在 [shared/rules](../../server/shared/rules) 接入 builtin/v1、expr/v1 和 grule/v1。JSON Schema、强类型事实、函数和三值逻辑共用。builtin 直接比较，Expr 编译白名单比较表达式。引擎只处理谓词，动作由 Go 聚合。Grule 使用与 pay_center 一致的 v1.15.0，路由按完整规则编译，风控按运算符复用蓝图，每次执行独立创建知识库实例和上下文。禁止用户直接输入 GRL。Lua 不在可选引擎和 Schema 中。

集合运算符 `in` 和 `not_in` 按规则的 `id` 或 `fn` 取当前值。币种使用字符串数组，金额、近十分钟失败数和成功率基点使用整数数组。数组必须包含 1 至 64 个互不重复的同类型值，成功率范围为 0 至 10000。缺失字段或无法计算的成功率对两种运算均返回 `unknown`。Grule 用原生 JSON 的 `call` 调用 `Fns.In` 或 `Fns.NotIn`，与 builtin、Expr 复用 Go 实现。新增字段时在 Schema、字段读取器和页面元数据中声明类型与范围，比较函数不引用业务字段名。

~~~json
{"id":"order_amount_minor","operator":"in","value":[100,500,1000]}
~~~

### 订单条件

| 字段 | 场景 | 可用值 |
| --- | --- | --- |
| `country` 账单国家 | 路由、风控 | ISO 3166-1 两位大写代码，如 CN、US、CA |
| `device` 设备 | 路由、风控 | PC、H5、APP、Wechat、Alipay、WechatLite、AlipayLite |
| `payment_method` 支付方式 | 仅路由 | Wechat、Alipay |

以上条件支持 `equal`、`not_equal`、`in`、`not_in`。普通支付从 `order.country`、`scene_info.device` 和 `payment_method` 读取。支付接口仍按 SDK 使用数字 1（支付宝）和 2（微信），规则使用枚举名称。收银台沿用签名创建的订单国家，按支付钱包确定设备。聚合授权预选和支付提交均可传顶层 `country` 和 `device`，调用方应保持一致。不要根据 IP 或币种推算国家。缺失值返回 `unknown`。风控复核绑定当时的国家和设备，变更后不能复用原复核结果。

### 路由规则存储和执行

- `pay_routing_rule.rule_json` 保存页面条件树，`rule_dsl` 保存服务端生成的参数化规则。创建、编辑和切换引擎时先校验再同时写入。前端不能提交可执行代码。
- Grule 保存完整 JSON 规则，Expr 保存表达式，builtin 使用规范化条件树。按深度优先顺序为每条条件绑定当前输入和参数，字段值及商户常量不会拼接进代码。下面是 Grule 的一个条件，序号 0 代表首个条件。

~~~json
{"call":["Fns.In",{"call":["Input.Current",0]},{"call":["Input.Args",0]}]}
~~~

- 首次加载按 Schema 校验并比对 DSL，拒绝不一致的内容。编译后的程序按规则完整内容缓存。缺失输入时走共享三值逻辑，保留 AND、OR 的短路语义和缺失字段明细。
- `InputValue.Type` 和 `InputValue.Value` 表示类型和实际值。增加字段时注册 `fields` 读取器。增加运算函数时在 `Functions` 实现接受当前值和参数数组的布尔方法，在 `operators` 中登记函数名、是否接收列表和 Go 实现，同步 Schema、页面操作符及一致性测试。
- 升级时通过插件模型迁移增加 `rule_dsl` 列。旧记录为空时在内存生成，重新保存后写入。日请求数已移出公开输入，仅供内部计算成功率。上线前检查旧策略，直接依赖日请求数的条件需要人工调整，成功率请使用 `account.[].success_bps`。零分母返回 `unknown`。

[返回类型](../../server/shared/rules/types.go) 分为两层。Result 记录每次规则与候选账号的执行结果，Decision 返回整次决策的状态、动作、账号列表以及各次 Result。hit 才带动作，miss 表示明确不匹配，unknown 带缺失字段，failed 同时返回 Go error。DurationNS 的单位为纳秒。账号候选仅在路由场景返回。内部结果不直接返回给公开支付 API。

~~~json
{
  "status": "hit",
  "action": {"type": "require_account", "accountNo": "demo-account"},
  "accounts": ["demo-account"],
  "results": [
    {
      "ruleNo": "R1", "scene": "routing", "engine": "expr",
      "engineVersion": "v1", "schemaVersion": 1, "status": "hit",
      "candidate": "demo-account", "durationNs": 1234,
      "action": {"type": "require_account", "accountNo": "demo-account"}
    }
  ]
}
~~~

上例中的耗时是示意值。风险聚合函数 RiskDecision 支持 deny 优先于 review。未命中及信息不足均不隐式返回 allow。风控插件在下单路径启用，支持 [规则管理与人工复核](risk.md)。

### 上线与验证

1. 先备份路由表。启动迁移给 pay_routing_rule 增加 engine、engine_version、schema_version。存量默认 legacy，即使原状态为激活也不执行。平台先停用旧规则，再编辑、核对字段单位、选引擎、保存并重新启用。商户不能切换引擎。新增规则默认 builtin，保存时未激活。
2. 通过私有 schema 接口获取 runtimeFields、engines 和 definitionSchema。当前可配置币种、账单国家、设备、支付方式、最小货币单位订单金额、账户今日成功率基点。更换引擎后须保存及启用。控制台使用规则属性映射动作，单商户对应 require_account，多商户对应 select_matches。独立示例的 prefer 是返回动作示例，未在控制台开放。
3. 普通支付、聚合支付和收银台在订单幂等判断后、占单前统一选路。聚合跳转无金额时可暂缓判断，实际下单重新校验绑定账号。多渠道普通支付仍要求传入账号。硬限制在所有模式下生效，读取统计失败拒绝选路。仅回收合规候选，禁止空列表兜底。
4. [决策服务](../../server/plugin/routing/application/decision.go) 按商户及应用读取已启用的非 legacy 规则，优先级降序、编号升序，采用第一条命中结果。无匹配保留合规候选，指定账号与结果不符时拒绝。规则数据缺失且无法确定时，正式下单报错。编译缓存按完整规则内容隔离，上限 512 条。
5. 上线前在隔离环境对照三种引擎，检查停用账号、跨商户、金额边界、重复下单和拒绝后未调用渠道。回退单条规则时先停用。不可变发布快照、影子执行和原子回滚属于后续规划。

下文记录改造前调研及后续目标，已落地行为以上述实现为准。

## 决策

第一阶段保留且收紧现有 Go 条件树，标记 builtin/v1。优先打通真实选路、明确缺失值和失败语义。第二阶段用 Expr 做首个可替换适配器，灰度前与 builtin 对照。若必须原样承接 pay_center 规则集，则优先为该批规则单独实现 Grule 兼容适配器。将来风控的阈值、名单、频次和评分先走同一套条件树与 Go 聚合器，需要规则之间反复推导时再引入 Grule。暂不在支付进程开放脚本编辑。

| 引擎 | 适合场景 | 成本及约束 | 本项目定位 |
| --- | --- | --- | --- |
| builtin | 已有嵌套 AND、OR 与有限操作符 | 类型、空值、诊断、函数和测试由项目维护 | 基准实现，先覆盖现有路由 |
| [Expr](https://expr-lang.org/docs/environment) | 带类型检查的布尔谓词、受控函数和计算 | 从条件树生成受限表达式，编译后复用；要对齐整数、空值和短路语义 | 建议首个扩展，候选长期默认 |
| [Grule](https://github.com/hyperjumptech/grule-rule-engine/blob/master/docs/en/GRL_en.md) | 事实变化触发其他规则、优先级、既有 GRL | 需约束执行轮次、可写事实和冲突消解。缓存知识库蓝图，每次执行独立实例和数据上下文 | 兼容旧规则或多步推理 |
| [yuin/gopher-lua](https://github.com/yuin/gopher-lua) | 受信团队维护的过程式脚本 | LState 不可并发共享，需控制库、资源、取消及状态清理。金额必须检查整数精度 | 不作页面默认语言 |
| [arnodel/golua](https://github.com/arnodel/golua/blob/master/quotas.md) | 需要脚本并重视 VM 资源计量 | 可限制 VM CPU 计数与内存，宿主函数仍需单独控制，计数不等于墙钟耗时 | 确有脚本需求时优先验证这一实现 |

GoLua 在此按两种 Go Lua 实现分别评估。上表是能力分析，尚无本项目吞吐或延迟排名。参考 [Grule 执行接口](https://pkg.go.dev/github.com/hyperjumptech/grule-rule-engine/engine)、[知识库蓝图和实例](https://pkg.go.dev/github.com/hyperjumptech/grule-rule-engine/ast#KnowledgeLibrary.NewKnowledgeBaseInstance)、[Expr 编译与执行](https://expr-lang.org/docs/getting-started)。

## 改造前现状及迁移风险

- pay_center 的 shared/rule/rule_util.go 使用 Grule v1.15.0，把 JSON 转成 GRL，创建知识库，绑定 Input 并执行，MaxCycle 为 10。router/domain/entities/rule_dsl.go 中的 In、AddPSP、ExcludePSP 体现了输入和结果模型。可借鉴事实模型。每次重新编译、固定知识库名称和版本、直接解包错误的写法不适合照搬。旧 JSON 包含可执行逻辑，不能自动等同于页面条件树。
- [路由管理](../../server/plugin/routing/application/routing_rule.go) 保存时调用 Validate。[条件树](../../server/plugin/routing/domain/rule_engine.go) 已有逐账号 Evaluate，生产下单路径没有调用它。[现有字段目录](../../server/plugin/routing/domain/rule_schema.go) 是页面元数据。保留现有 [RuleBuilder](../../web/src/plugin/routing/components/RuleBuilder) 的递归编辑体验。
- [普通支付](../../server/plugin/payment/application/payment.go) 自动选路取候选首项。[聚合跳转](../../server/plugin/payment/application/aggregate.go) 自动选路还会走 Router 和 Rand。[多渠道过滤](../../server/plugin/payment/domain/router.go) 有统计时才会进入 [固定限制](../../server/plugin/payment/domain/router_rule.go)。统计错误可能直接返回候选，聚合回退分支还存在错误时索引空切片的风险。指定账号另有分支。这几处都需要测试。不能只在后台增加引擎字段就宣称规则生效。
- 下单 Amount.Total 按分传入，历史 order_amount 和账户日金额字段是步长 0.01 的小数。历史单位必须逐项核实。聚合跳转请求未直接提供金额，只有从可信订单或会话补齐后才能判断。不能把缺失值填零。

## 契约与页面

[规则 Schema](../../server/shared/rules/rule.schema.json) 使用 JSON Schema 2020-12 的 [oneOf](https://json-schema.org/understanding-json-schema/reference/combining) 和递归引用。可运行示例覆盖 [路由](routing.example.json) 与 [风控](risk.example.json)。它是新增字段的最小原型，尚未覆盖整个旧字段目录。引擎枚举表示拟支持的名字，实际可选集合还要与服务端已安装适配器求交集。

1. 平台维护 Go 字段目录。每项记录稳定 ID、场景、执行阶段、数据类型、单位、是否可缺失、允许操作符、枚举来源、标签、控件、读取函数和版本。由同一目录生成 JSON Schema、页面元数据和 Go 取值映射，样例中的静态 Schema 仅用于确定契约。
2. 保持 GET /private/v1/plugin/routing/schema 的现有字段，增量返回 schemaVersion、engines、functions、actions、definitionSchema。授权按原有 JWT 与 Casbin 执行。前端按场景、阶段、版本和引擎缓存；切换时保留条件树，突出显示不支持的节点并禁止发布。列表显示引擎、适配器版本、发布版本及最近模拟结果。引擎变更限平台授权人员，商户仅配置获准的字段和参数。
3. 页面按字段过滤操作符。币种用下拉或多选，金额用十进制文本控件，按币种精度转为最小单位整数再提交，禁止浮点乘法。示例中的 10000 表示人民币 100 元，9500 基点表示 95%。额度超过 JS 安全整数时升级协议使用十进制字符串。旧 order_amount 禁止直接重命名。基础控件可复用 payment-sdk/schema-form；递归树和跨字段组合交给 RuleBuilder，现有 SDK 的枚举 oneOf 不足以承担完整递归校验。
4. 保存草稿前限制请求大小与嵌套深度。再做 Schema、字段权限、场景、函数参数、账号归属和编译校验。建议沿用最大深度 10，初始上限每组 32、全树 128 个叶子，压测后调整。返回具体 JSON 路径。示例只支持一部分比较，添加 is_null 时必须禁止传 value，in 必须传同类型数组。
5. 示例 prefer 表示对满足谓词且编号匹配的候选优先排序，exclude 移除命中候选。旧 single_merchant 指定账号属于强制约束，迁移前应新增 require_account 动作，绝不能静默映射为 prefer。风控只允许 review、deny 等授权动作，示例阈值仅为测试数据。

## Go 入口与可移植语义

见 [可编译的端口样例](ports.go)。建议独立放在 server/shared/rules，核心包含 Node、Match、Engine、Program 和函数签名。引擎适配器放在 infrastructure。routing 与 risk 各自拥有规则版本仓储、领域动作及 contract。payment 通过现有 plugin.Provide、plugin.Resolve 装配各自的决策接口。不得跨插件读取内部表。引擎注册表在进程启动时构造，业务请求只读。

- Go 先批量查齐订单、账户统计、名单和风控特征，形成一次请求的不可变快照。商户和应用由可信身份及订单确定。不要注入完整 ORM 对象、密钥、Redis、网络客户端或含额外导出方法的服务。示例 Facts 是宿主数据，适配器应按场景投影，只传允许读取的字段。
- 函数按名称、版本、参数类型、结果类型、场景与成本登记。ratio_bps(success,total) 使用整数向下取整，分母为零、缺失或不合法返回 Unknown。后续可加入 in_set 和 time_window，名单及时间均从快照取得。禁止动态加载任意函数、SQL、网络、随机数和隐式当前时间。
- 标准规则只做谓词判断。AND 遇 Miss 即 Miss，全部 Hit 才 Hit；OR 遇 Hit 即 Hit，全部 Miss 才 Miss；其余为 Unknown。缺失、显式 null、零值、执行失败分别处理。金额比较必须使用相同币种。禁止直接拼接用户文本构造代码。表达式编译器只接受白名单节点，常量绑定或严格编码。原生 GRL 或 Lua 如确有需要，另设格式与权限，标为不可自动转换。
- Grule 标准模式按单次匹配编译，限制可写结果、最大轮次及超时，禁止规则修改共享事实；需要多轮推理时独立定义策略集，不能承诺与普通布尔树等价。Lua 仅考虑受审发布、独立隔离执行，关闭文件、网络、系统、动态加载和调试入口，限制 CPU、内存、输出与时长。所有引擎的宿主函数都必须有界。

## 后续目标与失败处理

1. 验证商户、应用和支付产品，过滤停用、非所属、已排除和明确触发硬限制的账号。指定账号视为候选子集，同样校验。无候选直接返回业务错误。引擎不得重新加入被剔除的账号。
2. 订单级风控执行一次，按 deny 高于 review 高于 allow 聚合。命中拒绝不再调用渠道。若暂时没有复核工作流，禁止发布 review 策略。重试按订单和尝试号保存决策，避免重复计分。
3. 路由对每个候选评估，用 priority 降序、ruleNo 升序确定顺序。先合并排除，再处理强制指定与偏好。强制指定冲突或没有合规候选返回明确错误；相同偏好按固定顺序打破平局。最终选择和调用支付渠道由 Go 执行。跳转阶段缺失必需事实可延后到下单，已绑定的账号在下单时再次校验，不能静默换号。
4. 区分无策略、未命中、事实未知、运行错误与无候选。无策略或普通未命中按该入口原有选择方式处理。关键限制、强制规则或风控事实未知时按显式策略拒绝或转复核。执行错误只允许使用同一作用域内已验证且未过期的上一完整版本，否则停止并告警。禁止失败后自动换引擎、跳过风控或回填已排除账号。

## 后续版本发布与切换

- 每条规则草稿记录 engine、engine_version、schema_version、source_format 和业务优先级。engine 表示适配器族，engine_version 表示执行语义版本；依赖库版本、编译器构建号及函数字典版本另作记录。旧记录先标 legacy，保留原始 JSON 和当前生效行为，未迁移的旧数据不自动发布。
- 建议按商户、应用、场景建立不可变发布快照，包含 revision、规则编号、定义哈希、引擎标记、函数版本、发布人和时间。以单个 active_revision 指针切换整组规则，比较旧版本后原子更新。每次决策固定一个快照，允许组内不同规则有不同引擎，冲突统一由 Go 处理。
- 保存时编译检查，发布时预热，运行时按 (商户,应用,场景,revision,规则编号,定义哈希,引擎及版本,函数目录版本,构建号) 获取编译产物。未注册引擎或版本拒绝发布。多实例通过版本事件失效并定时校对，缓存有容量与过期上限。避免每单解析规则、每个账户重复查库。
- 切换流程为复制版本、修改引擎、静态兼容检查、样本回放、影子执行、按商户灰度、原子切换。影子执行不得下单或更新计数。审计记录请求关联 ID、规则和版本、引擎、命中原因、特征版本、耗时及错误类别，避免保存完整原始事实。回滚只切换发布指针。

## 实施和验收

| 阶段 | 工作与退出条件 |
| --- | --- |
| 1 | 建立统一决策接口和 builtin 适配，补齐两条自动选路及指定账号路径的测试。默认关闭真实执行，核对旧金额、空条件、兜底及账号绑定语义 |
| 2 | 增加版本表与元数据、页面引擎选择、模拟器及发布审计。只影子执行，确认跨商户隔离和规则追踪，再逐应用开启 |
| 3 | 接入 Expr，按同一批冻结事实对照 builtin。若有旧 GRL 刚需，单列 Grule 兼容项目。验证未知引擎、超时、缺字段、临界金额、分母为零及版本回滚 |
| 4 | 新增 risk 插件和订单级决策。独立审核风险策略，验证拒绝后零渠道调用、重试幂等和复核闭环 |

建议对 1、20、100 条规则，1、10、50 个候选，串行和并行分别测冷编译、热执行、P95/P99、内存分配及缓存失效。相同语义的固定测试集必须零差异，任何硬限制放宽均阻断发布。性能门槛按当前支付链路实测预算确定。

在 server 目录执行以下命令验证 Schema 与 Go 示例。覆盖引擎对照、规则和账号范围、风控聚合及缺失事实等离线场景，不含性能压测。

~~~sh
go test -buildvcs=false ./plugin/risk/... ./shared/rules ./plugin/payment/... ./plugin/routing/...
go test -buildvcs=false ../docs/rule-engine/ports.go ../docs/rule-engine/ports_test.go
~~~
