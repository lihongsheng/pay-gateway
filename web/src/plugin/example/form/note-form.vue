<template>
  <ActionDrawer v-model="open" title="新增笔记" :loading="saving" @submit="save">
    <el-form label-position="top" @submit.prevent="save">
      <el-form-item label="标题" required>
        <el-input v-model="title" placeholder="请输入笔记标题" />
      </el-form-item>
      <el-form-item label="内容">
        <el-input v-model="content" type="textarea" :rows="8" placeholder="留空时使用标题作为内容" />
      </el-form-item>
    </el-form>
  </ActionDrawer>
</template>

<script setup>
import { ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import ActionDrawer from '@/components/ActionDrawer.vue'
import { noteCreate } from '../api/note'

const open = defineModel({ type: Boolean, required: true })
const emit = defineEmits(['saved'])
const title = ref('')
const content = ref('')
const saving = ref(false)

watch(open, visible => {
  if (visible) title.value = content.value = ''
})

async function save() {
  if (saving.value) return
  if (!title.value.trim()) return ElMessage.warning('请输入笔记标题')
  saving.value = true
  try {
    await noteCreate({ title: title.value.trim(), content: content.value.trim() || title.value.trim() })
    open.value = false
    ElMessage.success('新增成功')
    emit('saved')
  } catch {
    // 请求拦截器提示错误，保留笔记供重试。
  } finally {
    saving.value = false
  }
}
</script>
