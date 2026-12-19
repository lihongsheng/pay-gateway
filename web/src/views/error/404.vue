<template>
  <main class="standalone">
    <ThemeToggle />
    <el-result icon="warning" title="404" sub-title="页面不存在">
      <template #extra><el-button type="primary" @click="$router.replace('/')">返回首页</el-button></template>
    </el-result>
  </main>
</template>

<script setup>
import ThemeToggle from '@/components/ThemeToggle.vue'
</script>
