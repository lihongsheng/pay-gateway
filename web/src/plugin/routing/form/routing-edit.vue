<template>
  <ActionDrawer v-model="drawerVisible" width="960px" :title="isUpdate ? '编辑路由规则' : '新建路由规则'"
                :loading="loading || detailLoading" @submit="handleSave">
    <div v-loading="loading || detailLoading || schemaLoading" class="drawer-body">
      <el-form
        ref="formRef"
        :model="form"
        :rules="rules"
        label-position="top"
        @submit.prevent=""
      >
        <section class="edit-card">
          <div class="card-head">
            <div class="card-title">
              <span class="section-bar"></span>
              <span>基础信息</span>
              <em>填写规则的基本属性</em>
            </div>
          </div>
          <div class="card-body">
            <el-row :gutter="16">
              <el-col v-if="isPlatform" :xs="24" :md="8">
                <el-form-item label="商户" prop="mchNo">
                  <el-select
                    v-model="form.mchNo"
                    filterable
                    clearable
                    style="width: 100%"
                    placeholder="请选择商户"
                    :loading="mchLoading"
                    @change="handleMchChange"
                  >
                    <el-option
                      v-for="item in mchOptions"
                      :key="item.mch_no"
                      :label="item.mch_no + ' (' + item.mch_name + ')'"
                      :value="item.mch_no"
                    />
                  </el-select>
                </el-form-item>
              </el-col>
              <el-col :xs="24" :md="isPlatform ? 8 : 12">
                <el-form-item label="应用" prop="appNo">
                  <el-select
                    v-model="form.appNo"
                    filterable
                    clearable
                    style="width: 100%"
                    placeholder="请选择应用"
                    :loading="appLoading"
                    :disabled="isPlatform && !form.mchNo"
                  >
                    <el-option
                      v-for="item in appOptions"
                      :key="item.app_no"
                      :label="item.app_no + ' (' + item.app_name + ')'"
                      :value="item.app_no"
                    />
                  </el-select>
                </el-form-item>
              </el-col>
              <el-col :xs="24" :md="isPlatform ? 8 : 12">
                <el-form-item label="规则名称" prop="ruleName">
                  <el-input
                    v-model.trim="form.ruleName"
                    clearable
                    maxlength="50"
                    show-word-limit
                    placeholder="请输入规则名称，如：AE卡组美金收单规则"
                  />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :md="6">
                <el-form-item label="规则属性" prop="ruleAttribute">
                  <el-select
                    v-model="form.ruleAttribute"
                    style="width: 100%"
                    placeholder="请选择规则属性"
                    @change="handleAttributeChange"
                  >
                    <el-option
                      v-for="item in ruleAttributeOptions"
                      :key="item.value"
                      :label="item.label"
                      :value="item.value"
                    />
                  </el-select>
                </el-form-item>
              </el-col>
              <el-col :xs="24" :md="6">
                <el-form-item label="优先级">
                  <el-input-number
                    v-model="form.priority"
                    :min="1"
                    :max="9999"
                    controls-position="right"
                    style="width: 100%"
                  />
                </el-form-item>
              </el-col>
              <el-col :span="24">
                <el-form-item label="规则描述" prop="ruleDesc">
                  <el-input
                    v-model.trim="form.ruleDesc"
                    maxlength="500"
                    show-word-limit
                    :rows="4"
                    type="textarea"
                    placeholder="请输入规则描述，说明规则的用途和匹配逻辑..."
                  />
                </el-form-item>
              </el-col>
            </el-row>
          </div>
        </section>

        <section class="edit-card">
          <div class="card-head">
            <div class="card-title">
              <span class="section-bar"></span>
              <span>规则配置</span>
              <em>设置匹配条件与执行动作</em>
            </div>
          </div>
          <div class="card-body rule-builder-section">
            <el-form-item label="执行引擎">
              <el-select v-model="form.engine" :disabled="!isPlatform" style="max-width: 260px">
                <el-option v-if="form.engine === 'legacy'" label="旧规则（未接入选路）" value="legacy" disabled />
                <el-option v-for="engine in schema?.engines || []" :key="engine.value"
                  :label="engine.label" :value="engine.value" />
              </el-select>
            </el-form-item>
            <el-alert v-if="form.engine === 'legacy'" type="warning" :closable="false"
              title="请由平台选择新引擎并核对条件。旧金额字段不会自动换算，保存后需重新启用。" />
            <el-alert v-else type="info" :closable="false"
              title="按优先级从高到低采用首条匹配规则。人民币 100 元填 10000 分，成功率 95% 填 9500 基点。无请求时成功率未知。" />
            <div class="builder-block">
              <div class="builder-title">
                <span>匹配条件</span>
                <em>支持多层嵌套的 AND/OR 条件组合</em>
              </div>
              <RuleBuilder
                v-model="form.rules"
                :external-schema="builderSchema"
                :disabled="false"
              />
            </div>

            <div class="then-divider"><span>THEN</span></div>

            <div class="builder-block action-block">
              <div class="builder-title">
                <span>执行动作</span>
                <em>命中规则后的收单账号选择方式</em>
              </div>
              <div class="action-row">
                <div class="action-label">收单账号</div>
                <el-select
                  :model-value="form.ruleAttribute === 'single_merchant' ? '指定为' : '自动分配'"
                  disabled
                  class="action-operator"
                >
                  <el-option label="指定为" value="指定为" />
                  <el-option label="自动分配" value="自动分配" />
                </el-select>
                <el-select
                  v-if="form.ruleAttribute === 'single_merchant'"
                  v-model="form.actions[0].paypalAccountNo"
                  filterable
                  clearable
                  class="action-value"
                  placeholder="请选择单商户收单账号"
                >
                  <el-option
                    v-for="account in availableAccounts"
                    :key="account.accountNo"
                    :label="`${account.accountNo} / ${account.accountName || account.accountEmail || account.accountNo}`"
                    :value="account.accountNo"
                  />
                </el-select>
                <el-input
                  v-else
                  model-value="按账号可用性、额度和评分自动分配"
                  disabled
                  class="action-value"
                />
              </div>
              <div class="action-row">
                <div class="action-label">支付方式</div>
                <el-select v-model="form.ranking.payment_methods" multiple clearable placeholder="全部支付方式" class="action-value">
                  <el-option v-for="item in paymentMethods" :key="item.value" v-bind="item" />
                </el-select>
              </div>
              <div class="action-row">
                <div class="action-label">支付渠道</div>
                <el-select v-model="form.ranking.channel_mode" class="action-operator">
                  <el-option label="自动选择" value="AUTO" />
                  <el-option label="指定渠道" value="SPECIFY_CHANNEL" />
                </el-select>
                <el-select v-if="form.ranking.channel_mode === 'SPECIFY_CHANNEL'" v-model="form.ranking.channels"
                  multiple clearable placeholder="选择允许的渠道" class="action-value">
                  <el-option v-for="item in schema?.channels" :key="item.value" v-bind="item" />
                </el-select>
              </div>
              <details class="weight-settings">
                <summary>渠道基础权重（默认 0）</summary>
                <div class="weight-grid">
                  <label v-for="item in schema?.channels" :key="item.value">
                    {{ item.label }}
                    <el-input-number v-model="form.ranking.base_weights[item.value]" :precision="0"
                      :min="0" :max="10000" controls-position="right" placeholder="0" />
                  </label>
                </div>
              </details>
              <div class="action-row">
                <div class="action-label">自定义评分</div>
                <el-switch v-model="form.ranking.enable_dynamic_score" />
                <el-input v-if="form.ranking.enable_dynamic_score" v-model="form.ranking.score_expr"
                  type="textarea" :rows="2" placeholder="clamp(base_weight + success_rate / 100, 0, 120)" />
              </div>
              <p class="score-hint">
                默认按基础权重 + 当日成功率（百分制）降序排列。
                <template v-if="form.ranking.enable_dynamic_score">
                  可用 base_weight、success_rate（基点）、total_requests、success_requests、四则运算和 clamp(值, 下限, 上限)。
                </template>
              </p>
            </div>
          </div>
        </section>
      </el-form>
    </div>

    </ActionDrawer>
</template>

<script setup>
import ActionDrawer from '@/components/ActionDrawer.vue'
  import { computed, reactive, ref, onUnmounted, onMounted, watch } from 'vue';
  import { ElMessage } from 'element-plus';
  import { scrollToFirstFormError } from './user-form-data.js';
  import {
    addRoutingRule,
    updateRoutingRule,
    getRoutingRule,
    listAvailableSingleAccounts
  } from '../api/routing';
  import { mchList } from '@/plugin/mch/api/merchant';
  import { appList } from '@/plugin/payment/api/payment';
  import { useUserStore } from '@/store/modules/user';
  import { RuleBuilder, useRuleSchema, validateRuleJson, createGroupRule } from '@/plugin/routing/components/RuleBuilder';

  const props = defineProps({
    /** 控制抽屉显示 */
    visible: Boolean,
    /** 编辑时传入行数据，新增时为空 */
    data: Object
  });

  const emit = defineEmits(['close', 'done']);

  const drawerVisible = computed({
    get: () => props.visible,
    set: (val) => { if (!val) emit('close'); }
  });

  const userStore = useUserStore();
  const isUpdate = computed(() => !!props.data?.id);

  // 判断是否为平台用户
  const isPlatform = computed(() => {
    const userInfo = userStore.userInfo;
    return !userInfo || userInfo.system_type === 0;
  });

  const loading = ref(false);
  const detailLoading = ref(false);
  const formRef = ref(null);
  const availableAccounts = ref([]);

  // 商户/应用下拉选项
  const mchOptions = ref([]);
  const appOptions = ref([]);
  const mchLoading = ref(false);
  const appLoading = ref(false);

  // 组件是否已卸载的标志，防止卸载后异步回调修改状态
  let unmounted = false;
  onUnmounted(() => {
    unmounted = true;
  });

  const { schema, loading: schemaLoading, ruleAttributeOptions } = useRuleSchema();

  const defaultRanking = () => ({
    payment_methods: [], channel_mode: 'AUTO', channels: [], base_weights: {},
    enable_dynamic_score: false, score_expr: 'base_weight + success_rate / 100'
  });
  const paymentMethods = computed(() =>
    schema.value?.runtimeFields?.find(field => field.id === 'payment_method')?.values ?? []
  );

  const createAction = () => ({
    actionType: 'select_paypal_account',
    accountAttribute: 'multi_merchant',
    paypalAccountNo: ''
  });

  const form = reactive({
    engine: isPlatform.value ? 'expr' : 'builtin',
    ranking: defaultRanking(),
    id: void 0,
    mchNo: '',
    appNo: '',
    ruleName: '',
    ruleDesc: '',
    ruleAttribute: 'multi_merchant',
    priority: 100,
    rules: createGroupRule(),
    actions: [createAction()]
  });

  const rules = reactive({
    mchNo: [{ required: true, message: '请选择商户', trigger: 'change' }],
    appNo: [{ required: true, message: '请选择应用', trigger: 'change' }],
    ruleName: [{ required: true, message: '请输入规则名称', trigger: 'blur' }],
    ruleDesc: [{ required: true, message: '请输入规则描述', trigger: 'blur' }],
    ruleAttribute: [{ required: true, message: '请选择规则属性', trigger: 'change' }]
  });

  // ─── 商户/应用加载 ───────────────────────────────────────────

  const loadMchList = () => {
    if (!isPlatform.value) return;
    mchLoading.value = true;
    mchList({ page: 1, page_size: 500 })
      .then((res) => {
        if (unmounted) return;
        mchOptions.value = res?.data?.list ?? res?.list ?? [];
      })
      .catch(() => {
        if (unmounted) return;
        ElMessage.error('获取商户列表失败');
      })
      .finally(() => {
        if (!unmounted) mchLoading.value = false;
      });
  };

  const loadAppList = (mchNo) => {
    if (!mchNo) {
      appOptions.value = [];
      return;
    }
    appLoading.value = true;
    appList({ mch_no: mchNo, page: 1, page_size: 500 })
      .then((res) => {
        if (unmounted) return;
        appOptions.value = res?.data?.list ?? res?.list ?? [];
      })
      .catch(() => {
        if (unmounted) return;
        ElMessage.error('获取应用列表失败');
      })
      .finally(() => {
        if (!unmounted) appLoading.value = false;
      });
  };

  const handleMchChange = (mchNo) => {
    form.appNo = '';
    loadAppList(mchNo);
  };

  // 商户用户加载应用列表（不传 mch_no，后端自动筛选）
  const loadAppListForMch = () => {
    appLoading.value = true;
    appList({ page: 1, page_size: 500 })
      .then((res) => {
        if (unmounted) return;
        appOptions.value = res?.data?.list ?? res?.list ?? [];
      })
      .catch(() => {
        if (unmounted) return;
        ElMessage.error('获取应用列表失败');
      })
      .finally(() => {
        if (!unmounted) appLoading.value = false;
      });
  };

  // 初始化：平台用户加载商户列表，商户用户直接加载应用列表
  onMounted(() => {
    if (isPlatform.value) {
      loadMchList();
    } else {
      loadAppListForMch();
    }
  });

  let accountRequest = 0;
  const loadAvailableAccounts = async () => {
    const request = ++accountRequest;
    availableAccounts.value = [];
    if (!form.appNo || form.ruleAttribute !== 'single_merchant') return;
    try {
      const data = await listAvailableSingleAccounts({
        ruleId: form.id, mchNo: form.mchNo, appNo: form.appNo
      });
      if (unmounted || request !== accountRequest) return;
      availableAccounts.value = data ?? [];
      const selected = form.actions?.[0];
      if (selected && !availableAccounts.value.some(a => a.accountNo === selected.paypalAccountNo)) {
        selected.paypalAccountNo = '';
      }
    } catch (e) {
      if (!unmounted && request === accountRequest) ElMessage.error(e.message);
    }
  };
  watch(() => [form.appNo, form.mchNo], loadAvailableAccounts);

  /**
   * 旧操作符名 → 新操作符名映射
   */
  const OPERATOR_MAP = {
    eq: 'equal',
    ne: 'not_equal',
    gt: 'greater',
    gte: 'greater_or_equal',
    lt: 'less',
    lte: 'less_or_equal',
    contains: 'contains',
    is_empty: 'is_null',
    is_not_empty: 'is_not_null'
  };

  const normalizeOperator = (op) => {
    if (!op) return 'equal';
    return OPERATOR_MAP[op] || op;
  };

  const assignData = (data) => {
    form.id = data.id;
    form.engine = data.engine || 'legacy';
    form.ranking = { ...defaultRanking(), ...data.ranking };
    form.mchNo = data.mchNo ?? '';
    form.appNo = data.appNo ?? '';
    form.ruleName = data.ruleName ?? '';
    form.ruleDesc = data.ruleDesc ?? '';
    form.ruleAttribute = data.ruleAttribute ?? 'multi_merchant';
    form.priority = data.priority ?? 100;

    if (data.rules && data.rules.condition) {
      form.rules = data.rules;
    } else if (data.conditionGroups?.length) {
      form.rules = convertLegacyToRuleJson(data);
    } else {
      form.rules = createGroupRule();
    }

    form.actions = (data.actions?.length ? data.actions : [createAction()]).map((item) => ({
      ...createAction(),
      ...item,
      accountAttribute: form.ruleAttribute
    }));
    if (!form.actions.length) {
      form.actions = [createAction()];
    }

    if (form.mchNo) {
      loadAppList(form.mchNo);
    } else if (!isPlatform.value) {
      loadAppListForMch();
    }
    handleAttributeChange();
  };

  const convertLegacyToRuleJson = (data) => {
    const groups = data.conditionGroups || [];
    const outerLogic = data.conditionLogic || 'AND';

    if (groups.length === 0) {
      return createGroupRule();
    }

    const convertCondition = (c) => {
      const operator = normalizeOperator(c.operator);
      let value = c.fieldValue ?? '';
      if ((operator === 'in' || operator === 'not_in') && typeof value === 'string' && value.includes(',')) {
        value = value.split(',').map((v) => v.trim()).filter(Boolean);
      }
      return { id: c.fieldKey, operator, value };
    };

    if (groups.length === 1) {
      const group = groups[0];
      return {
        condition: group.logic || outerLogic,
        rules: (group.conditions || []).map(convertCondition)
      };
    }

    return {
      condition: outerLogic,
      rules: groups.map((group) => ({
        condition: group.logic || 'AND',
        rules: (group.conditions || []).map(convertCondition)
      }))
    };
  };

  const handleAttributeChange = () => {
    form.actions = [
      {
        ...createAction(),
        accountAttribute: form.ruleAttribute,
        paypalAccountNo:
          form.ruleAttribute === 'single_merchant'
            ? form.actions?.[0]?.paypalAccountNo || ''
            : ''
      }
    ];
    if (form.ruleAttribute === 'single_merchant') {
      loadAvailableAccounts();
    }
  };

  const builderSchema = computed(() => {
    if (!schema.value || form.engine === 'legacy') return schema.value;
    return { ...schema.value, fields: schema.value.runtimeFields };
  });

  const validateConfig = () => {
    if (form.engine === 'legacy') return '请先由平台选择执行引擎';
    if (form.ranking.channel_mode === 'SPECIFY_CHANNEL' && !form.ranking.channels.length) return '请选择支付渠道';
    if (form.ranking.enable_dynamic_score && !form.ranking.score_expr.trim()) return '请填写评分公式';
    const checkFields = (group) => group.rules.every((node) =>
      node.condition ? checkFields(node) : builderSchema.value?.fields?.some((field) =>
        field.id === node.id && field.operators.includes(node.operator)
      )
    );
    if (!checkFields(form.rules)) return '请重新选择当前引擎支持的字段和操作符';
    const errors = validateRuleJson(form.rules);
    if (errors.length > 0) {
      return errors[0];
    }
    if (form.ruleAttribute === 'single_merchant' && !form.actions[0]?.paypalAccountNo) {
      return '请选择单商户收单账号';
    }
  };

  const handleSave = () => {
    formRef.value?.validate?.((valid, invalidFields) => {
      if (!valid) {
        scrollToFirstFormError(formRef, invalidFields, '.el-drawer__body');
        return;
      }
      const error = validateConfig();
      if (error) {
        ElMessage.error(error);
        document.querySelector('.el-drawer__body .rule-builder-section')?.scrollIntoView?.({
          behavior: 'smooth',
          block: 'center'
        });
        return;
      }
      loading.value = true;
      const payload = {
        engine: form.engine,
        ranking: {
          ...form.ranking,
          channels: form.ranking.channel_mode === 'AUTO' ? [] : form.ranking.channels,
          base_weights: Object.fromEntries(Object.entries(form.ranking.base_weights).filter(([, value]) => Number.isInteger(value))),
          score_expr: form.ranking.enable_dynamic_score ? form.ranking.score_expr : undefined
        },
        engineVersion: schema.value.engineVersion,
        schemaVersion: schema.value.schemaVersion,
        mchNo: form.mchNo,
        appNo: form.appNo,
        ruleName: form.ruleName,
        ruleDesc: form.ruleDesc,
        ruleAttribute: form.ruleAttribute,
        priority: form.priority,
        rules: form.rules,
        actions: form.actions
      };
      const saveOrUpdate = isUpdate.value
        ? updateRoutingRule(form.id, payload)
        : addRoutingRule(payload);
      saveOrUpdate
        .then((msg) => {
          if (unmounted) return;
          loading.value = false;
          ElMessage.success(msg);
          emit('done');
        })
        .catch((e) => {
          if (unmounted) return;
          loading.value = false;
          ElMessage.error(e.message);
        });
    });
  };



  // 编辑模式：加载详情数据
  if (props.data?.id) {
    detailLoading.value = true;
    getRoutingRule(props.data.id)
      .then((data) => {
        if (unmounted) return;
        assignData(data);
        detailLoading.value = false;
      })
      .catch((e) => {
        if (unmounted) return;
        detailLoading.value = false;
        ElMessage.error(e.message);
      });
  } else {
    handleAttributeChange();
  }
</script>

<style lang="scss" scoped>
  .drawer-body {
    padding: 0 4px;
    overflow-y: auto;
  }



  .edit-card {
    margin-bottom: 16px;
    border-radius: 12px;
    background: var(--el-bg-color);
    box-shadow: 0 8px 24px rgb(15 23 42 / 5%);
    transition:
      box-shadow 0.2s ease,
      transform 0.2s ease;
  }

  .edit-card:hover,
  .edit-card:focus-within {
    box-shadow: 0 12px 30px rgb(15 23 42 / 8%);
    transform: translateY(-1px);
  }

  .card-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    padding: 18px 20px 4px;
  }

  .card-title {
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--el-text-color-primary);
    font-size: 15px;
    font-weight: 700;
  }

  .card-title em {
    color: var(--el-text-color-placeholder);
    font-size: 12px;
    font-style: normal;
    font-weight: 400;
  }

  .section-bar {
    width: 4px;
    height: 20px;
    border-radius: 4px;
    background: var(--el-color-primary);
  }

  .card-body {
    padding: 12px 20px 20px;
  }

  .rule-builder-section {
    padding-top: 22px;
  }

  .builder-block {
    position: relative;
  }

  .builder-title {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 14px;
    color: var(--el-text-color-primary);
    font-weight: 600;
  }

  .builder-title em {
    color: var(--el-text-color-secondary);
    font-size: 12px;
    font-style: normal;
    font-weight: 400;
  }

  .then-divider {
    display: flex;
    align-items: center;
    max-width: 920px;
    margin: 28px 0 24px;
    color: var(--el-text-color-placeholder);
    font-size: 12px;
    font-weight: 700;
  }

  .then-divider::before,
  .then-divider::after {
    flex: 1;
    height: 1px;
    background: var(--el-border-color-lighter);
    content: '';
  }

  .then-divider span {
    padding: 0 14px;
  }

  .action-row + .action-row, .weight-settings {
    margin: 14px 0;
  }

  .weight-settings summary {
    cursor: pointer;
    color: var(--el-color-primary);
  }

  .weight-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(230px, 1fr));
    gap: 12px;
    margin-top: 12px;
  }

  .weight-grid label {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }

  .weight-grid .el-input-number { width: 120px; }
  .score-hint { color: var(--el-text-color-secondary); font-size: 12px; overflow-wrap: anywhere; }
  .action-row .action-label { flex-shrink: 0; }

  .action-row {
    display: flex;
    max-width: 720px;
    align-items: center;
    gap: 12px;
  }

  .action-label {
    width: 112px;
    color: var(--el-text-color-regular);
  }

  .action-operator {
    width: 140px;
  }

  .action-value {
    width: 320px;
  }

  :deep(.el-form-item__label) {
    color: var(--el-text-color-regular);
    font-weight: 600;
  }

  @media (max-width: 768px) {
    .card-head {
      align-items: flex-start;
      flex-direction: column;
    }

    .action-row {
      align-items: stretch;
      flex-direction: column;
    }

    .action-label,
    .action-operator,
    .action-value {
      width: 100%;
    }
  }
</style>
