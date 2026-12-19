<template>
  <div class="page-wrap">
    <SearchCard placeholder="标题 / 内容" @search="search" />
    <el-card shadow="never" class="table-card">
      <div class="table-toolbar">
        <h2>笔记管理</h2>
        <el-button v-permission="'example:add'" type="primary" @click="editing = true">
          <el-icon><Plus /></el-icon>新增笔记
        </el-button>
      </div>

      <el-table :data="filteredList" v-loading="loading">
        <el-table-column prop="id" label="ID" width="80" align="center" />
        <el-table-column prop="title" label="标题" min-width="200" show-overflow-tooltip />
        <el-table-column prop="content" label="内容" min-width="300" show-overflow-tooltip />
        <el-table-column label="操作" width="100" fixed="right">
          <template #default="s">
            <el-button v-permission="'example:del'" type="danger" link size="small" @click="del(s.row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
    <NoteForm v-model="editing" @saved="load" />
    <ConfirmDrawer ref="confirmDrawer" />
  </div>
</template>

<script setup>
import { ref } from 'vue'
import SearchCard from '@/components/SearchCard.vue'
import { useListSearch } from '@/composables/useListSearch'
import ConfirmDrawer from '@/components/ConfirmDrawer.vue'
import { ElMessage } from 'element-plus'
import { Plus } from '@element-plus/icons-vue'
import { noteList, noteDelete } from '../api/note'
import NoteForm from '../form/note-form.vue'

const editing = ref(false)

const confirmDrawer = ref(null)
const list = ref([])
const { filteredList, search } = useListSearch(list, ['title', 'content'])
const loading = ref(false)

async function load() {
  loading.value = true
  try {
    const { data } = await noteList()
    list.value = data.list || []
  } finally { loading.value = false }
}

function del(row) {
  confirmDrawer.value.open({
    title: '删除笔记',
    message: `确定删除笔记「${row.title}」吗？删除后无法恢复。`,
    async confirm() {
      await noteDelete(row.id)
      ElMessage.success('删除成功')
      load()
    }
  })
}

load()
</script>
