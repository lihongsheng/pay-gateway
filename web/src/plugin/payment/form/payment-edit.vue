<!-- payment-edit.vue -->
<template>
  <div class="payment-edit-container">
    <el-form ref="formRef" :model="formData" label-width="120px" :rules="formRules">

      <el-form-item label="通道名称" prop="name">
        <el-input v-model="formData.name" placeholder="请输入通道名称" />
      </el-form-item>

      <el-form-item label="支付渠道" v-if="formData.channel_name">
        <el-input v-model="formData.channel_name" disabled />
      </el-form-item>

      <el-form-item label="备注" prop="remark">
        <el-input v-model="formData.remark" type="textarea" placeholder="请输入备注" />
      </el-form-item>

      <el-form-item label="状态" prop="status">
        <el-radio-group v-model="formData.status">
          <el-radio :value="1">启用</el-radio>
          <el-radio :value="2">停用</el-radio>
        </el-radio-group>
      </el-form-item>

      <el-form-item label="支付限制" prop="max_limit">
        <el-input-number v-model="formData.max_limit" placeholder="单日最大支付笔数" />
      </el-form-item>

      <!-- 动态渲染支付配置表单（基于 channel_option 的 schema） -->
      <el-form-item label="支付配置" prop="channel_config" class="full-width-config">
        <div v-if="configSchema" class="config-form-wrapper">
          <SchemaForm v-model="channelConfigForm" :schema="configSchema"
            :errors="dynamicErrors" :disabled="submitLoading || invalidConfig" />
        </div>
      </el-form-item>

      <!-- 支付方式选择 -->
      <el-form-item label="支付方式" prop="payment_method" class="full-width-config">
        <div class="payment-method-wrapper" v-if="paymentMethodConfig.length" style="min-width: 100%;">
          <div v-for="method in paymentMethodConfig" :key="method.method" class="method-card">
            <h4>{{ method.label }}</h4>
            <el-checkbox-group v-model="selectedPaymentMethods" @change="handlePaymentMethodChange">
              <el-checkbox
                  v-for="product in method.product"
                  :key="product.product"
                  :value="`${method.method}_${product.product}`"
                  :checked="product.used"
              >{{ product.label }}</el-checkbox>
            </el-checkbox-group>
          </div>
        </div>
      </el-form-item>
    </el-form>
  </div>
</template>

<script setup>
import { reactive, ref, computed } from 'vue'
import { ElMessage } from 'element-plus'
import { accountSave } from '@/plugin/payment/api/payment'
import SchemaForm from '../components/schema-form/SchemaForm.vue'
import { compile, defaults } from '../components/schema-form/core'

const emit = defineEmits(['saveSuccess', 'cancel'])

const formRef = ref(null)
const submitLoading = ref(false)

const formData = reactive({
  id: 0,
  name: '',
  remark: '',
  app_no: '',
  channel: '',
  channel_name: '',
  status: 1,
  channel_config: '',
  payment_method: [],
  max_limit: 0,
})

const channelConfigForm = ref({})
const invalidConfig = ref(false)
const dynamicErrors = ref({})
const configSchema = ref(null)

const paymentMethodConfig = ref([])
const selectedPaymentMethods = ref([])
const validateConfig = computed(() => configSchema.value && compile(configSchema.value))

const formRules = reactive({
  name: [{ required: true, message: '请输入通道名称', trigger: 'blur' }],
  status: [{ required: true, message: '请选择状态', trigger: 'change' }],
})

function handlePaymentMethodChange() {
  formData.payment_method = selectedPaymentMethods.value
      .filter(Boolean)
      .map(item => {
        const [method, product] = item.split('_')
        return { method, product }
      })
}

function resetFormData() {
  Object.assign(formData, {
    id: 0,
    name: '',
    remark: '',
    app_no: '',
    channel: '',
    channel_name: '',
    status: 1,
    channel_config: '',
    payment_method: [],
    max_limit: 0,
  })
  channelConfigForm.value = {}
  invalidConfig.value = false
  dynamicErrors.value = {}
  configSchema.value = null
  paymentMethodConfig.value = []
  selectedPaymentMethods.value = []
}

function initForm(data) {
  resetFormData()
  if (!data) return

  formData.id = Number(data.id) || 0
  formData.name = data.name || ''
  formData.remark = data.remark || ''
  formData.app_no = data.app_no || ''
  formData.channel = data.channel || ''
  formData.channel_name = data.channel_name || ''
  formData.status = Number(data.status) || 1
  formData.payment_method = Array.isArray(data.payment_method) ? data.payment_method : []
  formData.max_limit = Number(data.max_limit) || 0

  configSchema.value = data.channel_option?.schema ?? null
  try {
    const saved = data.channel_config || {}
    const value = typeof saved === 'string' ? JSON.parse(saved) : saved
    if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error()
    channelConfigForm.value = configSchema.value ? defaults(configSchema.value, value) : value
  } catch {
    invalidConfig.value = true
    ElMessage.error('无法解析原渠道配置，已禁止覆盖')
  }

  paymentMethodConfig.value = Array.isArray(data.payment_method_config) ? data.payment_method_config : []
  selectedPaymentMethods.value = []
  if (Array.isArray(formData.payment_method)) {
    formData.payment_method.forEach(item => {
      if (item.method && item.product) selectedPaymentMethods.value.push(`${item.method}_${item.product}`)
    })
  }
  handlePaymentMethodChange()
}

async function handleSubmit() {
  if (!formRef.value) return
  try {
    await formRef.value.validate()

    if (invalidConfig.value) return ElMessage.error('原渠道配置无效，请先修复配置')
    dynamicErrors.value = validateConfig.value?.(channelConfigForm.value) ?? {}
    const first = Object.entries(dynamicErrors.value)[0]
    if (first) {
      ElMessage.error([first[0], first[1]].join(' '))
      return
    }

    submitLoading.value = true
    formData.channel_config = JSON.stringify(channelConfigForm.value)
    handlePaymentMethodChange()

    const submitData = {
      id: Number(formData.id) || 0,
      name: formData.name || '',
      remark: formData.remark || '',
      app_no: formData.app_no || '',
      channel: formData.channel || '',
      channel_name: formData.channel_name || '',
      status: Number(formData.status) || 1,
      channel_config: formData.channel_config,
      payment_method: Array.isArray(formData.payment_method) ? formData.payment_method : [],
      max_limit: Number(formData.max_limit) || 0,
    }

    const res = await accountSave(submitData)
    if (res.code === 0) {
      ElMessage.success('保存成功')
      emit('saveSuccess')
      handleCancel()
    } else {
      ElMessage.error(res.msg || '保存失败')
    }
  } catch (error) {
    console.error('提交失败:', error)
    if (error instanceof Error && error.name !== 'ValidationError') {
      ElMessage.error('保存失败')
    }
  } finally {
    submitLoading.value = false
  }
}

function handleCancel() {
  emit('cancel')
}

defineExpose({ initForm, handleSubmit, submitLoading })
</script>

<style scoped>
.payment-edit-container {
  padding: 20px;
  background: var(--surface);
  border-radius: 8px;
}
.config-form-wrapper {
  width: 100%;
  box-sizing: border-box;
  margin-top: 10px;
  padding: 10px;
  background: var(--soft);
  border-radius: 4px;
}
.method-card {
  margin-bottom: 15px;
  padding: 10px;
  background: var(--soft);
  border-radius: 4px;
}
.method-card h4 {
  margin: 0 0 10px 0;
  font-size: 14px;
  color: var(--ink);
}
.el-checkbox {
  margin-right: 15px;
  margin-bottom: 8px;
}
:deep(.el-form-item.is-required .el-form-item__label:before) {
  content: '*';
  color: var(--negative);
  margin-right: 4px;
}
:deep(.el-form-item.is-error .el-input__inner),
:deep(.el-form-item.is-error .el-textarea__inner) {
  border-color: var(--negative);
}
:deep(.el-form-item.is-error .el-input__inner:focus),
:deep(.el-form-item.is-error .el-textarea__inner:focus) {
  border-color: var(--negative);
  box-shadow: 0 0 0 2px rgba(245, 108, 108, 0.2);
}
</style>
