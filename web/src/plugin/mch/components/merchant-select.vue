<template>
  <el-select v-model="merchant" placeholder="输入商户名称搜索" filterable remote
             :remote-method="search" :loading="loading" style="width:100%"
             @change="emit('change', $event)">
    <el-option v-for="m in merchants" :key="m.id" :label="byNumber ? m.mch_no + ' (' + m.mch_name + ')' : m.mch_name"
               :value="byNumber ? m.mch_no : m.id" />
  </el-select>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { mchList } from '../api/merchant'

const props = defineProps({ byNumber: Boolean })
const merchant = defineModel()
const emit = defineEmits(['change'])
const merchants = ref([])
const loading = ref(false)
let searchId = 0

async function search(keyword) {
  const id = ++searchId
  loading.value = true
  try {
    const params = { page: 1, page_size: 10 }
    if (keyword) params.mch_name = keyword
    else if (props.byNumber && merchant.value) params.mch_no = merchant.value
    const { data } = await mchList(params)
    if (id === searchId) merchants.value = data.list || []
  } catch {
    if (id === searchId) merchants.value = []
  } finally {
    if (id === searchId) loading.value = false
  }
}

onMounted(() => search(''))
</script>
