<template>
  <div class="page-wrap">
    <!-- 搜索栏 -->
    <MerchantSearch @search="onSearch" />

    <!-- 数据栏 -->
    <el-card shadow="never" class="table-card">
      <div class="table-toolbar">
        <h2>商户管理</h2>
        <el-button v-permission="'mch:add'" type="primary" @click="addMerchant">
          <el-icon><Plus /></el-icon>新增商户
        </el-button>
      </div>
      <el-table :data="tableData" v-loading="loading"  row-key="id">
        <el-table-column prop="mch_no" label="商户编号" min-width="150" show-overflow-tooltip />
        <el-table-column prop="mch_name" label="商户名称" min-width="120" show-overflow-tooltip />
        <el-table-column prop="linker" label="联系人" min-width="100" show-overflow-tooltip />
        <el-table-column prop="phone" label="联系电话" min-width="120" show-overflow-tooltip />
        <el-table-column prop="email" label="邮箱" min-width="150" show-overflow-tooltip />
        <el-table-column prop="status" label="状态" width="80" align="center">
          <template #default="{ row }">
            <el-tag :type="row.status === 1 ? 'success' : 'danger'" size="small" effect="light">
              {{ row.status === 1 ? '启用' : '禁用' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="address" label="地址" min-width="150" show-overflow-tooltip />
        <el-table-column prop="reason" label="备注" min-width="150" show-overflow-tooltip />
        <el-table-column label="创建时间" width="170">
          <template #default="{ row }">
            {{ formatTime(row.created_at) }}
          </template>
        </el-table-column>
        <el-table-column label="更新时间" width="170">
          <template #default="{ row }">
            {{ formatTime(row.updated_at) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="172" fixed="right">
          <template #default="{ row }">
            <el-button v-permission="'mch:view'" type="primary" link size="small" @click="viewMerchant(row)">
              查看
            </el-button>
            <el-button v-permission="'mch:edit'" type="primary" link size="small" @click="editMerchant(row)">
              编辑
            </el-button>
            <el-button
              v-permission="'mch:status'"
              :type="row.status === 1 ? 'danger' : 'success'"
              link size="small"
              @click="changeStatus(row)"
            >
              {{ row.status === 1 ? '禁用' : '启用' }}
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="pagination-wrap">
        <el-pagination
          background
          layout="total, sizes, prev, pager, next, jumper"
          :current-page="page"
          :page-size="pageSize"
          :page-sizes="[10, 20, 30, 50]"
          :total="total"
          @current-change="handleCurrentChange"
          @size-change="handleSizeChange"
        />
      </div>
    </el-card>

    <!-- 新增/编辑/查看抽屉 -->
    <ActionDrawer v-model="drawerVisible" :title="dialogTitle" :readonly="isViewMode" :loading="submitting" @submit="saveMerchant">
      <MerchantForm v-model="formData" :viewMode="viewMode" ref="formRef" />
    </ActionDrawer>
    <ConfirmDrawer ref="confirmDrawer" />
  </div>
</template>

<script setup>
/**
 * 商户管理页面
 * @component MerchantView
 */
import { ref, reactive, onMounted, computed } from 'vue'
import { Plus } from '@element-plus/icons-vue'
import ActionDrawer from '@/components/ActionDrawer.vue'
import ConfirmDrawer from '@/components/ConfirmDrawer.vue'
import { ElMessage } from 'element-plus'
import MerchantForm from '../form/merchant-form.vue'
import MerchantSearch from '../form/merchant-search.vue'
import { mchList, mchCreate, mchUpdate, mchDetail, mchChangeStatus } from '../api/merchant'

const confirmDrawer = ref(null)
const loading = ref(false)
const tableData = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(10)

const searchInfo = reactive({})

const drawerVisible = ref(false)
const submitting = ref(false)
const dialogTitle = ref('')
const formData = ref({})
const formRef = ref(null)
const viewMode = ref('add')
const isViewMode = computed(() => viewMode.value === 'view')

function formatTime(t) {
  if (!t) return '-'
  return new Date(t).toLocaleString('zh-CN')
}

async function loadList() {
  loading.value = true
  try {
    const params = {
      mch_no: searchInfo.mch_no || undefined,
      mch_name: searchInfo.mch_name || undefined,
      status: searchInfo.status || 0,
      page: page.value,
      page_size: pageSize.value
    }
    const res = await mchList(params)
    if (res.code === 0) {
      tableData.value = res.data.list || []
      total.value = res.data.total || 0
    } else {
      ElMessage.error(res.msg || '获取商户列表失败')
    }
  } catch (error) {
    console.error('获取商户列表失败:', error)
    ElMessage.error('获取商户列表失败')
  } finally {
    loading.value = false
  }
}

function handleCurrentChange(val) {
  page.value = val
  loadList()
}

function handleSizeChange(val) {
  pageSize.value = val
  page.value = 1
  loadList()
}

function onSearch(filters) {
  Object.assign(searchInfo, filters)
  page.value = 1
  loadList()
}

function addMerchant() {
  dialogTitle.value = '新增商户'
  viewMode.value = 'add'
  formData.value = {
    id: 0,
    mch_name: '',
    linker: '',
    phone: '',
    email: '',
    status: 1,
    address: '',
    reason: ''
  }
  drawerVisible.value = true
}

function editMerchant(row) {
  dialogTitle.value = '编辑商户'
  viewMode.value = 'edit'
  formData.value = { ...row }
  drawerVisible.value = true
}

async function viewMerchant(row) {
  try {
    const res = await mchDetail(row.id)
    if (res.code === 0) {
      viewMode.value = 'view'
      dialogTitle.value = '查看商户'
      formData.value = { ...res.data }
      drawerVisible.value = true
    } else {
      ElMessage.error(res.msg || '获取商户详情失败')
    }
  } catch (error) {
    console.error('获取商户详情失败:', error)
    ElMessage.error('获取商户详情失败')
  }
}

async function saveMerchant() {
  if (submitting.value) return
  submitting.value = true
  try {
    if (formRef.value) {
      const isValid = await formRef.value.validate()
      if (!isValid) return
    }
    const data = formRef.value ? formRef.value.getFormData() : formData.value
    const isEdit = viewMode.value === 'edit'
    const res = isEdit ? await mchUpdate(data) : await mchCreate(data)
    if (res.code === 0) {
      ElMessage.success(isEdit ? '编辑商户成功' : '新增商户成功')
      drawerVisible.value = false
      loadList()
    } else {
      ElMessage.error(res.msg || '操作失败')
    }
  } catch (error) {
    console.error('提交商户信息失败:', error)
    ElMessage.error('提交商户信息失败')
  } finally {
    submitting.value = false
  }
}

function changeStatus(row) {
  const disable = row.status === 1
  const label = disable ? '禁用' : '启用'
  confirmDrawer.value.open({
    title: label + '商户',
    message: `确定${label}商户「${row.mch_name}」吗？`,
    label,
    danger: disable,
    async confirm() {
      await mchChangeStatus({ id: row.id, status: disable ? 2 : 1 })
      ElMessage.success('商户已' + label)
      loadList()
    }
  })
}

onMounted(() => {
  loadList()
})
</script>
