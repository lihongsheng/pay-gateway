<template>
  <div class="page-wrap">
    <SearchCard :placeholder="records ? '订单号 / 商户编号 / 应用编号' : '规则名称 / 商户编号 / 应用编号'" @search="search" />
    <el-card class="table-card" shadow="never">
      <div class="table-toolbar">
        <h2>{{ records ? '风控记录' : '风控策略' }}</h2>
        <div>
          <el-button v-permission="'risk:cases'" @click="switchView">{{ records ? '返回策略' : '风控记录' }}</el-button>
          <el-button v-if="!records" v-permission="'risk:save'" type="primary" :disabled="!meta" @click="edit(null)">新增规则</el-button>
        </div>
      </div>
      <el-table v-if="!records" v-loading="loading" :data="filtered" row-key="id">
        <el-table-column prop="name" label="规则名称" min-width="150" />
        <el-table-column prop="merchant" label="商户编号" min-width="140" />
        <el-table-column prop="app" label="应用编号" min-width="140" />
        <el-table-column label="执行引擎" width="128">
          <template #default="{ row }">{{ row.definition.engine }} / {{ row.definition.engineVersion }}</template>
        </el-table-column>
        <el-table-column label="命中处理" width="115">
          <template #default="{ row }">
            <el-tag :type="row.definition.action.type === 'deny' ? 'danger' : 'warning'">{{ row.definition.action.type === 'deny' ? '拒绝交易' : '人工复核' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="definition.action.reason" min-width="150" label="命中原因" />
        <el-table-column label="状态" width="90">
          <template #default="{ row }"><el-tag :type="row.enabled ? 'success' : 'info'">{{ row.enabled ? '已启用' : '已停用' }}</el-tag></template>
        </el-table-column>
        <el-table-column label="操作" width="140" fixed="right">
          <template #default="{ row }">
            <el-button v-permission="'risk:save'" link type="primary" :disabled="row.enabled" @click="edit(row)">编辑</el-button>
            <el-button v-permission="'risk:toggle'" link :type="row.enabled ? 'danger' : 'primary'" @click="change(row)">{{ row.enabled ? '停用' : '启用' }}</el-button>
          </template>
        </el-table-column>
      </el-table>
      <template v-else>
        <el-table v-loading="loading" :data="cases" row-key="id">
          <el-table-column prop="orderNo" label="订单号" min-width="165" />
          <el-table-column prop="merchant" label="商户编号" min-width="135" />
          <el-table-column prop="app" label="应用编号" min-width="135" />
          <el-table-column label="金额（最小单位）" width="155">
            <template #default="{ row }">{{ row.amountMinor }} {{ row.currency }}</template>
          </el-table-column>
          <el-table-column prop="reason" label="命中原因" min-width="150" />
          <el-table-column label="状态" width="112"><template #default="{ row }">{{ statuses[row.status] }}</template></el-table-column>
          <el-table-column label="时间" width="175"><template #default="{ row }">{{ new Date(row.createdAt).toLocaleString() }}</template></el-table-column>
          <el-table-column label="操作" fixed="right" width="106">
            <template #default="{ row }"><el-button link type="primary" @click="selected = row; detail = true">查看记录</el-button></template>
          </el-table-column>
        </el-table>
        <el-pagination v-model:current-page="page" :total="total" :page-size="20" layout="total, prev, pager, next" @current-change="load" />
      </template>
    </el-card>
    <Policy v-if="editing" v-model="editing" :row="selected" :meta="meta" @saved="load" />
    <ActionDrawer v-if="detail" v-model="detail" title="风控记录" readonly>
      <el-descriptions border :column="1">
        <el-descriptions-item label="订单号">{{ selected.orderNo }}</el-descriptions-item>
        <el-descriptions-item label="商户 / 应用">{{ selected.merchant }} / {{ selected.app }}</el-descriptions-item>
        <el-descriptions-item label="账单国家">{{ selected.country || '未提供' }}</el-descriptions-item>
        <el-descriptions-item label="设备">{{ selected.device || '未提供' }}</el-descriptions-item>
        <el-descriptions-item label="最小单位金额">{{ selected.amountMinor }} {{ selected.currency }}</el-descriptions-item>
        <el-descriptions-item label="原因">{{ selected.reason }}</el-descriptions-item>
        <el-descriptions-item label="处理状态">{{ statuses[selected.status] }}</el-descriptions-item>
        <el-descriptions-item v-if="selected.reviewer" label="复核人 ID">{{ selected.reviewer }}</el-descriptions-item>
      </el-descriptions>
      <el-divider content-position="left">执行明细</el-divider>
      <el-table :data="selected.decision.results">
        <el-table-column prop="ruleNo" label="规则版本" />
        <el-table-column prop="engine" label="引擎" />
        <el-table-column prop="status" label="结果" />
        <el-table-column prop="action.reason" label="命中原因" />
      </el-table>
      <div v-if="selected.status === 'pending'" v-permission="'risk:review'" class="review">
        <el-button type="danger" plain @click="review('rejected')">拒绝交易</el-button>
        <el-button type="primary" @click="review('approved')">通过复核</el-button>
      </div>
    </ActionDrawer>
  </div>
</template>
<script setup>
import { ref, computed, onMounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import SearchCard from '@/components/SearchCard.vue'
import ActionDrawer from '@/components/ActionDrawer.vue'
import Policy from '../form/policy.vue'
import * as api from '../api/risk'

const statuses = { pending: '待复核', superseded: '已被替代', approved: '已通过', rejected: '复核拒绝', denied: '规则拒绝' }
const records = ref(false), editing = ref(false), detail = ref(false), loading = ref(false)
const meta = ref(), selected = ref(), policies = ref([]), cases = ref([])
const keyword = ref(''), page = ref(1), total = ref(0)
const filtered = computed(() => policies.value.filter(p =>
  [p.name,p.merchant,p.app].some(v => v.includes(keyword.value))))
let generation = 0
async function load() {
  const id = ++generation
  loading.value = true
  try {
    if (records.value) {
      const result = await api.cases({ keyword: keyword.value, page: page.value })
      if (id === generation) { cases.value = result.rows; total.value = result.total }
    } else {
      const [config, rows] = await Promise.all([api.schema(), api.policies()])
      if (id === generation) { meta.value = config; policies.value = rows }
    }
  } catch (e) { ElMessage.error(e.message) }
  finally { if (id === generation) loading.value = false }
}
function search(value) { keyword.value = value; page.value = 1; load() }
function switchView() { records.value = !records.value; page.value = 1; load() }
function edit(row) { selected.value = row; editing.value = true }
async function confirm(message, submit) {
  try {
    await ElMessageBox.confirm(message, '确认操作', { type: 'warning' })
    await submit()
    ElMessage.success('操作成功')
    detail.value = false
    await load()
  } catch (e) { if (e?.message) ElMessage.error(e.message) }
}
function change(row) {
  confirm('确认' + (row.enabled ? '停用' : '启用') + '规则「' + row.name + '」？', () => api.toggle(row))
}
function review(status) {
  const row = selected.value
  confirm('订单 ' + row.orderNo + ' 确认' + statuses[status] + '？此操作不可撤销。', () => api.review(row.id, status))
}
onMounted(load)
</script>
<style scoped>
.review { display: flex; justify-content: flex-end; margin-top: 24px; }
.el-pagination { justify-content: flex-end; padding: 16px; }
</style>
