<template>
  <ActionDrawer v-model="visible" :title="action.title" width="400px" :loading="pending"
                :danger="action.danger" :submit-text="action.label" @submit="run">
    <div class="confirmation" :class="{ destructive: action.danger }">
      <el-icon><Warning /></el-icon>
      <p>{{ action.message }}</p>
    </div>
  </ActionDrawer>
</template>

<script setup>
import { ref, shallowRef } from 'vue'
import { Warning } from '@element-plus/icons-vue'
import ActionDrawer from './ActionDrawer.vue'

const action = shallowRef({ title: '' })
const visible = ref(false)
const pending = ref(false)

function open(options) {
  if (pending.value) return
  action.value = { danger: true, label: '删除', ...options }
  visible.value = true
}

async function run() {
  if (pending.value) return
  pending.value = true
  try {
    await action.value.confirm()
    visible.value = false
  } catch {
    // 请求拦截器已提示错误，保留抽屉供重试。
  } finally {
    pending.value = false
  }
}

defineExpose({ open })
</script>

<style scoped>
.confirmation { display:flex; align-items:flex-start; gap:12px; line-height:1.8; overflow-wrap:anywhere; }
.confirmation .el-icon { flex:none; color:var(--el-color-primary); font-size:22px; margin-top:2px; }
.destructive .el-icon { color:var(--el-color-danger); }
</style>
