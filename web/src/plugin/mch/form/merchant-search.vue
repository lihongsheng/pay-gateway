<template>
  <SearchCard @search="submit" @reset="reset">
    <el-form-item label="商户编号">
      <el-input v-model="filters.mch_no" placeholder="请输入商户编号" clearable :prefix-icon="Search"
                @clear="submit" />
    </el-form-item>
    <el-form-item label="商户名称">
      <el-input v-model="filters.mch_name" placeholder="请输入商户名称" clearable :prefix-icon="Search"
                @clear="submit" />
    </el-form-item>
    <el-form-item label="状态">
      <el-select v-model="filters.status" placeholder="全部状态" clearable @change="submit">
        <el-option label="启用" :value="1" />
        <el-option label="禁用" :value="2" />
      </el-select>
    </el-form-item>
  </SearchCard>
</template>

<script setup>
import { reactive } from 'vue'
import { Search } from '@element-plus/icons-vue'
import SearchCard from '@/components/SearchCard.vue'

const emit = defineEmits(['search'])
const defaults = { mch_no: '', mch_name: '', status: null }
const filters = reactive({ ...defaults })

function submit() {
  emit('search', { ...filters, mch_no: filters.mch_no.trim(), mch_name: filters.mch_name.trim() })
}

function reset() {
  Object.assign(filters, defaults)
}
</script>
