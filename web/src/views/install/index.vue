<template>
  <div class="standalone install">
    <ThemeToggle />
    <el-card class="box" shadow="never">
      <template #header>
        <h2><BrandMark />pay-gateway 安装向导</h2>
      </template>
      <el-steps :active="step" align-center finish-status="success">
        <el-step title="环境检测" />
        <el-step title="数据库配置" />
        <el-step title="服务配置" />
        <el-step :title="useExisting ? '接入已有系统' : '设置管理员'" />
      </el-steps>

      <!-- 1. 环境检测 -->
      <div v-if="step === 0" class="pane">
        <el-alert v-if="status" :type="status.installed ? 'warning' : 'info'" show-icon
                  :title="status.installed ? '系统已安装' : (status.db_connected ? 'DB 可连接，未初始化' : '尚未配置 DB 或无法连接')" />
        <el-button type="primary" :loading="loading" @click="step = 1">下一步</el-button>
      </div>

      <!-- 2. DB 配置 -->
      <div v-else-if="step === 1" class="pane">
        <el-form :model="db" label-position="top" :disabled="loading">
          <el-form-item label="驱动">
            <el-select v-model="db.driver" @change="onDriver">
              <el-option label="MySQL" value="mysql" />
              <el-option label="PostgreSQL" value="postgres" />
              <el-option label="SQLite" value="sqlite" />
            </el-select>
          </el-form-item>
          <template v-if="db.driver !== 'sqlite'">
            <el-form-item label="主机"><el-input v-model.trim="db.host" /></el-form-item>
            <el-form-item label="端口"><el-input-number v-model="db.port" :min="1" :max="65535" /></el-form-item>
            <el-form-item label="数据库用户名">
              <el-input v-model="db.username" name="db-username" autocomplete="off" />
            </el-form-item>
            <el-form-item label="数据库密码">
              <el-input v-model="db.password" name="db-password" autocomplete="off" show-password
                        :placeholder="isComposeUser ? '填写 YAML 中的 MYSQL_PASSWORD' : isLocalRoot ? '填写 MySQL 的 root 密码' : '填写数据库账号的密码'" />
            </el-form-item>
            <el-form-item label="数据库"><el-input v-model="db.database" /></el-form-item>
            <el-form-item label="字符集"><el-input v-model="db.charset" /></el-form-item>
          </template>
          <template v-else>
            <el-form-item label="文件路径"><el-input v-model="db.path" placeholder="请填写 SQLite 数据库文件路径" /></el-form-item>
          </template>
        </el-form>
        <el-button :disabled="loading" @click="step = 0">上一步</el-button>
        <el-button :loading="loading" @click="onCheck(false)">测试连接</el-button>
        <el-button v-if="db.driver !== 'sqlite'" :loading="loading" @click="onCheck(true)">连接并自动建库</el-button>
        <el-button type="primary" :disabled="loading || !checkResult?.db_connected" @click="step = 2">下一步</el-button>
        <el-alert v-if="checkResult" style="margin-top:12px" show-icon :closable="false"
                  :type="checkResult.db_connected ? 'success' : 'error'"
                  :title="connectionMessage" />
      </div>

      <!-- 3. 服务配置 -->
      <div v-else-if="step === 2" class="pane">
        <el-form label-position="top" @submit.prevent="nextToAdmin">
          <el-form-item class="wide" label="后端域名">
            <el-input v-model.trim="services.api_host" placeholder="https://api.example.com" />
            <small>用于支付和退款回调。请填写渠道可访问的完整地址，含协议和必要的代理路径。</small>
          </el-form-item>
          <h3 class="wide">Redis</h3>
          <el-form-item label="服务地址">
            <el-input v-model.trim="services.redis.addr" placeholder="redis:6379" />
          </el-form-item>
          <el-form-item label="数据库编号">
            <el-input-number v-model="services.redis.db" :min="0" :precision="0" />
          </el-form-item>
          <el-form-item class="wide" label="Redis 密码">
            <el-input v-model="services.redis.password" type="password" show-password autocomplete="new-password" placeholder="未设置密码时留空" />
          </el-form-item>
          <h3 class="wide">RabbitMQ</h3>
          <el-form-item class="wide">
            <el-radio-group v-model="customMQ" aria-label="消息队列配置">
              <el-radio-button :value="false">沿用部署配置</el-radio-button>
              <el-radio-button :value="true">手动配置</el-radio-button>
            </el-radio-group>
            <small v-if="!customMQ">沿用服务端配置或环境变量。未配置消息队列时，请选择手动配置。</small>
          </el-form-item>
          <template v-if="customMQ">
            <el-form-item label="服务地址">
              <el-input v-model.trim="rabbit.addr" placeholder="rabbitmq:5672" />
            </el-form-item>
            <el-form-item label="虚拟主机（VHost）">
              <el-input v-model="rabbit.vhost" placeholder="/" />
            </el-form-item>
            <el-form-item label="用户名"><el-input v-model.trim="rabbit.username" autocomplete="off" /></el-form-item>
            <el-form-item label="RabbitMQ 密码">
              <el-input v-model="rabbit.password" type="password" show-password autocomplete="new-password" />
            </el-form-item>
            <el-form-item class="wide">
              <el-checkbox v-model="rabbit.tls">启用 TLS（AMQPS，通常使用 5671 端口）</el-checkbox>
              <small>手动配置将优先于部署环境中的队列设置。</small>
            </el-form-item>
          </template>
        </el-form>
        <el-button @click="step = 1">上一步</el-button>
        <el-button type="primary" @click="nextToAdmin">下一步</el-button>
      </div>

      <!-- 4. 管理员 + 执行 -->
      <div v-else class="pane">
        <template v-if="!done">
          <el-alert v-if="useExisting" type="warning" show-icon :closable="false" style="margin-bottom:16px"
                    :title="'使用原平台超级管理员账号接入 ' + (db.driver === 'sqlite' ? db.path : db.database)"
                    description="接入时会同步表结构和插件，保留原有账号和密码。旧版本升级前请先备份数据库。" />
          <p v-else class="admin-help">请设置平台超级管理员账号和密码。安装时只创建你填写的账号，商户账号可登录后再添加。</p>
          <el-form ref="adminForm" :model="admin" :rules="adminRules" label-position="top" :disabled="loading" @submit.prevent>
            <el-form-item label="管理员账号" prop="username">
              <el-input v-model="admin.username" autocomplete="off" name="platform-account"
                        :placeholder="useExisting ? '输入原平台超级管理员账号' : '设置登录账号，3 到 32 个字符'" />
            </el-form-item>
            <el-form-item label="管理员密码" prop="password">
              <el-input v-model="admin.password" type="password" show-password
                        :autocomplete="useExisting ? 'current-password' : 'new-password'"
                        :placeholder="useExisting ? '输入原平台管理员密码' : '设置登录密码，6 到 64 个字符'" />
            </el-form-item>
            <template v-if="!useExisting">
              <el-form-item label="昵称"><el-input v-model="admin.nickname" /></el-form-item>
              <el-form-item label="邮箱"><el-input v-model="admin.email" /></el-form-item>
            </template>
          </el-form>
          <el-button :disabled="loading" @click="backToServices">上一步</el-button>
          <el-button type="primary" :loading="loading" @click="onInstall">
            {{ useExisting ? '接入已有系统' : '创建账号并安装' }}
          </el-button>
        </template>

        <el-table v-if="steps.length" :data="steps" size="small" style="margin-top:12px">
          <el-table-column prop="table" label="表/步骤" />
          <el-table-column prop="state" label="状态">
            <template #default="s">
              <el-tag :type="tagType(s.row.state)" size="small">{{ s.row.state }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="err" label="错误" />
        </el-table>

        <el-result v-if="done" icon="success" :title="useExisting ? '接入成功' : '安装完成'"
                   sub-title="即将跳转登录页">
          <template #extra>
            <el-button type="primary" @click="router.replace('/login')">立即登录</el-button>
          </template>
        </el-result>
      </div>
    </el-card>
  </div>
</template>

<script setup>
import ThemeToggle from '@/components/ThemeToggle.vue'
import BrandMark from '@/components/BrandMark.vue'
import { ref, reactive, computed, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { getInstallStatus, checkDB, doInstall } from '@/api/install'
import { refreshInstallStatus } from '@/permission'

const router = useRouter()

const step = ref(0)
const loading = ref(false)
const status = ref(null)
const checkResult = ref(null)
const composeInstall = import.meta.env.VITE_INSTALL_COMPOSE === 'true'
const db = reactive({
  driver: 'mysql', host: composeInstall ? 'mysql' : '127.0.0.1', port: 3306,
  username: composeInstall ? 'gateway' : 'root', password: '',
  database: 'go_payment_admin', charset: 'utf8mb4', path: ''
})
const isComposeUser = computed(() => composeInstall && db.driver === 'mysql' &&
  db.host === 'mysql' && db.username === 'gateway')
const services = reactive({
  api_host: window.location.origin,
  redis: { addr: composeInstall ? 'redis:6379' : '127.0.0.1:6379', db: 0, password: '' }
})
const customMQ = ref(!composeInstall)
const rabbit = reactive({
  addr: composeInstall ? 'rabbitmq:5672' : '127.0.0.1:5672', username: '', password: '', vhost: '/', tls: false
})

function nextToAdmin() {
  try {
    const u = new URL(services.api_host)
    if (!['http:', 'https:'].includes(u.protocol) || u.username || u.password || u.search || u.hash) throw new Error()
  } catch {
    return ElMessage.error('请填写有效的 HTTP 或 HTTPS 后端地址')
  }
  const validAddr = addr => /^(?:\[[^\]]+\]|[^\s:/?#@]+):\d+$/.test(addr) &&
    Number(addr.split(':').pop()) > 0 && Number(addr.split(':').pop()) <= 65535
  if (!validAddr(services.redis.addr) || !Number.isInteger(services.redis.db)) {
    return ElMessage.error('请检查 Redis 地址、端口和数据库编号')
  }
  if (customMQ.value && (!validAddr(rabbit.addr) || !rabbit.username || !rabbit.password)) {
    return ElMessage.error('请填写 RabbitMQ 地址、端口、用户名和密码')
  }
  step.value = 3
}

const adminForm = ref()
const admin = reactive({ username: '', password: '', nickname: '', email: '' })
const steps = ref([])
const done = ref(false)

const useExisting = computed(() => checkResult.value?.installed === true)
const adminRules = computed(() => {
  const username = [{ required: true, whitespace: true, message: '请输入管理员账号', trigger: 'blur' }]
  const password = [{ required: true, whitespace: !useExisting.value, message: '请输入管理员密码', trigger: 'blur' }]
  if (!useExisting.value) {
    username.push(
      { min: 3, max: 32, message: '账号长度应为 3 到 32 个字符', trigger: 'blur' },
      { pattern: /^\S.*\S$/, message: '账号首尾不能有空格', trigger: 'blur' }
    )
    password.push({ min: 6, max: 64, message: '密码长度应为 6 到 64 个字符', trigger: 'blur' })
  }
  return { username, password }
})
const isLocalRoot = computed(() => db.driver === 'mysql' && db.username === 'root' &&
  ['127.0.0.1', 'localhost', 'mysql'].includes(db.host))
const connectionMessage = computed(() => {
  const result = checkResult.value
  if (!result.db_connected && composeInstall && db.driver === 'mysql') {
    if (['127.0.0.1', 'localhost', '::1'].includes(db.host)) {
      return '当前地址指向后端容器。连接自带的 MySQL 请填写主机 mysql、端口 3306、用户名 gateway，密码使用 docker-compose.yml 中的 MYSQL_PASSWORD。'
    }
    if (isComposeUser.value && /\bError 1045\b/i.test(result.reason)) {
      return 'MySQL 认证失败。gateway 账号请使用 docker-compose.yml 中的 MYSQL_PASSWORD，勿使用 MYSQL_ROOT_PASSWORD。'
    }
  }
  if (!result.db_connected && db.driver === 'mysql' && /\bError 1045\b/i.test(result.reason)) {
    const hint = isLocalRoot.value
      ? '使用 Docker 部署 MySQL 时，请核对首次启动 MySQL 时设置的 MYSQL_ROOT_PASSWORD。'
      : '请核对数据库用户名、密码及该账号允许连接的主机。'
    return 'MySQL 认证失败（1045）。' + hint + '重新输入数据库密码后点击「测试连接」。'
  }
  if (!result.db_connected) return '连接失败：' + (result.reason || '请检查数据库配置')
  if (useExisting.value) return '连接成功，检测到已有安装。下一步可接入原系统。如需全新安装，请换用空数据库。'
  return result.created ? '连接成功，已自动创建数据库' : '连接成功'
})

watch(db, () => { checkResult.value = null })

function tagType(s) {
  return s === 'done' ? 'success'
       : s === 'failed' ? 'danger'
       : s === 'migrating' || s === 'seeding' ? '' : 'info'
}

function onDriver() {
  if (db.driver === 'sqlite' && !db.path) db.path = 'pay-gateway.db'
  if (db.driver === 'postgres') db.port = 5432
  if (db.driver === 'mysql') db.port = 3306
}

async function onCheck(createIfMissing) {
  if (db.driver === 'sqlite' && !db.path.trim()) db.path = 'pay-gateway.db'
  loading.value = true
  checkResult.value = null
  try {
    const r = await checkDB({ ...db, create_if_missing: createIfMissing })
    checkResult.value = r.data
  } finally { loading.value = false }
}

function backToServices() {
  adminForm.value.resetFields()
  admin.nickname = ''
  admin.email = ''
  steps.value = []
  step.value = 2
}

async function onInstall() {
  if (loading.value) return
  loading.value = true
  try {
    if (!await adminForm.value.validate().catch(() => false)) return
    steps.value = []
    const credentials = useExisting.value ? { username: admin.username, password: admin.password } : { ...admin }
    const r = await doInstall({
      db: { ...db }, admin: credentials, use_existing: useExisting.value,
      services: { ...services, rabbitmq: customMQ.value ? { ...rabbit } : undefined }
    })
    steps.value = r.data.steps || []
    if (r.data.ok) {
      if (r.data.created_db) ElMessage.success('数据库不存在，已自动创建')
      done.value = true
      await refreshInstallStatus()
      setTimeout(() => router.replace('/login'), 1500)
    } else {
      ElMessage.error(r.data.error || (useExisting.value ? '接入失败' : '安装失败'))
    }
  } finally { loading.value = false }
}

// 加载初始状态
getInstallStatus().then(r => status.value = r.data).catch(() => {})
</script>

<style scoped>
.wide { grid-column: 1 / -1; }
h3 { margin: 2px 0 14px; font-size: 15px; border-top: 1px solid var(--el-border-color-light); padding-top: 16px; }
small { width: 100%; margin-top: 6px; color: var(--el-text-color-secondary); line-height: 1.6; }
.el-input-number { width: 100%; }
@media(max-width: 540px) { :deep(.el-step__title) { font-size: 12px; line-height: 1.5; } }
.box { width: min(720px, 100%); min-width: 0; }
.admin-help { margin: 0 0 16px; line-height: 1.6; }
h2 { display: flex; gap: 12px; align-items: center; }
.pane > .el-button { margin-top: 12px; }
.pane > .el-button + .el-button { margin-left: 0; }
.pane > .el-button { margin-right: 8px; }
@media(min-width: 640px) { .pane .el-form { display: grid; grid-template-columns: 1fr 1fr; gap: 0 16px; } }
.pane { margin-top: 24px; }
</style>
