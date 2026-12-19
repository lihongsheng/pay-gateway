<template>
  <button type="button" class="icon-button" :title="label" :aria-label="label" @click="toggle">
    <el-icon><Sunny v-if="isDark" /><Moon v-else /></el-icon>
  </button>
</template>

<script setup>
import { computed } from 'vue'
import { Sunny, Moon } from '@element-plus/icons-vue'
import { useDarkMode } from '@/composables/useDarkMode'
const { isDark, toggle } = useDarkMode()
const label = computed(() => isDark.value ? '切换到浅色模式' : '切换到暗色模式')
</script>
