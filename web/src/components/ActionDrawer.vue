<template>
  <el-drawer v-model="open" :title="title" direction="rtl" :size="width" class="action-drawer"
             append-to-body destroy-on-close :show-close="!loading"
             :close-on-click-modal="false" :close-on-press-escape="!loading">
    <div ref="content" tabindex="-1" :aria-busy="loading" class="action-content">
      <slot />
    </div>
    <template #footer>
      <el-button :disabled="loading" @click="open = false">{{ readonly ? '关闭' : '取消' }}</el-button>
      <el-button v-if="!readonly" ref="submitButton" :type="danger ? 'danger' : 'primary'" :loading="loading"
                 @click="emit('submit')">{{ submitText }}</el-button>
    </template>
  </el-drawer>
</template>

<script setup>
import { ref, watch } from 'vue'

const open = defineModel({ type: Boolean, required: true })
const props = defineProps({
  title: { type: String, required: true },
  width: { type: String, default: '520px' },
  submitText: { type: String, default: '保存' },
  loading: Boolean,
  readonly: Boolean,
  danger: Boolean
})
const emit = defineEmits(['submit'])
const content = ref(null)
const submitButton = ref(null)

// 保存按钮进入 loading 时会失去焦点，避免下一次 Tab 跳到抽屉外。
watch(() => props.loading, loading => {
  if (!open.value || !content.value) return
  if (loading) {
    content.value.focus({ preventScroll: true })
    return
  }
  const invalid = content.value.querySelector('.is-error :is(input,textarea):not(:disabled)')
  if (invalid) invalid.focus()
  else submitButton.value?.$el.focus({ preventScroll: true })
}, { flush: 'post' })
</script>

<style scoped>
.action-content:focus { outline: none; }
</style>
