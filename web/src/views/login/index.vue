<template>
  <main class="standalone">
    <ThemeToggle />
    <section class="login-shell">
      <div class="cover">
        <div class="wordmark"><BrandMark />pay-gateway</div>
        <StackArt />
      </div>
      <div class="login-body">
        <h1>登录管理后台</h1>
        <el-form :model="form" label-position="top" size="large" @submit.prevent="submit">
          <el-form-item label="账号">
            <el-input v-model="form.username" autocomplete="username" :prefix-icon="User" placeholder="请输入账号" />
          </el-form-item>
          <el-form-item label="密码">
            <el-input v-model="form.password" type="password" autocomplete="current-password" :prefix-icon="Lock" show-password placeholder="请输入密码" />
          </el-form-item>
          <el-form-item label="验证码">
            <div class="captcha-row">
              <el-input v-model="form.captcha_code" maxlength="5" placeholder="请输入验证码" />
              <button type="button" class="captcha" title="刷新验证码" @click="loadCaptcha">
                <img v-if="captchaB64" :src="captchaB64" alt="点击刷新验证码" />
                <span v-else>刷新验证码</span>
              </button>
            </div>
          </el-form-item>
          <el-button type="primary" :loading="loading" native-type="submit">登录</el-button>
        </el-form>
      </div>
    </section>
  </main>
</template>

<script setup>
import ThemeToggle from '@/components/ThemeToggle.vue'
import BrandMark from '@/components/BrandMark.vue'
import StackArt from '@/components/StackArt.vue'
import { Lock, User } from '@element-plus/icons-vue'
import { ref, reactive } from 'vue'
import { useRouter } from 'vue-router'
import { captcha } from '@/api/base'
import { useUserStore } from '@/store/modules/user'

const router = useRouter()
const userStore = useUserStore()

const form = reactive({ username: '', password: '', captcha_id: '', captcha_code: '' })
const captchaB64 = ref('')
const loading = ref(false)

async function loadCaptcha() {
  const { data } = await captcha()
  form.captcha_id = data.captcha_id
  captchaB64.value = data.captcha_b64
  form.captcha_code = ''
}

async function submit() {
  if (loading.value) return
  loading.value = true
  try {
    await userStore.doLogin({ ...form })
    router.replace('/')
  } catch (_) {
    loadCaptcha()
  } finally {
    loading.value = false
  }
}

loadCaptcha()
</script>

<style scoped>
.login-shell {
  display: grid; grid-template-columns: 1fr 1.1fr; background: var(--surface);
  width: min(920px,100%); overflow: hidden; border-radius: 22px;
  border: 1px solid var(--line); box-shadow: 0 24px 80px #132d671a;
}
.cover { display: flex; flex-direction: column; gap: 20px; color: white; background: linear-gradient(145deg,#192f84,#315ae8 60%,#4886ff); }
.dark .cover { background: linear-gradient(145deg,#112251,#26449e 60%,#3963cc); }
.wordmark { display: flex; align-items: center; gap: 12px; font-size: 24px; font-weight: 650; padding: 36px; }
.stack-art { width: 100%; margin-block: auto; }
.login-body { padding: 56px clamp(32px,5vw,68px); min-width: 0; }
h1 { margin-bottom: 28px; }
.captcha-row { display: flex; gap: 12px; width: 100%; }
.captcha { display: grid; place-items: center; padding: 0; border: 1px solid var(--line); background: var(--soft); color: var(--accent); cursor:pointer; border-radius: 8px; overflow: hidden; width: 112px; flex: none; }
.captcha img { width: 100%; height: 38px; }
.el-button { width: 100%; margin-top: 10px; }
@media(max-width:760px) {
  .login-shell { grid-template-columns: minmax(0, 1fr); max-width: 460px; }
  .login-body { padding: 26px; }
  .stack-art { display: none; }
  .wordmark { padding: 20px 26px; font-size: 20px; }
}
</style>
