<template>
  <el-card shadow="never" class="search-card">
    <el-form inline class="search-form" role="search" @submit.prevent="submit">
      <el-form-item v-if="placeholder" label="关键字">
        <el-input v-model="keyword" :placeholder="placeholder" :prefix-icon="Search" clearable @clear="submit" />
      </el-form-item>
      <slot />
      <el-form-item class="search-actions">
        <el-button type="primary" native-type="submit">
          <el-icon><Search /></el-icon>搜索
        </el-button>
        <el-button @click="reset">重置</el-button>
      </el-form-item>
    </el-form>
  </el-card>
</template>

<script setup>
import { ref } from 'vue'
import { Search } from '@element-plus/icons-vue'

defineProps({ placeholder: String })
const emit = defineEmits(['search', 'reset'])
const keyword = ref('')

function submit() {
  emit('search', keyword.value.trim())
}

function reset() {
  keyword.value = ''
  // 先让页面恢复附加筛选项，再统一提交一次。
  emit('reset')
  submit()
}
</script>
