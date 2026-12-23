<script setup>
import { computed, ref, onMounted, onUnmounted } from 'vue'
import QRCode from 'qrcode'
import { names, wallet, callback, checkoutURL, session, exchange, confirmPayment, excludeAccount } from './wallet'

const order = ref(null)
const busy = ref(false)
const qr = ref('')
const note = ref('')
const copied = ref(false)
const remaining = ref(0)
const paused = ref(false)
const authorized = ref(false)
const canceled = ref(false)
let deadline = 0, clock, poll, until
let loading = false
const states = { 2: '支付结果确认中', 3: '支付成功', 4: '支付失败', 5: '订单已取消', 6: '订单已关闭', 7: '已退款', 8: '等待确认', 9: '等待付款', 10: '订单已过期' }
const pending = computed(() => [2, 8, 9].includes(order.value?.status))
const payable = computed(() => [1, 11].includes(order.value?.status) && remaining.value > 0)
const methods = computed(() => order.value?.methods.filter(m => names[m]) || [])
const embedded = computed(() => wallet && methods.value.includes(wallet))
const title = computed(() => states[order.value.status] || (remaining.value ? '暂时无法支付' : states[10]))
const amount = computed(() => {
  const { total, currency } = order.value.amount
  const formatted = Math.floor(total / 100).toLocaleString('zh-CN') + '.' + String(total % 100).padStart(2, '0')
  return (!currency || currency === 'CNY' ? '¥' : currency + ' ') + formatted
})
const timer = computed(() => [Math.floor(remaining.value / 60), remaining.value % 60]
  .map(n => String(n).padStart(2, '0')).join(':'))

function tick() {
  remaining.value = Math.max(0, Math.ceil((deadline - Date.now()) / 1000))
}
function schedule() {
  clearTimeout(poll)
  if (document.hidden || busy.value || !(pending.value || (payable.value && !embedded.value))) return
  paused.value = Date.now() >= until
  if (!paused.value) poll = setTimeout(() => refresh(true), pending.value ? 2500 : 5000)
}
async function refresh(quiet = false, first = false) {
  if (loading || busy.value) return
  loading = true
  if (!quiet) {
    paused.value = false
    until = Date.now() + 180000
  }
  try {
    const old = order.value
    let data = await session(quiet)
    if (quiet && [1, 11].includes(data.status)) {
      if (old?.status !== data.status) data = await session(false)
      else data.methods = old.methods
    }
    order.value = data
    if (!pending.value) canceled.value = false
    deadline = Date.now() + (data.expires_at - data.server_time) * 1000
    tick()
    if (!pending.value || (!quiet && !canceled.value)) note.value = ''
    if (first && embedded.value && callback && payable.value) {
      busy.value = true
      try {
        await exchange()
        authorized.value = true
      } catch (err) {
        if (err.code === 41101) excludeAccount()
        note.value = '钱包授权未完成，请重新授权。'
      }
    }
    if (payable.value && !embedded.value && methods.value.length && !qr.value) {
      qr.value = await QRCode.toDataURL(checkoutURL, { width: 600, margin: 4, color: { dark: '#131e36' } })
    }
  } catch {
    note.value = order.value ? '暂时无法更新，请稍后刷新支付状态。' : '无法获取订单，请检查支付链接或联系商户。'
  } finally {
    loading = false
    busy.value = false
    schedule()
  }
}
async function pay(resume = false) {
  if (busy.value || loading || !remaining.value) return
  if (resume ? !pending.value || !canceled.value : !embedded.value || !payable.value) return
  canceled.value = false
  busy.value = true
  note.value = ''
  let message = ''
  try {
    const result = await confirmPayment(resume)
    if (!authorized.value) return
    if (result === 'canceled') {
      canceled.value = true
      message = '已取消钱包付款，请核对订单状态。'
    }
  } catch (err) {
    if (err.code === 41203) {
      excludeAccount()
      authorized.value = false
    }
    message = '当前未能完成付款，请核对订单状态后再试。'
  } finally {
    busy.value = false
  }
  await refresh()
  if (order.value.status !== 3 && message) note.value = message
}
async function copyOrder() {
  try {
    await navigator.clipboard.writeText(order.value.order_no)
    copied.value = true
    setTimeout(() => { copied.value = false }, 1800)
  } catch {
    note.value = '请长按或选中订单号复制。'
  }
}
function resume() {
  if (!document.hidden && (pending.value || payable.value)) refresh()
}
onMounted(() => {
  refresh(false, true)
  clock = setInterval(tick, 1000)
  document.addEventListener('visibilitychange', resume)
})
onUnmounted(() => {
  clearInterval(clock)
  clearTimeout(poll)
  document.removeEventListener('visibilitychange', resume)
})
</script>

<template>
  <main>
    <header>
      <strong><svg viewBox="0 0 32 32" class="brand" aria-hidden="true"><rect width="32" height="32" rx="10" fill="#415cff"/><path d="M9 24V9h10a5 5 0 0 1 0 10h-5" stroke="white" stroke-width="4" fill="none"/><circle cx="21" cy="24" r="2" fill="#80eddd"/></svg>Pay Gateway</strong>
      <span><svg viewBox="0 0 24 24"><path d="M12 2 4 5v6q0 7 8 11 8-4 8-11V5zM8 11l3 3 5-5"/></svg>安全收银台</span>
    </header>
    <section v-if="order">
      <article>
        <div class="merchant"><svg viewBox="0 0 24 24"><path d="M4 11v10h16V11M3 8l2-5h14l2 5a3 3 0 0 1-6 0 3 3 0 0 1-6 0 3 3 0 0 1-6 0ZM9 21v-7h6v7"/></svg>{{ order.merchant || '商户订单' }}</div>
        <small>{{ order.status === 3 ? '实付金额' : '订单金额' }}</small>
        <div class="amount">{{ amount }}</div>
        <div class="details">
          <small>订单内容</small>
          <b>{{ order.subject }}</b>
          <p v-if="order.description && order.description !== order.subject">{{ order.description }}</p>
          <small>商户订单号</small>
          <div class="number">{{ order.order_no }}
            <button aria-label="复制订单号" @click="copyOrder">
              <span v-if="copied">已复制</span>
              <svg v-else viewBox="0 0 24 24"><rect x="8" y="8" width="12" height="13" rx="2"/><path d="M15 5V4q0-1-2-1H5q-2 0-2 2v9q0 2 2 2"/></svg>
            </button>
          </div>
        </div>
        <div v-if="payable" class="timer"><svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>剩余支付时间 <b>{{ timer }}</b></div>
      </article>
      <aside aria-live="polite">
        <template v-if="payable && methods.length">
          <h1>{{ embedded ? '确认付款' : '扫码支付' }}</h1>
          <div class="wallets">
            <span v-for="m in (embedded ? [wallet] : methods)" :key="m">
              <i :class="{ wx: m === 2 }">{{ m === 1 ? '支' : '微' }}</i>{{ names[m] }}
            </span>
          </div>
          <template v-if="embedded">
            <p>{{ authorized ? '请核对商户名称和订单金额' : '授权后，请在收银台确认付款' }}</p>
            <button class="pay" :disabled="busy" @click="pay()">{{ busy ? '正在处理…' : authorized ? '确认支付 ' + amount : '使用' + names[wallet] + '授权' }}</button>
          </template>
          <template v-else>
            <img v-if="qr" :src="qr" alt="订单付款二维码">
            <p>请使用{{ methods.map(m => names[m]).join('或') }}扫一扫</p>
          </template>
        </template>
        <template v-else>
          <div class="symbol" :class="{ success: order.status === 3 }">{{ order.status === 3 ? '✓' : pending ? '…' : '!' }}</div>
          <h1>{{ payable ? '暂无可用支付方式' : title }}</h1>
          <p>{{ payable ? '请联系商户或稍后再试' : pending ? '请在钱包内核对付款结果，避免重复支付' : order.status === 3 ? '支付已完成，可返回商户查看订单' : '如有疑问，请联系商户' }}</p>
          <button v-if="pending && canceled && remaining" class="pay" :disabled="busy" @click="pay(true)">继续支付 {{ amount }}</button>
          <a class="pay" v-if="order.status === 3 && order.return_url" :href="order.return_url" rel="noreferrer">返回商户</a>
        </template>
        <p class="note" v-if="note">{{ note }}</p>
        <button class="refresh" v-if="pending || (payable && !embedded) || order.status === 10 || [1, 11].includes(order.status) && !remaining" @click="refresh()">
          <svg viewBox="0 0 24 24"><path d="M20 9a8.5 8.5 0 1 0 0 6M20 3v6h-6"/></svg>{{ paused ? '继续查询支付结果' : '刷新支付状态' }}
        </button>
      </aside>
    </section>
    <aside v-else class="empty" role="status">
      <h1>{{ note ? '无法打开收银台' : '正在获取订单…' }}</h1>
      <p v-if="note">{{ note }}</p>
      <button v-if="note" class="refresh" @click="refresh(false, true)">重新加载</button>
    </aside>
  </main>
</template>
