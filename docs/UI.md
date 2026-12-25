# pay-gateway 界面规范

适用于系统页面和 `web/src/plugin/<插件名>/view/` 下的插件页面。组件使用 Vue 3 和 Element Plus，全局变量与基础样式位于 [ui.css](../web/src/styles/ui.css)。

## 1. 页面布局

- 桌面左侧导航宽 236 px，折叠后 80 px。顶栏高 68 px，左侧为导航开关与页面标签栏，右侧为主题切换和账户操作。
- 仪表盘固定在首位。菜单按路径打开标签，同一路径复用一个标签并保留最新查询参数。标签切换保留页面状态，关闭时释放。关闭当前页后优先切换到右侧相邻页，末尾则切回左侧。标签过多时可横向滚动或从下拉列表切换。
- 主内容居中，最大宽度 1680 px。页面使用 `.page-wrap`，区块间距 18 px。卡片使用 `el-card shadow="never"`，圆角 14 px，桌面内边距 22 px。
- 列表页以用户管理为例，上方使用独立的 `SearchCard`，下方使用等宽的 `.table-card`。列表工具栏 `.table-toolbar` 左侧放 `h2`，右侧放新增等业务操作。系统类型、状态等选择器统一放在上方搜索卡片内。
- 表头 44 px，数据行至少 56 px，用横向分隔线。列宽不足时在表格内部横向滚动。较长文本可用 `show-overflow-tooltip`，金额、编号、时间使用等宽数字。分页放在 `.pagination-wrap`。
- 900 px 及以下使用可收起的左侧导航。700 px 及以下页面边距 16 px，筛选区换行，表单改为单列，表格操作列随内容横向滚动。导航仅用于切换页面，业务操作从右侧打开。

### 列表搜索

从 `@/components/SearchCard.vue` 引入共用组件。桌面搜索卡片上下内边距 16 px、左右 22 px，条件间距 12 px。文本框宽 220 px，选择器宽 140 px。标签在左，文本框带放大镜和清空按钮。条件后依次放带图标的主按钮“搜索”和默认按钮“重置”。窄屏条件逐行显示，两个按钮等宽并排。

```vue
<div class="page-wrap">
  <SearchCard placeholder="用户名 / 昵称" @search="search" />
  <el-card shadow="never" class="table-card">
    <div class="table-toolbar"><h2>用户管理</h2></div>
    <el-table :data="list" />
  </el-card>
</div>
```

- `placeholder` 说明可检索字段。点击搜索、在文本框按回车或清空关键字时触发 `search`，参数为去除首尾空白的关键字。
- 额外条件用默认插槽传入 `el-form-item`。多个独立文本条件可省略 `placeholder`，参考商户管理。重置会先触发 `reset` 恢复附加条件，再触发一次 `search`。
- 分页列表把已提交的条件传给后端，搜索和重置均回到第一页。完整加载的列表可用 `useListSearch` 本地筛选。菜单树搜索保留命中项的上级目录，编辑时仍使用完整树。

## 2. 字体与颜色

沿用 `--font` 的系统字体栈，中文优先使用苹方、微软雅黑或 Noto Sans SC。正文 14 px、行高 1.6，辅助文字与表头 13 px，标签 12 px。主标题 24 px，卡片标题 17 px，抽屉标题 19 px。标题字重 600–650，正文 400，按钮 500。

| 用途 | 变量 | 浅色 | 暗色 |
| --- | --- | --- | --- |
| 页面背景 | `--canvas` | `#F4F6FB` | `#101521` |
| 卡片、浮层 | `--surface` | `#FFFFFF` | `#192131` |
| 表头、次级底色 | `--soft` | `#F6F8FC` | `#202B3E` |
| 分隔线 | `--line` | `#E4E9F1` | `#2D394D` |
| 主标题 | `--ink` | `#18253E` | `#EFF4FF` |
| 正文 | `--body` | `#384760` | `#D4DCEF` |
| 辅助文字 | `--muted` | `#67758D` | `#A3B2CB` |
| 链接、选中 | `--accent` | `#315AE8` | `#93B2FF` |
| 选中背景 | `--tint` | `#EBF0FF` | `#253961` |
| 成功、启用 | `--positive` | `#087A58` | `#60D8AC` |
| 危险、错误 | `--negative` | `#CD354C` | `#FF8997` |
| 警告 | `--warning` | `#99600A` | `#F4BF70` |

主题由 `useDarkMode` 管理，未手动选择时跟随系统。切换后记住偏好。页面和传送到 body 的抽屉、选择器、提示共用根节点变量。业务页面引用语义变量，避免固定的浅色文字和背景。状态必须同时有文字说明。

## 3. 按钮与表单

- 普通按钮和输入框高 36 px，圆角 8 px。每个操作区保留一个主按钮，使用明确的动作名称，如“新增用户”“保存授权”。取消、重置使用默认按钮。
- 行内操作使用链接按钮，普通操作使用主色，删除、禁用使用危险色。图标按钮必须有可读名称。保留键盘焦点样式。
- 表单标签置于上方，字段间隔 20 px。必填字段显示星号，校验错误靠近对应字段。复杂表单可使用两列，窄屏还原单列。
- 统一使用 `ElMessage` 反馈操作结果。提交中主按钮显示加载状态，禁止重复提交。请求失败保留输入，成功后关闭抽屉并刷新相关数据。

## 4. 操作抽屉

**新增、编辑、查看、授权、输入、删除及状态确认统一使用右侧抽屉。** 不使用居中 `el-dialog`、`ElMessageBox`、浏览器原生确认框或输入框。下拉选择、日期选择、轻提示保留原有控件。

| 场景 | 组件 | 宽度 | 底部操作 |
| --- | --- | --- | --- |
| 新增、编辑 | `ActionDrawer` | 520 px | 取消、保存 |
| 菜单配置、角色授权 | `ActionDrawer` | 660 px | 取消、保存或保存授权 |
| 查看详情 | `ActionDrawer readonly` | 520 px | 关闭 |
| 删除、启用或禁用 | `ConfirmDrawer` | 400 px | 取消、具体动作 |

宽度上限为视口宽度。抽屉挂到 body，固定标题和底部操作，仅滚动中间内容。点击遮罩不关闭，允许用关闭图标、取消或 Esc 退出。提交期间锁定关闭。取消确认不得触发业务请求。

### 表单示例

```vue
<ActionDrawer v-model="visible" title="编辑角色" :loading="saving" @submit="save">
  <el-form :model="form" label-position="top" @submit.prevent>
    <el-form-item label="名称" required>
      <el-input v-model="form.name" />
    </el-form-item>
  </el-form>
</ActionDrawer>
```

页面从 `@/components/ActionDrawer.vue` 引入组件。由页面控制 `visible` 和 `saving`，在 `finally` 中恢复加载状态。只读模式同时禁用表单字段。插件的表单和校验逻辑放在插件自己的 `form/` 目录。

### 确认示例

页面引入 `@/components/ConfirmDrawer.vue`，在模板中挂载一次 `<ConfirmDrawer ref="confirmDrawer" />`。确认文案说明目标和后果，不使用来源不明的 HTML。

```js
const confirmDrawer = ref(null)

function remove(row) {
  confirmDrawer.value.open({
    title: '删除角色',
    message: `确定删除角色「${row.name}」吗？删除后无法恢复。`,
    async confirm() {
      await roleDelete(row.id)
      ElMessage.success('删除成功')
      load()
    }
  })
}
```

确认操作默认使用红色“删除”按钮。启用等非危险操作传入 `danger: false` 与 `label: '启用'`。请求失败时让 Promise 拒绝，抽屉将保持打开。

## 5. 提交前检查

1. 在 `web/` 运行 `npm run build:prod`，核对动态路由、插件菜单及权限按钮。
2. 用浅色和暗色检查页面、抽屉、弹出选项、禁用和错误状态。刷新后应保持已选主题。
3. 分别在桌面和约 390 px 宽的手机上验证长表单滚动、底部按钮可见、取消无副作用、提交成功和失败。验证键盘 Tab、Esc 和关闭后的焦点返回。
4. 使用测试环境或模拟数据验证写操作，不操作生产数据。

## 支付后台

- 交易筛选和路由查询保留商户、应用、状态、时间等条件。重置时恢复本页初始条件并只查询一次。
- 订单详情、退款详情与二维码使用只读抽屉。提交退款前在确认抽屉核对订单号和金额。
- 编辑多条件路由时可将抽屉加宽到 960px，窄屏下保持在视口内。图表跟随全局主题，二维码保留黑白对比。
