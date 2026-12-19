<template>
  <div class="stats">
    <el-card v-for="stat in items" :key="stat.label" shadow="never">
      <div class="metric">
        <div>
          <span>{{ stat.label }}</span>
          <strong>{{ stat.value }}</strong>
          <small v-if="stat.trend != null">
            <span :class="{ up: stat.trend > 0, down: stat.trend < 0 }">
              {{ stat.trend > 0 ? '+' : '' }}{{ stat.trend }}%
            </span> 较昨日
          </small>
        </div>
        <el-icon :class="stat.icon" :size="22"><component :is="icons[stat.icon]" /></el-icon>
      </div>
    </el-card>
  </div>
</template>

<script setup>
import { Document, CreditCard, SuccessFilled, DataLine } from '@element-plus/icons-vue'

defineProps({ items: { type: Array, required: true } })
const icons = { Document, CreditCard, SuccessFilled, DataLine }
</script>

<style scoped>
.stats { display: grid; gap: 18px; grid-template-columns: repeat(4, minmax(0, 1fr)); }
.metric { display: flex; justify-content: space-between; gap: 8px; color: var(--muted); }
.metric strong { display: block; margin: 8px 0; font-size: 25px; color: var(--ink); overflow-wrap: anywhere; }
.metric small { font-size: 12px; }
.el-icon { flex: none; width: 40px; height: 40px; border-radius: 12px; color: var(--accent); background: color-mix(in srgb, currentColor 12%, transparent); }
.CreditCard { color: var(--warning); }
.SuccessFilled, .up { color: var(--positive); }
.down { color: var(--negative); }
@media (max-width: 1199px) { .stats { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 600px) { .stats { grid-template-columns: 1fr; gap: 12px; } }
</style>
