<template>
  <header class="overview">
    <h1>交易概览</h1>
    <div class="periods" aria-label="快捷日期">
      <button type="button" v-for="item in shortcuts" :key="item.text" :disabled="loading"
              :aria-pressed="matches(item.value())" @click="range = item.value()">{{ item.text }}</button>
    </div>
    <el-date-picker v-model="range" type="daterange" range-separator="至" :clearable="false"
                    :disabled="loading" :shortcuts="shortcuts" :default-time="dayBounds" />
    <el-button type="primary" :icon="Refresh" :loading="loading" @click="$emit('refresh')">刷新</el-button>
  </header>

  <section class="metrics" aria-label="核心指标">
    <el-card v-for="item in metrics" :key="item.name" shadow="never" :class="item.tone">
      <div class="label"><el-icon><component :is="item.icon" /></el-icon>{{ item.name }}</div>
      <strong>{{ item.value }}</strong>
      <svg v-if="item.tone === 'primary'" class="waves" viewBox="0 0 180 130" aria-hidden="true">
        <path v-for="i in 15" :key="i" :d="'M0 140 Q90 ' + (130 - i*4) + ' 118 65 T200 ' + (i*6 - 40)" />
      </svg>
    </el-card>
  </section>

  <section class="trends">
    <el-card v-for="chart in charts" :key="chart.name" shadow="never">
      <div class="heading"><h2><i :style="{ background: chart.color }" />{{ chart.name }}</h2>
        <span>{{ chart.unit }}</span>
      </div>
      <v-chart v-if="days.length" class="plot" :option="chart.option" autoresize />
      <div v-else class="plot empty">
        <el-icon :style="{ color: chart.color }"><component :is="chart.icon" /></el-icon>
        {{ loading ? '加载中…' : '所选时段暂无交易数据' }}
      </div>
    </el-card>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { Refresh, Wallet, Document, CreditCard, Aim, TrendCharts, Histogram } from '@element-plus/icons-vue'
import VChart from 'vue-echarts'
import { use, graphic } from 'echarts/core'
import { CanvasRenderer } from 'echarts/renderers'
import { LineChart, BarChart } from 'echarts/charts'
import { GridComponent, TooltipComponent, DataZoomComponent } from 'echarts/components'
import { useDarkMode } from '@/composables/useDarkMode'

use([CanvasRenderer, LineChart, BarChart, GridComponent, TooltipComponent, DataZoomComponent])
const { isDark } = useDarkMode()
const props = defineProps({ rows: Array, requests: Number, loading: Boolean, shortcuts: Array })
const range = defineModel({ type: Array, required: true })
defineEmits(['refresh'])
const dayBounds = [new Date(2000, 0, 1), new Date(2000, 0, 1, 23, 59, 59)]
const matches = dates => dates.every((date, i) => date.toDateString() === range.value[i].toDateString())

const number = value => value.toLocaleString('zh-CN')
const money = value => '¥ ' + (value / 100).toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
const metrics = computed(() => {
  const sum = key => props.rows.reduce((total, row) => total + Number(row[key] || 0), 0)
  const orders = sum('total_order')
  return [
    { name: '支付成功金额', value: money(sum('success_amount')), icon: Wallet, tone: 'primary' },
    { name: '总请求单数', value: number(props.requests), icon: Document, tone: 'blue' },
    { name: '渠道支付笔数', value: number(orders), icon: CreditCard, tone: 'purple' },
    { name: '渠道支付成功率', value: orders ? (sum('success_order') * 100 / orders).toFixed(2) + '%' : '0%', icon: Aim, tone: 'green' }
  ]
})
const days = computed(() => {
  const map = new Map()
  for (const row of props.rows) {
    const date = row.statistic_date
    const day = map.get(date) || { date, amount: 0, count: 0 }
    day.amount += Number(row.success_amount || 0)
    day.count += Number(row.success_order || 0)
    map.set(date, day)
  }
  return [...map.values()].sort((a, b) => String(a.date).localeCompare(String(b.date)))
})
const charts = computed(() => {
  const dark = isDark.value
  const muted = dark ? '#a3b2cb' : '#67758d'
  const line = dark ? '#334056' : '#e4e9f1'
  return [true, false].map(amount => {
    const color = amount ? (dark ? '#88acff' : '#3966f5') : (dark ? '#4ddbc3' : '#10ad96')
    const name = amount ? '成功支付金额趋势' : '成功支付笔数趋势'
    const gradient = new graphic.LinearGradient(0, 0, 0, 1, [
      { offset: 0, color: color + (amount ? '65' : 'ff') },
      { offset: 1, color: color + (amount ? '02' : '80') }
    ])
    return { name, color, unit: amount ? '元' : '笔', icon: amount ? TrendCharts : Histogram,
      option: {
        color: [color],
        grid: { left: 0, right: 16, top: 14, bottom: 42, containLabel: true },
        tooltip: { trigger: 'axis', confine: true, renderMode: 'richText',
          backgroundColor: dark ? '#202b3e' : '#fff', borderColor: line,
          textStyle: { color: dark ? '#eff4ff' : '#18253e' },
          valueFormatter: value => amount ? money(value) : number(value) + ' 笔' },
        xAxis: { type: 'category', data: days.value.map(d => d.date),
          axisTick: { show: false }, axisLine: { lineStyle: { color: line } },
          axisLabel: { color: muted, hideOverlap: true, formatter: v => v.replace(/^\d{4}-/, '').split('T')[0] } },
        yAxis: { type: 'value', minInterval: 1, splitNumber: 4,
          splitLine: { lineStyle: { color: line, type: 'dashed' } },
          axisLabel: { color: muted, formatter: value => number(amount ? value / 100 : value) } },
        dataZoom: [{ type: 'inside', zoomOnMouseWheel: 'ctrl' },
          { type: 'slider', bottom: 2, height: 16, borderColor: line, fillerColor: color + '20', showDetail: false, brushSelect: false }],
        series: [{ name, data: days.value.map(d => amount ? d.amount : d.count),
          ...(amount ? { type: 'line', smooth: 0.25, symbol: 'circle', symbolSize: 7,
            lineStyle: { width: 3 }, areaStyle: { color: gradient } }
            : { type: 'bar', barMaxWidth: 32, itemStyle: { borderRadius: [6, 6, 0, 0], color: gradient } }) }]
      }
    }
  })
})
</script>

<style scoped>
.overview, .periods, .label, .heading, h2 { display: flex; align-items: center; }
.overview { flex-wrap: wrap; gap: 12px; }
h1 { margin: 0 auto 0 0; color: var(--ink); font-size: 23px; }
.periods { padding: 3px; border: 1px solid var(--line); background: var(--surface); border-radius: 10px; }
.periods button { background: none; border: 0; color: var(--body); padding: 0 12px; height: 28px; border-radius: 7px; font: inherit; font-size: 13px; cursor: pointer; }
.periods button:hover, .periods button[aria-pressed=true] { color: var(--accent); background: var(--tint); }
.overview :deep(.el-date-editor) { flex: 0 1 272px; min-width: 0; }
.metrics, .trends { display: grid; gap: 18px; grid-template-columns: repeat(4, minmax(0, 1fr)); }
.trends { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.metrics .el-card { position: relative; container-type: inline-size; }
.label { gap: 10px; font-weight: 500; font-size: 14px; }
.label .el-icon, .empty .el-icon { color: var(--tone); background: color-mix(in srgb, currentColor 12%, transparent); width: 34px; height: 34px; border-radius: 11px; font-size: 19px; }
strong { position: relative; z-index: 1; display: block; margin-top: 14px; font-size: clamp(22px, 10cqw, 32px); color: var(--ink); font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
.blue { --tone: var(--accent); }
.purple { --tone: color-mix(in srgb, #9058ff 78%, var(--ink)); }
.green { --tone: var(--positive); }
.metrics .primary { --tone: white; color: white; border: none; background: linear-gradient(115deg, #2448cb, #4269ed 70%, #5484ff); }
.primary strong { color: white; }
.waves { position: absolute; height: 100%; bottom: 0; right: -12px; fill: none; stroke: #ffffff30; pointer-events: none; }
.heading { justify-content: space-between; margin-bottom: 18px; font-size: 13px; color: var(--muted); }
h2 { margin: 0; font-size: 16px; color: var(--ink); gap: 10px; }
i { height: 16px; width: 4px; border-radius: 4px; }
.plot { width: 100%; height: 252px; }
.empty { display: grid; place-items: center; align-content: center; gap: 12px; color: var(--muted); font-size: 13px; background: linear-gradient(transparent, var(--soft)); border-radius: 10px; }
.empty .el-icon { width: 52px; height: 52px; font-size: 26px; border-radius: 16px; }
@media (max-width: 1150px) {
  .metrics { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  h1 { width: 100%; }
}
@media (max-width: 1000px) { .trends { grid-template-columns: minmax(0, 1fr); } }
@media (max-width: 700px) {
  .periods { width: 100%; }
  .periods button { flex: 1; padding: 0; }
  .overview :deep(.el-date-editor) { flex: 1 1 190px; }
  .metrics { gap: 10px; }
  .metrics :deep(.el-card__body) { padding: 12px; }
  .label { gap: 6px; font-size: 12px; }
  .label .el-icon { width: 24px; height: 24px; font-size: 16px; border-radius: 7px; }
  strong { font-size: 19px; }
  .plot { height: 210px; }
}
</style>
