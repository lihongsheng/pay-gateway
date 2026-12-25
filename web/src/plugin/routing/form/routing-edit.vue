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
              <em>优先级越高，越先匹配</em>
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
                    @change="form.then.accounts = []"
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
              <el-col :xs="24" :md="18">
                <el-form-item label="规则描述" prop="ruleDesc">
                  <el-input
                    v-model.trim="form.ruleDesc"
                    maxlength="500"
                    show-word-limit
                    :rows="2"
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
              <span class="phase">WHEN</span><span>匹配条件</span>
              <em>支持多层 AND / OR 组合</em>
            </div>
          </div>
          <div class="card-body rule-builder-section">
            <el-form-item label="执行引擎">
              <el-select v-model="form.engine" :disabled="!isPlatform" style="max-width: 260px">
                <el-option v-for="engine in schema?.engines || []" :key="engine.value"
                  :label="engine.label" :value="engine.value" />
              </el-select>
            </el-form-item>
            <el-alert type="info" :closable="false"
              title="按优先级从高到低采用首条匹配规则。人民币 100 元填 10000 分，成功率 95% 填 9500 基点。无请求时成功率未知。" />
            <div class="builder-block">
              <RuleBuilder
                v-model="form.rules"
                :external-schema="schema"
                :disabled="false"
              />
            </div>
          </div>
        </section>

        <section ref="thenSection" class="edit-card">
          <div class="card-head">
            <div class="card-title">
              <span class="section-bar"></span>
              <span class="phase">THEN</span><span>执行动作</span>
              <em>各项限制同时生效，按评分从高到低选择可用账号</em>
            </div>
          </div>
          <div class="card-body action-block">
              <div class="action-row">
                <div class="action-label">收单账号</div>
                <el-select v-model="form.then.account_mode" class="action-operator" aria-label="收单账号模式"
                  @change="form.then.accounts = []">
                  <el-option label="自动分配" value="AUTO" />
                  <el-option label="指定账号" value="SPECIFY" />
                </el-select>
                <el-select v-if="form.then.account_mode === 'SPECIFY'" v-model="form.then.accounts"
                  filterable multiple clearable class="action-value" :loading="accountsLoading" :disabled="!form.appNo"
                  :placeholder="form.appNo ? '请选择收单账号，可多选' : '请先选择应用'">
                  <el-option v-for="account in availableAccounts" :key="account.accountNo"
                    :label="[account.accountNo, account.accountName || account.accountEmail].filter(Boolean).join(' / ')"
                    :value="account.accountNo" />
                </el-select>
                <span v-else class="action-hint">按账号可用性、额度和评分自动分配</span>
              </div>
              <div class="action-row">
                <div class="action-label">支付方式</div>
                <el-select v-model="specifyMethods" class="action-operator" aria-label="支付方式模式"
                  @change="form.then.payment_methods = []">
                  <el-option label="全部支付方式" :value="false" />
                  <el-option label="指定支付方式" :value="true" />
                </el-select>
                <el-select v-if="specifyMethods" v-model="form.then.payment_methods" filterable multiple clearable
                  placeholder="请选择支付方式，可多选" class="action-value">
                  <el-option v-for="item in paymentMethods" :key="item.value" v-bind="item" />
                </el-select>
                <span v-else class="action-hint">允许所有可用支付方式</span>
              </div>
              <div class="action-row">
                <div class="action-label">支付渠道</div>
                <el-select v-model="form.then.channel_mode" class="action-operator" aria-label="支付渠道模式"
                  @change="form.then.channels = []">
                  <el-option label="自动选择" value="AUTO" />
                  <el-option label="指定支付渠道" value="SPECIFY_CHANNEL" />
                </el-select>
                <el-select v-if="form.then.channel_mode === 'SPECIFY_CHANNEL'" v-model="form.then.channels"
                  filterable multiple clearable placeholder="请选择支付渠道，可多选" class="action-value">
                  <el-option v-for="item in schema?.channels" :key="item.value" v-bind="item" />
                </el-select>
                <span v-else class="action-hint">所有可用渠道参与评分</span>
              </div>
              <details class="weight-settings">
                <summary>渠道基础权重（默认 0）</summary>
                <div class="weight-grid">
                  <label v-for="item in schema?.channels" :key="item.value">
                    {{ item.label }}
                    <el-input-number v-model="form.then.base_weights[item.value]" :precision="0"
                      :min="0" :max="10000" controls-position="right" placeholder="0" />
                  </label>
                </div>
              </details>
              <div class="action-row">
                <div class="action-label">自定义评分</div>
                <el-switch v-model="form.then.enable_dynamic_score" />
                <el-input v-if="form.then.enable_dynamic_score" v-model="form.then.score_expr"
                  type="textarea" :rows="2" placeholder="clamp(base_weight + success_rate / 100, 0, 120)" />
              </div>
              <p class="score-hint">
                默认按基础权重 + 当日成功率（百分制）降序排列。
                <template v-if="form.then.enable_dynamic_score">
                  可用 base_weight、success_rate（基点）、total_requests、success_requests、四则运算和 clamp(值, 下限, 上限)。
                </template>
              </p>
          </div>
        </section>
      </el-form>
    </div>

  </ActionDrawer>
</template>

<script setup>
  import { createThen, serializeThen, validateThen } from './then-action.js';
  import ActionDrawer from '@/components/ActionDrawer.vue'
  import { computed, reactive, ref, onUnmounted, onMounted, watch } from 'vue';
  import { ElMessage } from 'element-plus';
  import { scrollToFirstFormError } from './user-form-data.js';
  import {
    addRoutingRule,
    updateRoutingRule,
    getRoutingRule,
    listAvailableAccounts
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

  const { schema, loading: schemaLoading } = useRuleSchema();

  const accountsLoading = ref(false);
  const specifyMethods = ref(false);
  const thenSection = ref(null);
  const paymentMethods = computed(() =>
    schema.value?.fields?.find(field => field.id === 'payment_method')?.values ?? []
  );

  const form = reactive({
    engine: isPlatform.value ? 'expr' : 'builtin',
    then: createThen(),
    id: void 0,
    mchNo: '',
    appNo: '',
    ruleName: '',
    ruleDesc: '',
    priority: 100,
    rules: createGroupRule()
  });

  const rules = reactive({
    mchNo: [{ required: true, message: '请选择商户', trigger: 'change' }],
    appNo: [{ required: true, message: '请选择应用', trigger: 'change' }],
    ruleName: [{ required: true, message: '请输入规则名称', trigger: 'blur' }],
    ruleDesc: [{ required: true, message: '请输入规则描述', trigger: 'blur' }],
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
    form.then.accounts = [];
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
    accountsLoading.value = false;
    if (!form.appNo || form.then.account_mode !== 'SPECIFY') return;
    accountsLoading.value = true;
    try {
      const data = await listAvailableAccounts({
        ruleId: form.id, mchNo: form.mchNo, appNo: form.appNo
      });
      if (unmounted || request !== accountRequest) return;
      availableAccounts.value = data ?? [];
    } catch (e) {
      if (!unmounted && request === accountRequest) ElMessage.error(e.message);
    } finally {
      if (request === accountRequest) accountsLoading.value = false;
    }
  };
  watch(() => [form.appNo, form.mchNo, form.then.account_mode], loadAvailableAccounts);

  const assignData = (data) => {
    form.id = data.id;
    form.engine = data.engine;
    form.then = createThen(data.then);
    specifyMethods.value = form.then.payment_methods.length > 0;
    form.mchNo = data.mchNo ?? '';
    form.appNo = data.appNo ?? '';
    form.ruleName = data.ruleName ?? '';
    form.ruleDesc = data.ruleDesc ?? '';
    form.priority = data.priority ?? 100;

    form.rules = data.rules ?? createGroupRule();

    if (form.mchNo) {
      loadAppList(form.mchNo);
    } else if (!isPlatform.value) {
      loadAppListForMch();
    }
  };

  const validateConfig = () => {
    const checkFields = (group) => group.rules.every((node) =>
      node.condition ? checkFields(node) : schema.value?.fields?.some((field) =>
        field.id === node.id && field.operators.includes(node.operator)
      )
    );
    if (!checkFields(form.rules)) return '请重新选择当前引擎支持的字段和操作符';
    const errors = validateRuleJson(form.rules);
    if (errors.length > 0) {
      return errors[0];
    }
  };

  const validateActions = () => {
    if (specifyMethods.value && !form.then.payment_methods.length) return '请选择支付方式';
    if (form.then.account_mode === 'SPECIFY') {
      if (accountsLoading.value) return '正在加载收单账号，请稍后保存';
      if (form.then.accounts.some(no => !availableAccounts.value.some(a => a.accountNo === no))) {
        return '所选收单账号不可用，请重新选择';
      }
    }
    return validateThen(form.then);
  };

  const handleSave = () => {
    formRef.value?.validate?.((valid, invalidFields) => {
      if (!valid) {
        scrollToFirstFormError(formRef, invalidFields, '.el-drawer__body');
        return;
      }
      const conditionError = validateConfig();
      const error = conditionError || validateActions();
      if (error) {
        ElMessage.error(error);
        const section = conditionError ? document.querySelector('.el-drawer__body .rule-builder-section') : thenSection.value;
        section?.scrollIntoView?.({
          behavior: 'smooth',
          block: 'center'
        });
        return;
      }
      loading.value = true;
      const payload = {
        engine: form.engine,
        then: serializeThen(form.then),
        engineVersion: schema.value.engineVersion,
        schemaVersion: schema.value.schemaVersion,
        mchNo: form.mchNo,
        appNo: form.appNo,
        ruleName: form.ruleName,
        ruleDesc: form.ruleDesc,
        priority: form.priority,
        rules: form.rules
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

  .phase {
    color: var(--el-color-primary);
    font-size: 13px;
    letter-spacing: .06em;
  }

  .action-hint {
    color: var(--el-text-color-secondary);
    font-size: 13px;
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
    grid-template-columns: repeat(auto-fit, minmax(min(230px, 100%), 1fr));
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
    max-width: 100%;
    align-items: center;
    gap: 12px;
  }

  .action-label {
    width: 112px;
    color: var(--el-text-color-regular);
  }

  .action-operator {
    width: 164px;
    flex-shrink: 0;
  }

  .action-value {
    flex: 1;
    min-width: 0;
  }

  :deep(.el-form-item__label) {
    color: var(--el-text-color-regular);
    font-weight: 600;
  }

  @media (max-width: 768px) {
    .card-title { flex-wrap: wrap; }
    .card-title em { width: 100%; }
    .action-value { flex: auto; }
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
