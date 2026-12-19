<!-- views/dashboard/system/index.vue -->
<template>
  <div class="page-wrap system-dashboard">
    <DashboardStats v-model="globalDateRange" :rows="rawData" :requests="totalRequests"
                    :shortcuts="shortcuts" :loading="refreshing" @refresh="refreshAllData" />

    <!-- 图表区域 - 第二行 (商户应用对比) -->
    <el-row :gutter="20" class="chart-row">
      <el-col :span="24">
        <el-card shadow="never" class="chart-card">
          <template #header>
            <div class="card-header">
              <span class="title">商户交易数据</span>
              <div class="header-controls">
                <!-- 商户选择（远程搜索） -->
                <el-select
                  v-model="merchantSearch.mchNo"
                  placeholder="选择商户"
                  filterable
                  remote
                  :remote-method="searchMerchantRemote"
                  :loading="merchantSearchLoading"
                  clearable
                  size="small"
                  style="width: 200px"
                >
                  <el-option
                    v-for="item in merchantOptions"
                    :key="item.mch_no"
                    :label="item.mch_name"
                    :value="item.mch_no"
                  />
                </el-select>
                <el-date-picker
                  v-model="merchantSearch.dateRange"
                  type="daterange"
                  range-separator="至"
                  start-placeholder="开始日期"
                  end-placeholder="结束日期"
                  size="small"
                  style="width: 264px" :clearable="false"
                />
                <el-button type="primary" size="small" @click="searchMerchantData" :loading="merchantLoading">
                  <el-icon><Search /></el-icon>查询
                </el-button>
                <el-radio-group v-model="merchantChartType" size="small">
                  <el-radio-button value="amount">支付金额</el-radio-button>
                  <el-radio-button value="count">支付笔数</el-radio-button>
                </el-radio-group>
              </div>
            </div>
          </template>
          <div class="chart-container">
            <div v-if="!merchantRawData.length" class="chart-empty">{{ merchantLoading ? '加载中…' : '所选时段暂无交易数据' }}</div>
            <v-chart v-else class="chart" :theme="isDark ? 'dark' : undefined" :option="merchantChartOption" autoresize />
          </div>
        </el-card>
      </el-col>
    </el-row>

    <!-- 数据表格 - 带高级搜索 -->
    <SearchCard @search="searchFirstPage" @reset="resetTableSearch">
      <!-- 商户选择（远程搜索） -->
      <el-form-item label="商户">
        <el-select
          v-model="tableSearch.mchNo"
          placeholder="请选择商户"
          filterable
          remote
          :remote-method="searchMerchantRemote"
          :loading="merchantSearchLoading"
          clearable
          style="width: 200px"
          @change="handleMchChange"
        >
          <el-option
            v-for="item in merchantOptions"
            :key="item.mch_no"
            :label="item.mch_name"
            :value="item.mch_no"
          />
        </el-select>
      </el-form-item>

      <!-- 应用选择（远程搜索，依赖商户） -->
      <el-form-item label="应用">
        <el-select
          v-model="tableSearch.appNo"
          placeholder="请选择应用"
          filterable
          remote
          :remote-method="searchAppRemote"
          :loading="appSearchLoading"
          clearable
          style="width: 200px"
          :disabled="!tableSearch.mchNo"
          @change="handleAppChange"
        >
          <el-option
            v-for="item in appOptions"
            :key="item.app_no"
            :label="item.app_name"
            :value="item.app_no"
          />
        </el-select>
      </el-form-item>

      <!-- 支付账户（修复渲染） -->
      <el-form-item label="支付账户">
        <el-select
          v-model="tableSearch.accountNo"
          placeholder="请选择支付账户"
          filterable
          clearable
          style="width: 200px"
          :disabled="!tableSearch.appNo"
        >
          <el-option
            v-for="item in accountOptions"
            :key="item.account_no"
            :label="item.name"
            :value="item.account_no"
          />
        </el-select>
      </el-form-item>

      <el-form-item label="日期范围">
        <el-date-picker
          v-model="tableSearch.dateRange"
          type="daterange"
          range-separator="至"
          start-placeholder="开始日期"
          end-placeholder="结束日期"
          style="width: 240px"
        />
      </el-form-item>

    </SearchCard>
    <el-card shadow="never" class="table-card">
      <div class="table-toolbar"><h2>交易明细</h2></div>
      <el-table :data="tableData" style="width: 100%" v-loading="tableLoading">
        <el-table-column prop="statistic_date" label="日期" width="120" />
        <el-table-column prop="mch_name" label="商户名称" min-width="150">
          <template #default="{ row }">
            <el-tag size="small" v-if="row.mch_name">{{ row.mch_name }}</el-tag>
            <span v-else class="text-muted">-</span>
          </template>
        </el-table-column>
        <el-table-column prop="app_name" label="应用名称" min-width="150">
          <template #default="{ row }">
            <el-tag size="small" type="info" v-if="row.app_name">{{ row.app_name }}</el-tag>
            <span v-else class="text-muted">-</span>
          </template>
        </el-table-column>
        <el-table-column prop="account_name" label="支付账户" min-width="150">
          <template #default="{ row }">
            <span v-if="row.account_name">{{ row.account_name }}</span>
            <span v-else class="text-muted">-</span>
          </template>
        </el-table-column>
        <el-table-column prop="total_order" label="总订单数" width="120" align="right">
          <template #default="{ row }">
            {{ formatNumber(row.total_order) }}
          </template>
        </el-table-column>
        <el-table-column prop="success_order" label="成功笔数" width="120" align="right">
          <template #default="{ row }">
            <span class="success-text">{{ formatNumber(row.success_order) }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="success_rate" label="成功率" width="100" align="center">
          <template #default="{ row }">
            <el-progress
              :percentage="parseFloat(row.success_rate)"
              :color="getRateColor(row.success_rate)"
              :stroke-width="8"
              :show-text="false"
              style="width: 60px; display: inline-block"
            />
            <span class="rate-text">{{ row.success_rate }}%</span>
          </template>
        </el-table-column>
        <el-table-column prop="total_amount" label="总金额(元)" width="130" align="right">
          <template #default="{ row }">
            ¥ {{ formatAmount(row.total_amount) }}
          </template>
        </el-table-column>
        <el-table-column prop="success_amount" label="成功金额(元)" width="130" align="right">
          <template #default="{ row }">
            <span class="success-text">¥ {{ formatAmount(row.success_amount) }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="refund_amount" label="退款金额(元)" width="130" align="right">
          <template #default="{ row }">
            <span class="refund-text">¥ {{ formatAmount(row.refund_amount) }}</span>
          </template>
        </el-table-column>
      </el-table>

      <div class="pagination-wrap">
        <el-pagination
          v-model:current-page="currentPage"
          v-model:page-size="pageSize"
          :page-sizes="[10, 20, 50, 100]"
          :total="total"
          layout="total, sizes, prev, pager, next, jumper"
          @size-change="handleSizeChange"
          @current-change="handleCurrentChange"
        />
      </div>
    </el-card>
  </div>
</template>

<script setup>
import SearchCard from '@/components/SearchCard.vue'
import { ref, computed, onMounted, watch } from 'vue'
import { ElMessage } from 'element-plus'
import DashboardStats from '../../components/dashboard-stats.vue'
import { Search } from '@element-plus/icons-vue'
import VChart from 'vue-echarts'
import { useDarkMode } from '@/composables/useDarkMode'
import { use } from 'echarts/core'
import { CanvasRenderer } from 'echarts/renderers'
import { LineChart } from 'echarts/charts'
import {
  GridComponent,
  TooltipComponent,
  LegendComponent,
  DataZoomComponent
} from 'echarts/components'
import { dashboardIndex, dashboardMchIndex, dashboardTotalRequest, dashboardSearch, appList, accountList } from '@/plugin/payment/api/payment'
import { mchList } from '@/plugin/mch/api/merchant'

// 注册 ECharts 组件
use([
  CanvasRenderer,
  LineChart,
  GridComponent,
  TooltipComponent,
  LegendComponent,
  DataZoomComponent
])

// 全局日期范围
const { isDark } = useDarkMode()
const globalDateRange = ref(getLast7Days())
const refreshing = ref(false)
const rawData = ref([])

// 统计数据
const totalRequests = ref(0)

// 商户相关（远程搜索）
const merchantOptions = ref([])
const merchantSearchLoading = ref(false)
const merchantSearch = ref({
  mchNo: '',
  dateRange: getLast7Days()
})
const merchantLoading = ref(false)
const merchantRawData = ref([])
const merchantChartType = ref('amount')

// 表格搜索条件
const tableSearch = ref({
  mchNo: '',
  appNo: '',
  accountNo: '',
  dateRange: getLast7Days()
})

// 应用相关（远程搜索）
const appOptions = ref([])
const appSearchLoading = ref(false)

// 账户相关（静态加载）
const accountOptions = ref([])
const accountLoading = ref(false)

// 表格数据
const tableData = ref([])
const tableLoading = ref(false)
const currentPage = ref(1)
const pageSize = ref(10)
const total = ref(0)

const shortcuts = [
  { text: '最近7天', value: () => getLast7Days() },
  { text: '最近30天', value: () => getLast30Days() },
  { text: '本月', value: () => [new Date(new Date().getFullYear(), new Date().getMonth(), 1), new Date()] },
  { text: '上月', value: () => [new Date(new Date().getFullYear(), new Date().getMonth() - 1, 1), new Date(new Date().getFullYear(), new Date().getMonth(), 0, 23, 59, 59)] }
]

// 图表选项
const merchantChartOption = ref({
  backgroundColor: 'transparent',
  tooltip: {
    trigger: 'axis',
    formatter: function (params) {
      if (!params || params.length === 0) return ''
      let result = params[0].name + '<br/>'
      params.forEach(p => {
        const value = merchantChartType.value === 'amount'
          ? `¥ ${formatAmount(p.value)}`
          : `${p.value} 笔`
        result += `${p.marker} ${p.seriesName}: ${value}<br/>`
      })
      return result
    }
  },
  legend: {
    data: [],
    bottom: 0,
    type: 'scroll',
    pageIconColor: '#409EFF',
    pageTextStyle: { color: '#606266' }
  },
  grid: { left: '3%', right: '4%', bottom: 78, top: 40, containLabel: true },
  xAxis: {
    type: 'category',
    data: [],
    axisLabel: { hideOverlap: true }
  },
  yAxis: {
    type: 'value',
    name: computed(() => merchantChartType.value === 'amount' ? '金额(元)' : '笔数'),
    axisLabel: {
      formatter: (value) => merchantChartType.value === 'amount'
        ? '¥ ' + (value / 100).toFixed(2)
        : value
    },
    min: 0
  },
  series: [],
  dataZoom: [{ type: 'inside' }, { type: 'slider', bottom: 32, height: 16 }]
})

// 工具函数
function getLast7Days() {
  const end = new Date()
  const start = new Date()
  start.setDate(start.getDate() - 6)
  start.setHours(0, 0, 0, 0)
  end.setHours(23, 59, 59, 999)
  return [start, end]
}

function getLast30Days() {
  const end = new Date()
  const start = new Date()
  start.setDate(start.getDate() - 29)
  start.setHours(0, 0, 0, 0)
  end.setHours(23, 59, 59, 999)
  return [start, end]
}

function formatDateTime(date) {
  if (!date) return ''
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  const hours = String(date.getHours()).padStart(2, '0')
  const minutes = String(date.getMinutes()).padStart(2, '0')
  const seconds = String(date.getSeconds()).padStart(2, '0')
  return `${year}-${month}-${day}T${hours}:${minutes}:${seconds}Z`
}

const formatNumber = (num) => {
  if (!num && num !== 0) return '0'
  return num.toLocaleString()
}

const formatAmount = (amount) => {
  if (!amount && amount !== 0) return '0.00'
  return (amount / 100).toFixed(2)
}

const getRateColor = (rate) => {
  const numRate = parseFloat(rate)
  if (numRate >= 99) return '#67C23A'
  if (numRate >= 95) return '#409EFF'
  if (numRate >= 90) return '#E6A23C'
  return '#F56C6C'
}

// 商户远程搜索方法
const searchMerchantRemote = async (query) => {
  if (query !== '') {
    merchantSearchLoading.value = true
    try {
      const res = await mchList({
        mch_name: query,
        page: 1,
        page_size: 20
      })
      if (res.code === 0) {
        merchantOptions.value = res.data?.list || []
      }
    } catch (error) {
      console.error('搜索商户失败:', error)
      ElMessage.error('搜索商户失败')
    } finally {
      merchantSearchLoading.value = false
    }
  } else {
    merchantOptions.value = []
  }
}

// 应用远程搜索方法
const searchAppRemote = async (query) => {
  if (!tableSearch.value.mchNo) return
  if (query !== '') {
    appSearchLoading.value = true
    try {
      const res = await appList({
        mch_no: tableSearch.value.mchNo,
        app_name: query,
        page: 1,
        page_size: 20
      })
      if (res.code === 0) {
        appOptions.value = res.data.list || []
      }
    } catch (error) {
      console.error('搜索应用失败:', error)
      ElMessage.error('搜索应用失败')
    } finally {
      appSearchLoading.value = false
    }
  } else {
    appOptions.value = []
  }
}

// 处理商户变化（清空关联的应用和账户）
const handleMchChange = (mchNo) => {
  tableSearch.value.appNo = ''
  tableSearch.value.accountNo = ''
  appOptions.value = []
  accountOptions.value = []
}

// 处理应用变化（加载账户列表）
const handleAppChange = async (appNo) => {
  tableSearch.value.accountNo = ''
  if (!appNo || !tableSearch.value.mchNo) {
    accountOptions.value = []
    return
  }
  accountLoading.value = true
  try {
    const res = await accountList({
      mch_no: tableSearch.value.mchNo,
      app_no: appNo,
      page: 1,
      page_size: 100
    })
    if (res.code === 0) {
      accountOptions.value = res.data || []
    }
  } catch (error) {
    console.error('获取账户列表失败:', error)
    ElMessage.error('获取账户列表失败')
  } finally {
    accountLoading.value = false
  }
}

// 刷新所有数据
const refreshAllData = async () => {
  refreshing.value = true
  try {
    await fetchSystemData()
    if (merchantSearch.value.mchNo) {
      await searchMerchantData()
    }
    await searchTableData()
  } catch (error) {
    console.error('数据刷新失败:', error)
    ElMessage.error('数据刷新失败')
  } finally {
    refreshing.value = false
  }
}

// 查询商户图表数据
const searchMerchantData = async () => {
  if (!merchantSearch.value.mchNo) {
    merchantRawData.value = []
    updateMerchantChart()
    return
  }
  merchantLoading.value = true
  try {
    const params = {
      mch_no: merchantSearch.value.mchNo,
      start_time: formatDateTime(merchantSearch.value.dateRange[0]),
      end_time: formatDateTime(merchantSearch.value.dateRange[1])
    }
    const res = await dashboardMchIndex(params)
    if (res.code === 0) {
      merchantRawData.value = res.data || []
      updateMerchantChart()
    }
  } catch (error) {
    console.error('获取商户数据失败:', error)
    ElMessage.error('获取商户数据失败')
  } finally {
    merchantLoading.value = false
  }
}

// 查询表格数据
const searchTableData = async () => {
  tableLoading.value = true
  try {
    const params = {
      mch_no: tableSearch.value.mchNo || undefined,
      app_no: tableSearch.value.appNo || undefined,
      account_no: tableSearch.value.accountNo || undefined,
      start_time: tableSearch.value.dateRange ? formatDateTime(tableSearch.value.dateRange[0]) : formatDateTime(globalDateRange.value[0]),
      end_time: tableSearch.value.dateRange ? formatDateTime(tableSearch.value.dateRange[1]) : formatDateTime(globalDateRange.value[1]),
      page: currentPage.value,
      page_size: pageSize.value
    }
    const res = await dashboardSearch(params)
    if (res.code === 0) {
      const list = Array.isArray(res.data) ? res.data : (res.data?.list || [])
      tableData.value = list.map(item => ({
        ...item,
        success_rate: item.total_order
          ? ((item.success_order / item.total_order) * 100).toFixed(2)
          : 0
      }))
      total.value = list.length
    }
  } catch (error) {
    console.error('获取表格数据失败:', error)
    ElMessage.error('获取表格数据失败')
  } finally {
    tableLoading.value = false
  }
}

// 重置表格搜索
const searchFirstPage = () => {
  currentPage.value = 1
  searchTableData()
}

const resetTableSearch = () => {
  tableSearch.value = {
    mchNo: '',
    appNo: '',
    accountNo: '',
    dateRange: getLast7Days()
  }
  appOptions.value = []
  accountOptions.value = []
}

// 监听商户图表类型变化
watch(merchantChartType, () => {
  if (merchantRawData.value.length > 0) {
    updateMerchantChart()
  }
})

// 获取系统数据
const fetchSystemData = async () => {
  try {
    const params = {
      start_time: formatDateTime(globalDateRange.value[0]),
      end_time: formatDateTime(globalDateRange.value[1])
    }
    const res = await dashboardIndex(params)
    const totalRequestRes = await dashboardTotalRequest(params)
    if (res.code === 0) {
      rawData.value = Array.isArray(res.data) ? res.data : []
      totalRequests.value = Number(totalRequestRes?.data || 0)
    }
  } catch (error) {
    console.error('获取系统数据失败:', error)
    throw error
  }
}

const updateMerchantChart = () => {
  const data = merchantRawData.value
  if (!data || data.length === 0) {
    merchantChartOption.value.xAxis.data = []
    merchantChartOption.value.series = []
    merchantChartOption.value.legend.data = []
    return
  }

  const appMap = new Map()
  const dateSet = new Set()

  data.forEach(item => {
    const date = item.statistic_date
    const appNo = item.app_no || 'default'
    const appName = item.app_name || appNo

    dateSet.add(date)

    if (!appMap.has(appNo)) {
      appMap.set(appNo, {
        name: appName,
        data: new Map()
      })
    }

    const appData = appMap.get(appNo)
    appData.data.set(date, {
      amount: item.success_amount || 0,
      count: item.success_order || 0
    })
  })

  const sortedDates = Array.from(dateSet).sort()
  const colors = ['#4674fa', '#10ad96', '#9668ed', '#ed9743', '#eb627e', '#309eca']

  const series = []
  let colorIndex = 0
  appMap.forEach((app) => {
    series.push({
      name: app.name,
      type: 'line',
      data: sortedDates.map(date => {
        const dayData = app.data.get(date)
        return merchantChartType.value === 'amount'
          ? (dayData?.amount || 0)
          : (dayData?.count || 0)
      }),
      smooth: true,
      symbol: 'circle',
      symbolSize: 6,
      itemStyle: { color: colors[colorIndex % colors.length] },
      lineStyle: { width: 2, color: colors[colorIndex % colors.length] }
    })
    colorIndex++
  })

  merchantChartOption.value.xAxis.data = sortedDates
  merchantChartOption.value.series = series
  merchantChartOption.value.legend.data = series.map(s => s.name)
  merchantChartOption.value.yAxis.name = merchantChartType.value === 'amount' ? '金额(元)' : '笔数'
}

// 分页处理
const handleSizeChange = (val) => {
  pageSize.value = val
  searchTableData()
}

const handleCurrentChange = (val) => {
  currentPage.value = val
  searchTableData()
}

// 监听全局日期变化
watch(globalDateRange, () => {
  refreshAllData()
}, { deep: true })

// 初始化
onMounted(async () => {
  try {
    const res = await mchList({ page: 1, page_size: 100 })
    if (res.code === 0) {
      merchantOptions.value = res.data.list || []
      if (merchantOptions.value.length > 0) {
        merchantSearch.value.mchNo = merchantOptions.value[0].mch_no
      }
    }
    await refreshAllData()
  } catch (error) {
    console.error('初始化数据失败:', error)
    ElMessage.error('初始化数据失败')
  }
})
</script>

<style scoped lang="scss">
.system-dashboard {

  .chart-card {
    :deep(.el-card__header) {
      padding: 12px 20px;
      border-bottom: 1px solid var(--line);
    }

    .card-header {
      display: flex;
      justify-content: space-between;
      align-items: center;
      flex-wrap: wrap;
      gap: 10px;

      .title {
        font-size: 16px;
        font-weight: 650;
        color: var(--ink);
      }

      .date-display {
        font-size: 13px;
        color: var(--muted);
      }

      .header-controls {
        display: flex;
        align-items: center;
        flex-wrap: wrap;
        gap: 10px;
      }
    }

    .chart-container {
      height: 300px;
      &:has(.chart-empty) { height: 160px; }

      .chart {
        width: 100%;
        height: 100%;
      }
    }
  }

  .table-card {
    .success-text {
      color: var(--positive);
      font-weight: 500;
    }

    .refund-text {
      color: var(--negative);
    }

    .text-muted {
      color: var(--muted);
    }

    .rate-text {
      margin-left: 4px;
      font-size: 12px;
    }

  }
}
.chart-empty { display: grid; place-items: center; height: 100%; color: var(--muted); background: var(--soft); border-radius: 10px; }
.header-controls { max-width: 100%; }
.header-controls :deep(.el-date-editor) { flex: 0 1 264px; min-width: 0; }
@media (max-width: 640px) {
  .chart-card :deep(.el-card__header) { padding: 16px; }
  .chart-card :deep(.el-date-editor) { min-width: 0; max-width: 100%; }
}
</style>
