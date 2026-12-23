<template>
  <ActionDrawer v-model="open" width="880px" :title="row ? '编辑风控规则' : '新增风控规则'" :loading="saving" @submit="submit">
    <el-form label-position="top" @submit.prevent>
      <el-form-item label="规则名称" required>
        <el-input v-model.trim="form.name" maxlength="120" placeholder="例如，大额订单人工复核" />
      </el-form-item>
      <el-form-item label="商户 / 应用" required>
        <el-select v-model="scope" filterable :disabled="!!row" placeholder="按商户编号、应用编号或名称查找">
          <el-option v-for="a in meta.applications" :key="key(a)" :value="key(a)" :label="[a.merchant, a.name, a.app].join(' / ')" />
        </el-select>
      </el-form-item>
      <el-row :gutter="16">
        <el-col :xs="24" :sm="12">
          <el-form-item label="执行引擎">
            <el-select v-model="definition.engine">
              <el-option v-for="e in meta.engines" :key="e" :value="e" :label="engineNames[e]" />
            </el-select>
          </el-form-item>
        </el-col>
        <el-col :xs="24" :sm="12">
          <el-form-item label="命中处理">
            <el-select v-model="definition.action.type">
              <el-option label="人工复核" value="review" />
              <el-option label="拒绝交易" value="deny" />
            </el-select>
          </el-form-item>
        </el-col>
      </el-row>
      <el-form-item label="命中原因" required>
        <el-input v-model.trim="definition.action.reason" maxlength="64" placeholder="在风控记录中显示" />
      </el-form-item>
      <el-divider content-position="left">匹配条件</el-divider>
      <el-alert type="info" :closable="false" title="金额按最小货币单位填写，例如 100 元填 10000。失败数按当前商户和应用统计，不含本单。" />
      <div class="conditions">
        <RuleGroup v-model="definition.rules" :schema="builder" :depth="0" :max-depth="9" />
      </div>
      <el-alert :closable="false" type="warning" title="保存后默认停用。拒绝优先于复核，复核通过后需重新发起原订单。" />
    </el-form>
  </ActionDrawer>
</template>
<script setup>
import { computed, ref, reactive } from 'vue'
import { ElMessage } from 'element-plus'
import ActionDrawer from '@/components/ActionDrawer.vue'
import RuleGroup from '@/components/RuleBuilder/RuleGroup.vue'
import { createGroupRule, validateRuleJson } from '@/components/RuleBuilder/rule-utils'
import { save } from '../api/risk'

const props = defineProps({ row: Object, meta: { type: Object, required: true } })
const emit = defineEmits(['saved'])
const open = defineModel({ type: Boolean, required: true })
const saving = ref(false)
const key = a => JSON.stringify([a.merchant, a.app])
const scope = ref(props.row ? key(props.row) : '')
const engineNames = { builtin: '内置规则引擎', expr: 'Expr', grule: 'Grule' }
const form = reactive(props.row ? JSON.parse(JSON.stringify(props.row)) : {
  name: '', definition: {
    scene: 'risk', schemaVersion: props.meta.schemaVersion, engine: 'builtin',
    engineVersion: props.meta.engineVersion, rules: createGroupRule(),
    action: { type: 'review', reason: '' }
  }
})
const definition = form.definition
const builder = computed(() => {
  const defs = props.meta.definitionSchema.$defs
  const labels = { equal: '等于', not_equal: '不等于', less: '小于', less_or_equal: '小于等于',
    greater: '大于', greater_or_equal: '大于等于', in: '属于', not_in: '不属于' }
  const choice = (id, label) => ({
    id, label, type: 'string', input: 'select',
    operators: defs[id].properties.operator.enum,
    values: defs[id + 'Value'].enum.map(value => ({ label: value, value }))
  })
  const numeric = (k, label) => ({
    id: defs[k].properties.id.const, label, type: 'integer', input: 'text',
    operators: defs[k].properties.operator.enum
  })
  return {
    fields: [
      choice('country', '账单国家'), choice('device', '设备'),
      numeric('amount', '订单金额（最小单位）'), numeric('velocity', '近 10 分钟失败订单数'),
      { id: 'currency', label: '支付币种', type: 'string', input: 'select',
        operators: [...defs.currency.properties.operator.enum, ...defs.currencies.properties.operator.enum],
        values: ['CNY','USD','EUR','GBP','CAD','AUD'].map(value => ({ label: value, value })) }
    ],
    operators: Object.entries(labels).map(([id, label]) => ({ id, label }))
  }
})
async function submit() {
  const target = props.meta.applications.find(a => key(a) === scope.value)
  if (!target || !form.name || !definition.action.reason) return ElMessage.warning('请填写名称、应用和命中原因')
  const errors = validateRuleJson(definition.rules)
  if (errors.length) return ElMessage.warning(errors[0])
  saving.value = true
  try {
    await save({ ...form, merchant: target.merchant, app: target.app })
    ElMessage.success('规则已保存，请确认后启用')
    open.value = false
    emit('saved')
  } catch (e) { ElMessage.error(e.message) } finally { saving.value = false }
}
</script>
<style scoped>
.conditions { margin: 18px 0; overflow: auto; }
</style>
