<template>
  <div class="page-wrap">
    <!-- 应用选择栏 -->
    <SearchCard @search="handleAppChange" @reset="selectedAppNo = ''">
      <el-form-item label="应用">
        <el-select
          v-model="selectedAppNo"
          filterable
          placeholder="请选择应用"
          clearable
          remote
          :remote-method="remoteSearchApp"
          :loading="appLoading"
          style="width: 320px"
        >
          <el-option
            v-for="item in appOptions"
            :key="item.app_no"
            :label="item.app_no + ' (' + item.app_name + ')'"
            :value="item.app_no"
          >
            <span>{{ item.app_no }}</span>
            <span style="float: right; color: var(--muted); font-size: 13px">{{ item.app_name }}</span>
          </el-option>
        </el-select>
      </el-form-item>
    </SearchCard>

    <el-card class="table-card" shadow="never">
      <div class="table-toolbar"><h2>支付渠道</h2></div>
      <PaymentAccount ref="accountRef" v-if="activeAppNo" :key="activeAppNo" :appNo="activeAppNo" :multiChannel="isMultiChannel" />
      <el-empty v-else description="请选择应用并搜索" />
    </el-card>
  </div>
</template>

<script setup>
import SearchCard from '@/components/SearchCard.vue'
import { ref, onMounted } from 'vue'
import { appList } from '@/plugin/payment/api/payment'
import { ElMessage } from 'element-plus'
import PaymentAccount from '../../components/payment-account.vue'

const accountRef = ref(null)
const activeAppNo = ref('')
const selectedAppNo = ref('')
const isMultiChannel = ref(false)
const appLoading = ref(false)
const appOptions = ref([])

const remoteSearchApp = async (query) => {
  appLoading.value = true
  try {
    const res = await appList({ app_name: query, page: 1, page_size: 20 })
    if (res.code === 0) {
      appOptions.value = res.data?.list || []
    } else {
      appOptions.value = []
    }
  } catch (error) {
    console.error('搜索应用失败:', error)
    ElMessage.error('搜索应用失败')
  } finally {
    appLoading.value = false
  }
}

const handleAppChange = () => {
  const val = selectedAppNo.value
  if (val && activeAppNo.value === val) accountRef.value?.refresh()
  activeAppNo.value = val
  if (val) {
    const app = appOptions.value.find(item => item.app_no === val)
    isMultiChannel.value = app?.multi_channel === 1
  }
}

onMounted(() => {
  remoteSearchApp('')
})
</script>
