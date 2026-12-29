# 后端插件开发规范

## 支付与路由迁移计划

1. 以现有支付单并发占单、退款额度、事务消息和路由规则测试为回归基线。保留现有 HTTP 路径、鉴权、表和响应格式。旧测试中有连接外部环境的脚本，默认只执行离线测试。
2. 参考 pay_center/router/domain/repositories/router.go 和 infrastructure/repository/router_repository.go，将用例放入 application，规则和实体放入 domain，repo 只声明业务需要的接口和错误，infrastructure 提供实现。先迁移 routing，再迁移 payment。
3. 在插件初始化处显式装配依赖。事务、锁、事件和渠道工厂由接口传入，支付和退款的写入与 outbox 仍保持原子性。
4. 以支付账户只读查询演示跨插件协作。消费方只获取必要字段，按登录主体、规则商户和应用限定范围。无范围不查询。
5. 增加依赖方向测试和内存替身测试，执行编译及回归检查，固化后续插件开发规则。

## 设计依据与边界

pay_center 的 router 在 domain/repositories 定义业务接口，infrastructure/repository 用驱动对象构造实现，并在实体和数据库记录间转换。网关沿用这个依赖方向，将端口集中在插件内的 repo 包。每个插件负责自己的数据和业务规则。按用例定义小接口，避免把所有读写塞进通用 CRUD 仓储。

| 目录 | 职责 | 示例 |
| --- | --- | --- |
| api、consumer、cron | 处理 HTTP、消息或定时触发，提取可信身份，转换输入和错误 | routing/api/admin_routing.go |
| dto | 定义请求、响应、分页及输入校验，保持已有 JSON 字段 | routing/dto/rule.go |
| application | 编排用例，确定事务范围和失败后的处理，依赖构造函数传入的接口 | payment/application/payment_account.go |
| domain、domain/entity | 保存业务规则与状态，执行规则校验和领域计算 | routing/domain/entity/rule.go |
| repo | 定义仓储、事务、锁、事件、通知、渠道等端口和可识别的业务错误 | payment/repo/ports.go、external.go |
| repo/model | 定义插件自有表、列映射、索引和表名 | payment/repo/model/order_outbox.go、risk/repo/model/policy.go |
| infrastructure | 实现端口，处理 SQL、缓存、队列、网络、驱动错误、持久化模型映射 | routing/infrastructure/persistence |
| contract | 提供跨插件稳定接口及最小数据结构 | payment/contract/accounts.go |
| plugin.go、bootstrap、svc | 构造适配器、注入依赖并注册入口 | payment/plugin.go |

核心层不能持有 Gin、GORM、Redis、队列客户端、插件初始化上下文或基础设施实现。领域实体保留业务类型和行为，支付插件沿用 payment-sdk 的枚举、选项和驱动接口。现有 HTTP、消费者和调度入口仍保留启动期服务引用，新增用例通过构造函数接收依赖。

## 数据库模型

- 表模型归属创建该表的插件，统一使用 `server/plugin/<插件名>/repo/model` 下的 `model` 包。每张表单独一个文件，生成文件保留 `.gen.go` 后缀。手写模型与生成模型放在同一个包中。
- 在插件的 `Models()` 中注册表模型指针，供安装和启动迁移使用。没有自有表的插件返回 `nil`。移动模型时保留表名、列名、关联和索引定义。
- `infrastructure/persistence` 负责查询、事务和记录转换。例如风控仓储用 `caseToEntity` 将 `model.Case` 转换为 `entity.Case`，并解码决策快照。领域实体和 DTO 不携带 GORM 标签。
- `TestPluginModels` 检查已注册模型的所属包和表名，`TestPluginModelTags` 检查插件内的 GORM 标签位置。

## 跨插件协作

以 payment 提供账号、routing 选择收单账号为例。

1. 提供方在 contract 声明 Accounts.Enabled(ctx, merchant, app)，仅返回账号编号和名称。禁止输出密钥、渠道配置、数据库记录或连接句柄。
2. 提供方在 Provide 阶段用 plugin.Provide[contract.Accounts](ctx, adapter) 注册实现。实例只属于本次初始化。该阶段只构造独立适配器，重复注册返回错误，不能解析其他插件。
3. 全部注册完成后，宿主封闭注册表并逐一调用 InitServices。消费方用 plugin.Resolve[contract.Accounts](ctx) 获取实现，将其包装成自己 repo.AccountReader 的实现后传给 application。只在装配时解析，业务逻辑不查注册表。强依赖缺失应返回启动错误。当前账号查询是可选依赖，缺失时返回空列表并拒绝指定账号保存，自动分配账号的规则仍可使用。
4. 新增规则按商户、应用查找，编辑时先校验原规则归属，并排除其他规则已绑定的账号。平台可指定商户，商户身份由 JWT 关联的商户记录确定。商户解析失败拒绝访问。查询无范围时返回空列表。保存时再次核验，禁止跨商户改写规则。该校验不提供并发唯一性保证，若要求并发互斥，需在数据库事务中使用唯一约束或锁。
5. 同步读取使用窄接口，异步通知使用业务事件。避免循环调用和跨插件共享事务。若两方都需要同一能力，拆出独立契约或用事件协作。

## 事务和外部组件

- 支付账号保存与应用版本更新共用 UnitOfWork.Within 回调传入的 context。失败立即返回，事务回滚，提交后刷新应用账号列表。禁止把事务上下文传给后台协程。切换数据库时成套替换事务实现和相关仓储。
- 支付和退款的状态更新与 outbox 写入仍由持久化实现原子完成。调度任务通过 Dispatch 发送，业务通知通过 Notify 发送，重试策略由用例控制。更换消息中间件时适配发布和消费入口，保留事件标识、延迟和幂等语义。
- 分布式锁由 Locker 提供，获取失败与已被占用分别处理。成功后立即安排释放。Redis 实现使用随机持有者标识并原子比较后释放，避免误删其他任务的新锁。
- 对接新渠道时在基础设施层适配 Channels。外部错误转为 repo 约定错误，调用方用 errors.Is 判断。禁止在核心层拼接 SQL、读取全局客户端或记录密钥。

## 离线测试

- 在 `server/internal/testkit` 复用存储替身。每个测试单独调用 `testkit.MySQL(t)` 或 `testkit.Redis(t)`，连接和断言由 `t.Cleanup` 清理。应用代码不引用测试工具。
- MySQL 使用 GORM MySQL 方言和 `go-sqlmock`。对敏感查询检查商户、应用、订单编号和状态参数，对写入检查事务提交和回滚。唯一约束、执行计划与真实并发仍需隔离库演练。
- Redis 使用 `miniredis` 配合 `go-redis`，用 `FastForward` 推进过期时间。覆盖缓存命中、缓存损坏、服务异常、锁过期前后的所有权。
- 对外 HTTP 请求使用 `httptest.NewServer` 模拟商户回调，入站请求使用 `httptest.NewRequest` 与 `httptest.NewRecorder`。参考 [收银台联测](../server/integration/checkout_test.go)，用实际服务和仓储验证订单状态变化与重复支付。
- 队列发送方使用 `queue.Publisher` 替身，验证抢占成功、消息确认和投递失败后的记录保留。离线回归不设置 MySQL 演练或消息代理连接环境变量。

## 插件覆盖率

CI 按插件分别检查各层的 Go 语句覆盖率。任何一层低于门槛，或者报告缺少已登记的层，检查都会失败。

| 层级 | 统计目录 | 最低覆盖率 |
| --- | --- | ---: |
| 领域 | `domain/` 及子目录 | 95% |
| 仓储 | `repo/`（含模型）、`infrastructure/persistence/`、收银台的 `infrastructure/themes.go` | 90% |
| 应用服务 | `application/`、`service/` | 90% |

从 `server` 目录执行以下命令可复现检查。使用与 CI 一致的依赖时，将环境变量 `GOWORK` 设为 `off`。竞态检测需要启用 CGO 并安装适用的 C 编译器。

~~~sh
go test -race -count=1 -timeout 120s -covermode=atomic -coverpkg=github.com/lihongsheng/pay-gateway/plugin/... -coverprofile=plugin.out ./plugin/...
go run ./cmd/plugincoverage plugin.out
go tool cover -html=plugin.out -o plugin.html
~~~

同一代码块在多个测试包中执行只计一次。报告按已执行语句数除以全部语句数计算，无法证明每个条件分支都执行过。HTTP 入口和第三方渠道适配器参加插件测试，不纳入以上三层的百分比。

- 支付和退款分别断言请求是否到达渠道、订单是否更新、幂等重试是否产生重复副作用。
- 风控和路由分别验证规则损坏、执行取消和跨商户数据，确认失败后没有放行动作或可选账号。
- 并发领取通知的用例使用单连接 SQLite 验证条件更新。MySQL 多连接竞争需要单独在隔离库演练。
- 新增插件时，在 [覆盖率检查工具](../server/cmd/plugincoverage/main.go) 的 `required` 中登记实际存在的层。新增目录布局时同步更新 `group` 和对应测试。

## 交付检查

在 server 目录执行以下离线回归。新增插件将目录加入 TestPluginBoundaries，同时覆盖授权、缺失依赖、跨商户、事务失败和重复事件。

~~~sh
go test -count=1 ./...
go test -shuffle=on -count=3 ./integration ./plugin/cashier/... ./plugin/payment/infrastructure/... ./plugin/routing/infrastructure/... ./plugin/risk/infrastructure/...
go build ./...
~~~

接口变动在项目根目录执行 make swagger，在 web 目录执行 npm run build:prod。数据库演练只使用隔离的 rehearsal 库。订单演练见 [支付单存储方案](payment-order-storage.md)。统计演练需预建统计表，显式设置 PAYMENT_STATISTICS_REHEARSAL=1。两种演练均不随默认单元测试执行。
