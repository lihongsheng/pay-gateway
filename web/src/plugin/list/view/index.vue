<template>
  <div class="page-wrap">
    <SearchCard placeholder="插件名称 / 版本" @search="search" />
    <el-card shadow="never" class="table-card">
      <div class="table-toolbar"><h2>已安装插件</h2></div>
      <el-table :data="filteredList" v-loading="loading" :empty-text="list.length ? '未找到匹配的插件' : '暂无已安装插件'">
        <el-table-column prop="name" label="插件名称" min-width="200" />
        <el-table-column prop="version" label="版本" width="120" align="center">
          <template #default="s">
            <el-tag size="small" effect="plain">{{ s.row.version }}</el-tag>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import SearchCard from '@/components/SearchCard.vue'
import { useListSearch } from '@/composables/useListSearch'
import { pluginList } from '../api/plugin'

const list = ref([])
const { filteredList, search } = useListSearch(list, ['name', 'version'])
const loading = ref(false)

async function load() {
  loading.value = true
  try {
    const { data } = await pluginList()
    list.value = data.list || []
  } finally { loading.value = false }
}

load()
</script>
