<template>
  <ActionDrawer v-model="dialogVisible" width="820px" title="路由规则详情" readonly>
    <div v-loading="loading">
      <template v-if="detail">
        <el-descriptions :column="3" border class="detail-section">
          <el-descriptions-item label="规则ID">{{ detail.ruleNo || '-' }}</el-descriptions-item>
          <el-descriptions-item label="规则名称">{{ detail.ruleName || '-' }}</el-descriptions-item>
          <el-descriptions-item label="规则状态">
            <el-tag :type="getRuleStatusType(detail.ruleStatus)">
              {{ getOptionLabel(ruleStatusOptions, detail.ruleStatus) }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="商户编号">{{ detail.mchNo || '-' }}</el-descriptions-item>
          <el-descriptions-item label="应用编号">{{ detail.appNo || '-' }}</el-descriptions-item>
          <el-descriptions-item label="执行引擎">{{ detail.engine }}</el-descriptions-item>
          <el-descriptions-item label="优先级">{{ detail.priority ?? '-' }}</el-descriptions-item>
          <el-descriptions-item label="创建时间">{{ detail.createTime || '-' }}</el-descriptions-item>
          <el-descriptions-item label="规则描述">
            {{ detail.ruleDesc || '-' }}
          </el-descriptions-item>
        </el-descriptions>

        <el-card header="WHEN · 匹配条件" class="detail-section" shadow="never">
          <RuleBuilder
            v-if="detail.rules && detail.rules.condition"
            :model-value="detail.rules"
            :external-schema="schema"
            :disabled="true"
          />
          <el-empty v-else description="暂无条件" :image-size="70" />
        </el-card>

        <el-card header="THEN · 执行动作" class="detail-section" shadow="never">
          <el-descriptions :column="1" border>
            <el-descriptions-item label="执行模式">{{ mode?.label || '模式无效' }}</el-descriptions-item>
            <el-descriptions-item v-if="mode?.account" label="收单账号（按优先顺序）">
              {{ detail.then.accounts.join(' → ') }}
            </el-descriptions-item>
            <template v-else-if="mode">
              <el-descriptions-item v-if="mode.methods" label="支付方式">{{ detail.then.payment_methods.join('、') }}</el-descriptions-item>
              <el-descriptions-item v-if="mode.channels" label="支付渠道">{{ detail.then.channels.join('、') }}</el-descriptions-item>
              <el-descriptions-item label="调度策略">{{ detail.then.dispatch === 'WEIGHTED_RANDOM' ? '加权随机' : '最高分优先' }}</el-descriptions-item>
              <el-descriptions-item label="渠道基础权重">
                默认 {{ schema?.defaultChannelWeight }}
                <span v-for="(weight, code) in detail.then.base_weights" :key="code">，{{ code }} {{ weight }}</span>
              </el-descriptions-item>
              <el-descriptions-item label="评分公式">{{ detail.then.enable_dynamic_score ? detail.then.score_expr : 'base_weight + success_rate / 100' }}</el-descriptions-item>
            </template>
          </el-descriptions>
        </el-card>
      </template>
    </div>
  </ActionDrawer>
</template>

<script setup>
  import { modes } from '../form/then-action.js';
  import ActionDrawer from '@/components/ActionDrawer.vue'
  import { reactive, ref, onUnmounted, computed } from 'vue';
  import { ElMessage } from 'element-plus';
  import { getRoutingRule } from '../api/routing';
  import { RuleBuilder, useRuleSchema } from '@/plugin/routing/components/RuleBuilder';

  const props = defineProps({
    visible: Boolean,
    data: Object
  });

  const emit = defineEmits(['close']);

  const dialogVisible = computed({
    get: () => props.visible,
    set: (val) => { if (!val) emit('close'); }
  });

  const { schema, ruleStatusOptions } = useRuleSchema();
  const loading = ref(false);
  const detail = reactive({ ...(props.data || {}) });

  const mode = computed(() => modes[detail.then?.mode]);

  // 防止组件卸载后异步回调修改状态
  let unmounted = false;
  onUnmounted(() => {
    unmounted = true;
  });

  const getOptionLabel = (options, value) => {
    const list = Array.isArray(options) ? options : (options?.value ?? []);
    return list.find((item) => item.value === value)?.label ?? value ?? '-';
  };

  const getRuleStatusType = (value) => {
    const list = ruleStatusOptions.value ?? [];
    return list.find((item) => item.value === value)?.type ?? 'info';
  };

  const query = () => {
    if (!props.data?.id) {
      return;
    }
    loading.value = true;
    getRoutingRule(props.data.id)
      .then((data) => {
        if (unmounted) return;
        Object.assign(detail, data);
      })
      .catch((e) => {
        if (unmounted) return;
        ElMessage.error(e.message);
      })
      .finally(() => {
        if (unmounted) return;
        loading.value = false;
      });
  };

  query();
</script>

<style lang="scss" scoped>
  .detail-section {
    margin-bottom: 12px;
  }
</style>
