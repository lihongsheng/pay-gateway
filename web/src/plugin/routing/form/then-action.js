export function createThen(action = {}) {
  return {
    account_mode: 'AUTO', accounts: [],
    payment_methods: [], channel_mode: 'AUTO', channels: [],
    base_weights: {}, enable_dynamic_score: false, score_expr: 'base_weight + success_rate / 100',
    ...action
  };
}

export function serializeThen(action) {
  return {
    ...action,
    accounts: action.account_mode === 'SPECIFY' ? action.accounts : [],
    channels: action.channel_mode === 'SPECIFY_CHANNEL' ? action.channels : [],
    base_weights: Object.fromEntries(Object.entries(action.base_weights).filter(([, weight]) =>
      Number.isInteger(weight) && weight !== 0
    )),
    score_expr: action.enable_dynamic_score ? action.score_expr.trim() : undefined
  };
}

export function actionTags(action = {}) {
  const tags = [];
  if (action.accounts?.length) tags.push('指定账号');
  if (action.payment_methods?.length) tags.push('指定支付方式');
  if (action.channels?.length) tags.push('指定支付渠道');
  if (Object.values(action.base_weights ?? {}).some(weight => weight > 0)) tags.push('基础权重');
  if (action.enable_dynamic_score) tags.push('自定义评分');
  return tags.length ? tags : ['默认分配'];
}

export function validateThen(action) {
  const a = serializeThen(action);
  if (a.account_mode === 'SPECIFY' && !a.accounts.length) return '请选择收单账号';
  if (a.channel_mode === 'SPECIFY_CHANNEL' && !a.channels.length) return '请选择支付渠道';
  if (a.enable_dynamic_score && !a.score_expr) return '请填写评分公式';
  if (!a.accounts.length && !a.payment_methods.length && !a.channels.length &&
      !Object.keys(a.base_weights).length && !a.enable_dynamic_score) {
    return '请至少指定一项执行动作，如指定账号、支付方式、支付渠道、设置非零基础权重或开启自定义评分';
  }
}
