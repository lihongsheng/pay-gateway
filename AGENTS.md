# pay-gateway 开发规范

## 后端鉴权接口

- 所有需要登录的业务接口统一以 `/private/v1/` 开头。在 `server/router/system.go` 的 `BusinessRouter` 中通过私有路由组注册，依次执行 `InstallGuard` 和 `JWTAuth`。禁止在根路由或公开分组重复挂载同一处理函数。
- `/private/v1/base/*` 用于已登录用户的通用操作。系统管理使用 `/private/v1/system/*`，插件使用 `/private/v1/plugin/<插件名>/*`，两者都必须经过 `CasbinAuth`。插件只在传入的专属 `*gin.RouterGroup` 上注册相对路径。
- 登录、验证码沿用 `/api/v1/base/login` 和 `/api/v1/base/captcha`。安装、健康检查、Swagger、指标和静态资源保持原有访问方式。
- 新增或调整路由时同步更新前端请求、Swagger 注解、菜单 `api_rules`、安装种子和存量权限迁移。Casbin 使用 Gin 路由模板和大写方法，如 `DELETE /private/v1/system/user/:id`。Swagger 参数写作 `{id}` 并标注 `@Security BearerAuth`。
- 前端通过 `@/utils/request` 请求完整的 `/private/v1/...` 路径。提交前运行 `make swagger`，并在 `server/` 下执行 `go test ./router ./utils/casbin ./plugin ./service/install`，核对登录、无令牌、无权限及已授权场景。

- 支付管理和路由策略分别使用 `/private/v1/plugin/payment/` 和 `/private/v1/plugin/routing/`。支付插件保留商户签名建单、支付回调和验签。独立的[收银台插件](docs/cashier.md)通过 `payment/contract.Checkout` 获取已校验的订单和可用钱包。主题只能根据订单所属商户与应用加载，禁止从浏览器参数推断归属。

## 后端插件分层

- 支付状态来源、风控动作、案件状态、消息类型和消费组名等固定业务值先查找已有定义，缺少时定义具名 `const`，赋值、分支判断和持久化统一引用。包内使用的常量留在所属包，跨插件共享的取值放在对应契约包。重构时保持数据库、消息和接口协议的原始值与大小写。

- 新增或修改插件接口时，为接口及每个方法写中文注释，以声明名开头。说明参数用途、返回值及必要的错误语义，并按需注明商户范围、事务、幂等或重试约束。
- 新增或修改 DTO、领域实体及其方法时，说明结构体用途和方法行为，逐字段标明业务含义。涉及金额、时间、枚举、可选参数时写清单位、时区或格式、取值和空值语义。区分商户单号、网关交易号和渠道流水号。注释与实际校验规则保持一致，生成文件通过定义源或模板维护。

- 支付、路由及后续业务插件遵循 [插件开发规范](docs/plugin-ddd.md)。先列出用例、数据归属、依赖和验收场景，再实施。新增插件加入 server/plugin/architecture_test.go 的边界检查。
- application 编排用例，domain/entity 维护业务约束，dto 承载请求响应，repo 声明接口，infrastructure 实现数据访问和外部调用。核心层禁止直接操作全局客户端或依赖具体适配器。
- 插件的数据库表模型统一定义在 `server/plugin/<插件名>/repo/model/`，包含 GORM 标签、索引和 `TableName()`。通过插件的 `Models()` 注册，仓储实现负责数据库记录与领域实体的转换。领域实体和 DTO 不添加 GORM 标签。
- 跨插件只在装配和适配层引用对方的 contract，禁止访问对方内部表、仓储实现和全局服务。显式传递商户与应用范围，校验身份失败时拒绝访问。

## 规则引擎和风控

- 路由与风控复用 server/shared/rules 的 Schema、Result 和 Decision。引擎接入必须验证三值逻辑、错误处理及相同事实下的决策一致性。只允许固定模板和受控事实。
- 仅注册 `builtin/v1` 和 `expr/v1`。共享引擎负责条件和评分公式的编译与计算，路由和风控插件分别构建 `InputCtx`、处理命中 `Action`。新增指标必须由插件提供数据来源、单位和缺失值处理，并补充两种引擎的一致性测试。详见[规则引擎规范](docs/rule-engine/README.md)。
- [风控插件](docs/rule-engine/risk.md) 的接口使用 /private/v1/plugin/risk/，平台鉴权并分别授权复核和规则管理。支付调用风控必须在幂等检查之后、占单和渠道调用之前。不得以引擎异常为由放行交易。

## UI 与交互

系统页面与插件页面遵循 [界面规范](docs/UI.md)，共用 `web/src/styles/ui.css` 的主题变量、排版、表格和按钮样式。改动后检查浅色、暗色和窄屏布局。

- 列表页参照用户管理，在 `.page-wrap` 内依次放置 `@/components/SearchCard.vue` 和 `.table-card`。筛选条件放入搜索卡片，列表工具栏只放标题和业务操作。搜索、重置均回到第一页。
- 新增、编辑、查看、授权和输入操作使用 `@/components/ActionDrawer.vue`，统一从右侧打开。常规宽度 520 px，复杂表单 660 px，查看使用 `readonly` 并禁用表单字段。
- 删除和状态切换等二次确认使用 `@/components/ConfirmDrawer.vue`。仅在确认后调用接口。操作结果使用 `ElMessage` 轻提示。
- 不新增居中 `el-dialog`、`ElMessageBox` 或原生确认框。保留固定标题和操作栏，正文独立滚动，提交期间防止重复请求。

## 前端插件目录

每个插件放在 `web/src/plugin/<插件名>/` 下。新增或调整插件文件时，按职责使用以下四个同级目录，按需创建。

| 目录 | 存放内容 | 文件示例 |
| --- | --- | --- |
| `api/` | 请求后端接口的 `.js` 文件，封装接口地址、请求方式和参数 | `api/merchant.js` |
| `view/` | 用于展示的 Vue 页面，如列表页、详情页和菜单入口页 | `view/index.vue` |
| `form/` | 新增、编辑等表单及其输入校验逻辑 | `form/merchant-form.vue` |
| `components/` | 可在多个页面或表单中复用的 Vue 组件 | `components/status-tag.vue` |

- 插件专用接口在 `api/` 中使用 `@/utils/request` 封装并导出函数。页面、表单和组件调用这些函数，避免在 Vue 文件中直接拼接接口地址。
- 页面在 `view/` 中组合表单和可复用组件。即使多个页面共用同一个表单，表单仍放在 `form/` 中。
- 需要注册插件时，在插件根目录的 `index.js` 中默认导出 `install(app, ctx)`，由 `web/src/plugin/index.js` 自动加载。

## 菜单组件路径

后台菜单选择器和动态路由通过 `web/src/router/menuComponents.js` 共同扫描 `web/src/views/` 和 `web/src/plugin/`。

- 新增插件菜单时，选择 `view/` 下的页面。组件路径保留 `plugin/` 前缀，省略 `web/src/` 和 `.vue`。例如 `web/src/plugin/mch/view/index.vue` 对应 `plugin/mch/view/index`。
- 普通页面沿用相对于 `web/src/views/` 的路径，例如 `system/user/index`。
- 迁移已有插件页面时，同步检查前端引用、后端菜单定义和已保存的菜单路径，确保原有菜单仍可打开。
