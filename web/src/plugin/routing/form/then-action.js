export const modes = {
  AUTO_ASSIGN: { label: '默认分配', hint: '从当前订单所有可用收单账号中选择。' },
  SPECIFY_ACCOUNT: { label: '指定收单账号', account: true, hint: '按选择顺序使用首个可用账号。账号全部不可用时停止选路。' },
  SPECIFY_METHOD: { label: '指定支付方式', methods: true, hint: '仅允许所选支付方式，渠道自动匹配。' },
  SPECIFY_CHANNEL: { label: '指定支付渠道', channels: true, hint: '只从所选渠道中选择支持当前订单的账号。' },
  SPECIFY_METHOD_CHANNEL: { label: '指定支付方式和渠道', methods: true, channels: true, hint: '支付方式和支付渠道必须同时满足所选范围。' }
};

export function createThen(action = {}) {
  return {
    mode: 'AUTO_ASSIGN', accounts: [], payment_methods: [], channels: [],
    dispatch: 'TOP_SCORE', base_weights: {},
    enable_dynamic_score: false, score_expr: 'base_weight + success_rate / 100',
    ...action
  };
}

export function serializeThen(action, defaultWeight) {
  const { mode } = action;
  const spec = modes[mode];
  if (spec.account) return { mode, accounts: action.accounts };
  const result = { mode, dispatch: action.dispatch };
  if (spec.methods) result.payment_methods = action.payment_methods;
  if (spec.channels) result.channels = action.channels;
  const weights = Object.entries(action.base_weights).filter(([channel, weight]) =>
    (!spec.channels || action.channels.includes(channel)) && weight != null && weight !== defaultWeight
  );
  if (weights.length) result.base_weights = Object.fromEntries(weights);
  if (action.enable_dynamic_score) {
    result.enable_dynamic_score = true;
    result.score_expr = action.score_expr.trim();
  }
  return result;
}

export function actionTags(action = {}) {
  const spec = modes[action.mode];
  if (!spec) return ['模式无效'];
  const tags = [spec.label];
  if (action.dispatch === 'WEIGHTED_RANDOM') tags.push('加权随机');
  if (Object.keys(action.base_weights ?? {}).length) tags.push('基础权重');
  if (action.enable_dynamic_score) tags.push('自定义评分');
  return tags;
}

export function validateThen(action, maxWeight) {
  const spec = modes[action.mode];
  if (!spec) return '请选择执行模式';
  if (spec.account) return action.accounts.length ? undefined : '请选择收单账号';
  if (spec.methods && !action.payment_methods.length) return '请选择支付方式';
  if (spec.channels && !action.channels.length) return '请选择支付渠道';
  if (action.enable_dynamic_score && !action.score_expr.trim()) return '请填写评分公式';
  for (const weight of Object.values(serializeThen(action).base_weights ?? {})) {
    if (!Number.isInteger(weight) || weight < 1 || weight > maxWeight) return '请检查渠道基础权重';
  }
}
