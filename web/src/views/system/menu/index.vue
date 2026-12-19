<template>
  <div class="page-wrap">
    <SearchCard placeholder="标题 / 路由 / 权限码" @search="search" @reset="resetSystemType">
      <el-form-item label="系统类型">
        <el-select v-model="currentSystemType" @change="load">
          <el-option v-for="st in systemTypesList" :key="st.system_type" :label="st.name" :value="st.system_type" />
        </el-select>
      </el-form-item>
    </SearchCard>
    <el-card shadow="never" class="table-card">
      <div class="table-toolbar">
        <h2>菜单管理</h2>
        <el-button v-permission="'menu:add'" type="primary" @click="open()">
          <el-icon><Plus /></el-icon>新增菜单
        </el-button>
      </div>

      <el-table :data="filteredList" v-loading="loading" row-key="id" default-expand-all
                :tree-props="{ children: 'children' }">
        <el-table-column prop="title" label="标题" width="200" show-overflow-tooltip>
          <template #default="{ row }">{{ row.title || row.name }}</template>
        </el-table-column>
        <el-table-column prop="type" label="类型" width="80" align="center">
          <template #default="s">
            <el-tag :type="tagType(s.row.type)" size="small" effect="light">{{ typeLabel(s.row.type) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="系统" width="80" align="center">
          <template #default="s">
            <el-tag v-if="s.row.system_type" size="small" type="warning">{{ systemTypeName[s.row.system_type] }}</el-tag>
            <span v-else class="text-muted">平台</span>
          </template>
        </el-table-column>
        <el-table-column prop="icon" label="图标" width="70" align="center">
          <template #default="{ row }">
            <el-icon v-if="iconMap[row.icon]" :size="17" :title="row.icon"><component :is="iconMap[row.icon]" /></el-icon>
            <span v-else class="text-muted">{{ row.icon || '—' }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="name" label="路由名" width="130" show-overflow-tooltip />
        <el-table-column prop="path" label="路径" width="150" show-overflow-tooltip />
        <el-table-column prop="permission" label="权限码" width="120" show-overflow-tooltip>
          <template #default="s">
            <el-tag v-if="s.row.permission" size="small" type="warning" effect="plain">{{ s.row.permission }}</el-tag>
            <span v-else class="text-muted">-</span>
          </template>
        </el-table-column>
        <el-table-column prop="component" label="组件路径" width="200" show-overflow-tooltip />
        <el-table-column prop="sort" label="排序" width="60" align="center" />
        <el-table-column label="操作" width="134" fixed="right">
          <template #default="s">
            <el-button v-permission="'menu:edit'" type="primary" link size="small" @click="open(s.row)">编辑</el-button>
            <el-button v-permission="'menu:del'"  type="danger"  link size="small" @click="del(s.row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <ActionDrawer v-model="dlg" :title="form.id ? '编辑菜单' : '新增菜单'" width="660px" :loading="submitting" @submit="submit">
      <el-form :model="form" label-position="top" @submit.prevent>
        <el-form-item label="类型" required>
          <el-radio-group v-model="form.type">
            <el-radio-button label="catalog">目录</el-radio-button>
            <el-radio-button label="menu">菜单</el-radio-button>
            <el-radio-button label="button">按钮</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="系统">
          <el-select v-model="form.system_type" style="width:100%">
            <el-option v-for="st in systemTypesList" :key="st.system_type" :label="st.name" :value="st.system_type" />
          </el-select>
        </el-form-item>
        <el-form-item label="父菜单">
          <el-tree-select :model-value="form.parent_id || undefined" :data="parentTreeData"
                          filterable clearable placeholder="空为顶级菜单"
                          :props="{ label: 'title', value: 'id', children: 'children', disabled: 'disabled' }"
                          check-strictly style="width:100%"
                          @update:model-value="form.parent_id = $event || 0" />
        </el-form-item>
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item label="标题">
              <el-input v-model="form.title" placeholder="显示标题" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="路由名">
              <el-input v-model="form.name" placeholder="Vue Router name" />
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item v-if="form.type !== 'button'" label="路径">
          <el-input v-model="form.path" placeholder="路由路径，如 /system 或 user" />
        </el-form-item>
        <el-form-item v-if="form.type !== 'button'" label="组件">
          <div class="component-picker">
            <el-tree-select v-model="form.component" :data="componentTreeData"
                            filterable clearable placeholder="从 views 或 plugin 选择组件"
                            :props="{ label: 'label', children: 'children' }"
                            :filter-node-method="filterComponentNode"
                            class="component-tree-select" style="flex:1" />
            <el-input v-model="form.component" placeholder="或手动输入" class="manual-path" />
          </div>
        </el-form-item>
        <el-form-item v-if="form.type === 'catalog'" label="重定向">
          <el-input v-model="form.redirect" placeholder="如 /system/user" />
        </el-form-item>
        <el-form-item v-if="form.type === 'button'" label="权限码">
          <el-input v-model="form.permission" placeholder="如 user:add" />
        </el-form-item>
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item v-if="form.type !== 'button'" label="图标">
              <el-select v-model="form.icon" filterable allow-create clearable
                         placeholder="选择或输入图标名">
                <el-option v-for="ic in iconOptions" :key="ic" :label="ic" :value="ic">
                  <el-icon style="margin-right:6px;vertical-align:middle">
                    <component :is="iconMap[ic]" />
                  </el-icon>
                  <span>{{ ic }}</span>
                </el-option>
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="排序">
              <el-input-number v-model="form.sort" :min="0" controls-position="right" />
            </el-form-item>
          </el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="12" v-if="form.type !== 'button'">
            <el-form-item label="隐藏">
              <el-switch v-model="form.hidden" />
            </el-form-item>
          </el-col>
          <el-col :span="12" v-if="form.type === 'menu'">
            <el-form-item label="缓存">
              <el-switch v-model="form.keep_alive" />
            </el-form-item>
          </el-col>
        </el-row>
        <!-- API 规则编辑器（仅菜单和按钮类型） -->
        <el-form-item v-if="form.type === 'menu' || form.type === 'button'" label="API 规则">
          <div style="width:100%">
            <div v-for="(rule, i) in apiRuleList" :key="i" style="display:flex;gap:6px;margin-bottom:6px">
              <el-input v-model.trim="rule.path" placeholder="/private/v1/system/user/:id" style="flex:1" />
              <el-select v-model="rule.method" style="width:100px">
                <el-option v-for="m in ['GET','POST','PUT','DELETE','PATCH']" :key="m" :label="m" :value="m" />
              </el-select>
              <el-button type="danger" plain aria-label="移除 API" :icon="Delete" @click="removeApiRule(i)" />
            </div>
            <el-button type="primary" link @click="addApiRule">+ 添加 API</el-button>
          </div>
        </el-form-item>
      </el-form>
    </ActionDrawer>
    <ConfirmDrawer ref="confirmDrawer" />
  </div>
</template>

<script setup>
import { ref, reactive, computed } from 'vue'
import ActionDrawer from '@/components/ActionDrawer.vue'
import SearchCard from '@/components/SearchCard.vue'
import { useListSearch } from '@/composables/useListSearch'
import ConfirmDrawer from '@/components/ConfirmDrawer.vue'
import { ElMessage } from 'element-plus'
import {
  Plus, Aim, Avatar, Bell, Bicycle, Box, Brush, Calendar, CircleCheck, CircleClose,
  Clock, Collection, CollectionTag, Connection, Coordinate, Cpu, DataAnalysis,
  DataBoard, Delete, Document, Download, Edit, Files, Folder, FullScreen, Goods,
  Grid, Guide, Headset, Histogram, HomeFilled, InfoFilled, Key, Link, List, Lock,
  Location, MagicStick, Medal, Menu, Message, Microphone, Monitor, OfficeBuilding,
  Operation, PieChart, Picture, Postcard, PriceTag, Promotion, Rank, Refresh, RefreshLeft, Money, Shop,
  Search, Sell, SetUp, Setting, Share, Ship, ShoppingCart, Star, Switch,
  SwitchButton, TakeawayBox, Ticket, Timer, Tools, TrendCharts, Trophy, Unlock,
  Upload, User, UserFilled, Van, VideoCamera, Warning
} from '@element-plus/icons-vue'
import { menuTree, menuCreate, menuUpdate, menuDelete } from '@/api/system'
import { systemTypes } from '@/api/base'
import { buildComponentTree, resolveMenuPath } from '@/router/menuComponents'

const confirmDrawer = ref(null)

// 图标名(kebab) → 图标组件映射
const iconMap = {
  money: Money, 'refresh-left': RefreshLeft,
  shop: Shop, peoples: Avatar, 'tree-table': Grid, component: List,
  aim: Aim, avatar: Avatar, bell: Bell, bicycle: Bicycle, box: Box, brush: Brush,
  calendar: Calendar, 'circle-check': CircleCheck, 'circle-close': CircleClose,
  clock: Clock, collection: Collection, 'collection-tag': CollectionTag,
  connection: Connection, coordinate: Coordinate, cpu: Cpu,
  'data-analysis': DataAnalysis, 'data-board': DataBoard, dashboard: DataBoard,
  delete: Delete, document: Document, download: Download, edit: Edit,
  files: Files, folder: Folder, 'full-screen': FullScreen, goods: Goods,
  grid: Grid, guide: Guide, headset: Headset, histogram: Histogram,
  'home-filled': HomeFilled, 'info-filled': InfoFilled, key: Key, link: Link,
  list: List, lock: Lock, location: Location, 'magic-stick': MagicStick,
  medal: Medal, menu: Menu, message: Message, microphone: Microphone,
  monitor: Monitor, 'office-building': OfficeBuilding, operation: Operation,
  'pie-chart': PieChart, picture: Picture, plus: Plus, postcard: Postcard,
  'price-tag': PriceTag, promotion: Promotion, rank: Rank, refresh: Refresh,
  search: Search, sell: Sell, 'set-up': SetUp, setting: Setting, share: Share,
  ship: Ship, 'shopping-cart': ShoppingCart, star: Star, switch: Switch,
  'switch-button': SwitchButton, 'takeaway-box': TakeawayBox, ticket: Ticket,
  timer: Timer, tools: Tools, 'trend-charts': TrendCharts, trophy: Trophy,
  unlock: Unlock, upload: Upload, user: User, 'user-filled': UserFilled,
  van: Van, 'video-camera': VideoCamera, warning: Warning
}

const componentTreeData = buildComponentTree()

// 树节点筛选：匹配标签或值中包含输入文本的节点（目录和文件都匹配）
function filterComponentNode(value, data) {
  if (!value) return true
  const v = value.toLowerCase()
  const text = (data.label || '').toLowerCase()
  const val = (data.value || '').toLowerCase()
  return text.includes(v) || val.includes(v)
}

// ── 常用图标 ──
const iconOptions = [
  'shop', 'peoples', 'tree-table', 'component',
  'dashboard', 'setting', 'user', 'user-filled', 'avatar', 'list', 'grid',
  'menu', 'edit', 'delete', 'plus', 'search', 'refresh', 'upload', 'download',
  'link', 'share', 'message', 'bell', 'clock', 'timer', 'calendar', 'star',
  'folder', 'document', 'files', 'data-board', 'data-analysis', 'pie-chart',
  'histogram', 'trend-charts', 'office-building', 'home-filled', 'location',
  'monitor', 'cpu', 'connection', 'set-up', 'operation', 'guide', 'tools',
  'key', 'lock', 'unlock', 'warning', 'info-filled', 'circle-check',
  'circle-close', 'promotion', 'sell', 'ticket', 'collection', 'collection-tag',
  'price-tag', 'shopping-cart', 'goods', 'postcard', 'picture', 'video-camera',
  'headset', 'microphone', 'switch', 'switch-button', 'full-screen', 'rank',
  'aim', 'medal', 'trophy', 'magic-stick', 'brush', 'coordinate',
  'box', 'takeaway-box', 'ship', 'bicycle', 'truck', 'van',
]

const TYPE_MAP = { catalog: '目录', menu: '菜单', button: '按钮' }
const TAG_MAP  = { catalog: '', menu: 'success', button: 'warning' }

const flat = ref([])
const { filteredList, search } = useListSearch(flat, ['title', 'name', 'path', 'permission', 'component'], { tree: true })
const loading = ref(false)
const dlg = ref(false)
const submitting = ref(false)
const form = reactive({ parent_id: 0, type: 'menu', sort: 0, hidden: false, keep_alive: false })
const apiRuleList = ref([])
const systemTypesList = ref([])
const currentSystemType = ref(0) // 默认选中"平台"，加载后覆盖

// ── 父菜单树形数据（编辑时自动禁用自身及所有子孙节点，防止循环引用）──
const parentTreeData = computed(() => {
  // 收集需要禁用的节点 ID（当前编辑菜单及其所有子孙）
  const excludeIds = new Set()
  if (form.id) {
    const findAndCollect = (nodes) => {
      for (const n of nodes) {
        if (n.id === form.id) {
          const gather = (node) => { excludeIds.add(node.id); node.children?.forEach(gather) }
          gather(n)
          return true
        }
        if (n.children && findAndCollect(n.children)) return true
      }
      return false
    }
    findAndCollect(flat.value)
  }

  // 克隆树并标记 disabled
  const clone = (nodes) => nodes.map(n => ({
    ...n,
    disabled: excludeIds.has(n.id),
    children: n.children ? clone(n.children) : undefined
  }))
  return clone(flat.value)
})

function typeLabel(t) { return TYPE_MAP[t] || t }
function tagType(t)   { return TAG_MAP[t] || '' }

// 系统类型名称映射
const systemTypeName = computed(() => {
  const m = {}
  systemTypesList.value.forEach(st => { m[st.system_type] = st.name })
  return m
})

async function loadSystemTypes() {
  try {
    const { data } = await systemTypes()
    systemTypesList.value = data || []
    // 默认选中第一个
    if (systemTypesList.value.length > 0) {
      currentSystemType.value = systemTypesList.value[0].system_type
      load()
    }
  } catch (_) { /* ignore */ }
}

function addApiRule() {
  apiRuleList.value.push({ path: '/private/v1/', method: 'GET' })
}

function removeApiRule(i) {
  apiRuleList.value.splice(i, 1)
}

function resetSystemType() {
  const initial = systemTypesList.value[0]?.system_type
  if (initial == null || currentSystemType.value === initial) return
  currentSystemType.value = initial
  load()
}

async function load() {
  loading.value = true
  try {
    const { data } = await menuTree({ system_type: currentSystemType.value })
    flat.value = data.list || []
  } finally { loading.value = false }
}

function open(row) {
  if (row) {
    Object.assign(form, row, { component: resolveMenuPath(row.component) })
    try { apiRuleList.value = row.api_rules ? JSON.parse(row.api_rules) : [] } catch (_) { apiRuleList.value = [] }
  } else {
    Object.assign(form, {
      id: undefined, parent_id: 0, type: 'menu', sort: 0, hidden: false, keep_alive: false,
      title: '', name: '', path: '', component: '', permission: '', redirect: '', icon: '',
      system_type: currentSystemType.value || 0
    })
    apiRuleList.value = []
  }
  dlg.value = true
}

async function submit() {
  if (submitting.value) return
  if (apiRuleList.value.some(rule => !rule.path?.startsWith('/private/v1/') || rule.path === '/private/v1/')) {
    ElMessage.warning('鉴权接口路径必须以 /private/v1/ 开头，并填写具体路由')
    return
  }
  // tree-select 清空后 parent_id 为 undefined，视为顶级
  if (form.parent_id == null) form.parent_id = 0
  submitting.value = true
  try {
    if (form.id) {
      await menuUpdate({ ...form, api_rules: JSON.stringify(apiRuleList.value) })
      ElMessage.success('编辑成功')
    } else {
      await menuCreate({ ...form, api_rules: JSON.stringify(apiRuleList.value) })
      ElMessage.success('新增成功')
    }
    dlg.value = false
    load()
  } catch {
    // 请求拦截器提示错误，保留表单供重试。
  } finally { submitting.value = false }
}

function del(row) {
  confirmDrawer.value.open({
    title: '删除菜单',
    message: `确定删除菜单「${row.title || row.name}」吗？所有下级菜单和按钮也将删除。`,
    async confirm() {
      await menuDelete(row.id)
      ElMessage.success('删除成功')
      load()
    }
  })
}

loadSystemTypes()
</script>

<style scoped>
.component-picker { display: flex; gap: 10px; width: 100%; }
.manual-path { width: 36%; }
@media(max-width: 540px) {
  .component-picker { flex-direction: column; }
  .manual-path { width: 100%; }
}
</style>
