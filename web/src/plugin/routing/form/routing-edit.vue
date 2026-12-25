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
            </div>
          </div>
          <div class="card-body action-block">
            <el-radio-group v-model="form.then.mode" class="mode-options" aria-label="执行模式" @change="changeMode">
              <el-radio v-for="(item, key) in modes" :key="key" :value="key" border>{{ item.label }}</el-radio>
            </el-radio-group>
            <p class="action-hint">{{ mode.hint }}</p>
            <div v-if="mode.account" class="action-row">
              <div class="action-label">收单账号</div>
              <el-select v-model="form.then.accounts" filterable multiple clearable class="action-value"
                aria-label="收单账号" :loading="accountsLoading" :disabled="!form.appNo"
                no-data-text="该应用暂无可用的收单账号"
                :placeholder="form.appNo ? '按优先顺序选择收单账号，可多选' : '请先选择应用'">
                <el-option v-for="account in availableAccounts" :key="account.accountNo"
                  :label="[account.accountName, account.accountNo, account.channel].filter(Boolean).join(' / ')"
                  :value="account.accountNo" />
              </el-select>
            </div>
            <template v-else>
              <div v-if="mode.methods" class="action-row">
                <div class="action-label">支付方式</div>
                <el-select v-model="form.then.payment_methods" filterable multiple clearable aria-label="支付方式"
                  placeholder="请选择支付方式，可多选" class="action-value">
                  <el-option v-for="item in paymentMethods" :key="item.value" v-bind="item" />
                </el-select>
              </div>
              <div v-if="mode.channels" class="action-row">
                <div class="action-label">支付渠道</div>
                <el-select v-model="form.then.channels" filterable multiple clearable aria-label="支付渠道"
                  placeholder="请选择支付渠道，可多选" class="action-value">
                  <el-option v-for="item in schema?.channels" :key="item.value" v-bind="item" />
                </el-select>
              </div>
              <div class="action-row">
                <div class="action-label">调度策略</div>
                <el-radio-group v-model="form.then.dispatch" aria-label="调度策略">
                  <el-radio-button value="TOP_SCORE">最高分优先</el-radio-button>
                  <el-radio-button value="WEIGHTED_RANDOM">加权随机</el-radio-button>
                </el-radio-group>
              </div>
              <details class="weight-settings">
                <summary>渠道基础权重（默认 {{ schema?.defaultChannelWeight }}）</summary>
                <div v-if="weightChannels.length" class="weight-grid">
                  <label v-for="item in weightChannels" :key="item.value">
                    {{ item.label }}
                    <el-input-number :model-value="form.then.base_weights[item.value] ?? schema.defaultChannelWeight"
                      :precision="0" :min="1" :max="schema.maxChannelWeight" controls-position="right"
                      :value-on-clear="schema.defaultChannelWeight"
                      @update:model-value="value => form.then.base_weights[item.value] = value" />
                  </label>
                </div>
                <p v-else class="action-hint">请先选择支付渠道。</p>
              </details>
              <div class="action-row">
                <div class="action-label">自定义评分</div>
                <el-switch v-model="form.then.enable_dynamic_score" aria-label="自定义评分" />
                <el-input v-if="form.then.enable_dynamic_score" v-model="form.then.score_expr"
                  type="textarea" :rows="2" placeholder="base_weight + success_rate / 100" />
              </div>
              <p class="score-hint">
                <template v-if="form.then.dispatch === 'WEIGHTED_RANDOM'">
                  按渠道{{ form.then.enable_dynamic_score ? '最高账号评分' : '基础权重' }}随机分配，再使用该渠道评分最高的账号。
                </template>
                <template v-else>优先使用评分最高的可用账号。</template>
                <template v-if="form.then.enable_dynamic_score">
                  可用 base_weight、success_rate（基点）、total_requests、success_requests、四则运算和 clamp(值, 下限, 上限)。
                </template>
                <template v-else>默认评分为基础权重 + 当日成功率（百分制）。</template>
              </p>
            </template>
          </div>
        </section>
      </el-form>
    </div>

  </ActionDrawer>
</template>

<script setup>
  import { modes, createThen, serializeThen, validateThen } from './then-action.js';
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

  const mode = computed(() => modes[form.then.mode] ?? {});
  const weightChannels = computed(() => (schema.value?.channels ?? []).filter(item =>
    !mode.value.channels || form.then.channels.includes(item.value)
  ));

  const changeMode = () => {
    const action = form.then;
    if (mode.value.account) {
      form.then = createThen({ mode: action.mode });
      return;
    }
    action.accounts = [];
    if (!mode.value.methods) action.payment_methods = [];
    if (!mode.value.channels) action.channels = [];
  };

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
    if (!form.appNo || !mode.value.account) return;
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
  watch(() => [form.appNo, form.mchNo, form.then.mode], loadAvailableAccounts);

  const assignData = (data) => {
    form.id = data.id;
    form.engine = data.engine;
    form.then = createThen(data.then);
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
    if (mode.value.account) {
      if (accountsLoading.value) return '正在加载收单账号，请稍后保存';
      if (form.then.accounts.some(no => !availableAccounts.value.some(a => a.accountNo === no))) {
        return '所选收单账号不可用，请重新选择';
      }
    }
    return validateThen(form.then, schema.value.maxChannelWeight);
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
        then: serializeThen(form.then, schema.value.defaultChannelWeight),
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
    margin: 10px 0 18px;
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

  .mode-options {
    display: flex;
    gap: 8px;
    justify-content: flex-start;
  }

  .mode-options :deep(.el-radio.is-bordered) {
    margin: 0;
    padding-inline: 12px;
    border-radius: 8px;
    min-height: 36px;
    height: auto;
  }

  .mode-options :deep(.is-checked) {
    background: var(--el-color-primary-light-9);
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
    .mode-options :deep(.el-radio.is-bordered) { width: 100%; }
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
    .action-value {
      width: 100%;
    }
  }
</style>
