const params = new URLSearchParams(location.search)
const prefix = location.pathname.replace(/\/payment\/web\/public\/cashier\.html$/, '')
const identity = { token: params.get('action_token'), order_no: params.get('order_no') }
export const wallet = /MicroMessenger/i.test(navigator.userAgent) ? 2 :
  /AlipayClient/i.test(navigator.userAgent) ? 1 : 0
export const names = { 1: '支付宝', 2: '微信支付' }
const device = wallet === 2 ? 'Wechat' : 'Alipay'
const method = { payment_method: wallet, payment_product: 3, device }
const account = params.get('account_no')
const code = params.get(wallet === 2 ? 'code' : 'auth_code')
let openId = ''
let excluded = params.get('filter_account_no') || ''

// Never encode wallet identity, OAuth codes or unrelated query parameters in the QR.
const link = new URL(location.pathname, location.origin)
link.search = new URLSearchParams({ action: 'hub', action_token: identity.token, order_no: identity.order_no })
export const checkoutURL = link.href
export const callback = wallet && params.get('action') === 'oauth'
if (callback) history.replaceState(null, '', checkoutURL)

async function request(path, data, post = false) {
  const abort = new AbortController()
  const timeout = setTimeout(() => abort.abort(), 18000)
  try {
    const url = prefix + '/public/v1/' + path
    const res = await fetch(post ? url : url + '?' + new URLSearchParams(data), {
      cache: 'no-store', credentials: 'omit', signal: abort.signal,
      ...(post && { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(data) })
    })
    if (!res.ok) throw new Error()
    const result = await res.json()
    if (result.code !== 0) throw Object.assign(new Error(), { code: result.code })
    return result.data
  } finally {
    clearTimeout(timeout)
  }
}

export async function session(statusOnly) {
  if (!identity.token || !identity.order_no) throw new Error()
  const order = await request('cashier/session', { ...identity, status_only: statusOnly })
  if (order.order_no !== identity.order_no || !Number.isSafeInteger(order.amount.total) ||
      order.amount.total <= 0 || !Number.isInteger(order.status)) throw new Error()
  return order
}

export async function authorize() {
  const target = new URL(await request('cashier/redirect', { ...identity, ...method, filter_account_no: excluded }))
  const origin = wallet === 2 ? 'https://open.weixin.qq.com' : 'https://openauth.alipay.com'
  if (target.origin !== origin) throw new Error()
  location.assign(target.href)
}

export async function exchange() {
  if (!code || !account) throw new Error()
  openId = await request('aggregate/user/auth', {
    ...method, token: identity.token, account_no: account, auth_code: code
  })
  if (!openId) throw new Error()
}

export function excludeAccount() {
  openId = ''
  excluded = [...new Set([...excluded.split(','), account].filter(Boolean))].join(',')
}

function ready() {
  const key = wallet === 2 ? 'WeixinJSBridge' : 'AlipayJSBridge'
  if (window[key]) return Promise.resolve(window[key])
  return new Promise((resolve, reject) => {
    const done = () => {
      clearTimeout(timeout)
      document.removeEventListener(key + 'Ready', done)
      if (window[key]) resolve(window[key])
      else reject(new Error())
    }
    const timeout = setTimeout(done, 5000)
    document.addEventListener(key + 'Ready', done)
  })
}

let canceledPayment
export async function confirmPayment(resume = false) {
  if (!openId) return authorize()
  const bridge = await ready()
  const payment = resume ? canceledPayment : await request('cashier/payment', {
    ...identity, ...method, account_no: account, open_id: openId, scene_info: { device },
    request_id: 'C' + Date.now() + crypto.getRandomValues(new Uint32Array(1))[0]
  }, true)
  canceledPayment = null
  if (!payment || payment.order_no !== identity.order_no || ![2, 8, 9].includes(payment.status)) return
  // Wallet callbacks are only hints. The session endpoint determines the outcome.
  return new Promise(resolve => {
    const timeout = setTimeout(() => resolve('unknown'), 60000)
    const finish = canceled => {
      clearTimeout(timeout)
      if (canceled) canceledPayment = payment
      resolve(canceled ? 'canceled' : 'check')
    }
    const fields = payment.action?.parameters
    if (wallet === 2 && fields?.paySign) {
      bridge.invoke('getBrandWCPayRequest', fields, res => finish(res.err_msg?.endsWith(':cancel')))
    } else if (wallet === 1 && payment.out_trade_no) {
      bridge.call('tradePay', { tradeNO: payment.out_trade_no }, res => finish(String(res.resultCode) === '6001'))
    } else finish(false)
  })
}
