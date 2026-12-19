<template>
  <div class="page-wrap">
    <section class="welcome">
      <div>
        <div class="date"><el-icon><Calendar /></el-icon>{{ date }}</div>
        <h1>欢迎回来，{{ user.nickname || user.username || '管理员' }}</h1>
        <div class="identity">{{ user.username }}<span v-for="r in user.roles" :key="r.id">{{ r.name }}</span></div>
      </div>
      <StackArt />
    </section>
    <div class="overview">
      <el-card v-if="links.length" shadow="never">
        <h2>快捷入口</h2>
        <div class="links">
          <router-link v-for="link in links" :key="link.path" :to="link.path">
            <el-icon class="link-icon"><component :is="icons[link.icon] || Grid" /></el-icon>
            {{ link.title }}
            <el-icon class="arrow"><ArrowRight /></el-icon>
          </router-link>
        </div>
      </el-card>
      <el-card class="account" shadow="never">
        <h2>账户信息</h2>
        <dl>
          <dt>用户名</dt><dd>{{ user.username }}</dd>
          <dt>昵称</dt><dd>{{ user.nickname || '未设置' }}</dd>
          <dt>角色</dt><dd><el-tag v-for="r in user.roles" :key="r.id" size="small">{{ r.name }}</el-tag></dd>
          <dt>系统版本</dt><dd>v0.1.0</dd>
        </dl>
      </el-card>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { ArrowRight, Calendar, User, Avatar, Grid, Shop, List, Edit, Document, RefreshLeft, Connection, DataAnalysis, Switch } from '@element-plus/icons-vue'
import { useUserStore } from '@/store/modules/user'
import { usePermissionStore } from '@/store/modules/permission'
import StackArt from '@/components/StackArt.vue'

const userStore = useUserStore()
const permissions = usePermissionStore()
const user = computed(() => userStore.userInfo || {})
const date = new Date().toLocaleDateString('zh-CN', { dateStyle: 'full' })
const icons = { document: Document, 'refresh-left': RefreshLeft, connection: Connection, 'data-analysis': DataAnalysis, switch: Switch, user: User, peoples: Avatar, 'tree-table': Grid, shop: Shop, list: List, edit: Edit }

function shortcuts(routes, base = '') {
  return routes.flatMap(route => {
    if (route.meta?.hidden) return []
    const path = base + '/' + route.path
    if (route.children?.length) return shortcuts(route.children, path)
    if (path === '/dashboard' || route.meta?.type === 'catalog' || !route.meta?.title) return []
    return [{ path, title: route.meta.title, icon: route.meta.icon }]
  })
}
const links = computed(() => shortcuts(permissions.routes).sort((a, b) => Number(b.path.startsWith('/plugin/payment')) - Number(a.path.startsWith('/plugin/payment'))).slice(0, 6))
</script>

<style scoped>
.welcome {
  position: relative; isolation: isolate; overflow: hidden; display: flex; align-items: center;
  min-height: 216px; border-radius: 16px; color: white; padding: 32px clamp(22px, 3vw, 48px);
  background: linear-gradient(110deg, #19368b, #315ae8 58%, #457bff);
}
.dark .welcome { background: linear-gradient(110deg, #182956, #2444a6 62%, #315dc9); }
.welcome h1 { color: white; font-size: clamp(24px, 2.3vw, 34px); margin: 12px 0; overflow-wrap: anywhere; }
.welcome > div { max-width: 64%; }
.welcome .stack-art { position: absolute; right: 0; width: min(46%, 382px); z-index: -1; mask-image: linear-gradient(to right, transparent, black 15%); }
.date, .identity { display: flex; gap: 10px; align-items: center; color: #e3ecff; flex-wrap: wrap; }
.identity span { color: white; background: #ffffff21; border: 1px solid #ffffff36; padding: 2px 10px; font-size: 12px; border-radius: 6px; }
.overview { display: grid; grid-template-columns: minmax(0, 1.75fr) minmax(280px, 1fr); gap: 18px; }
.links { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; margin-top: 20px; }
.links a { display: flex; align-items: center; gap: 12px; padding: 12px; color: var(--ink); font-weight: 500; border: 1px solid var(--line); border-radius: 10px; text-decoration: none; transition: .18s; }
.links a:hover { border-color: var(--accent); color: var(--accent); transform: translateY(-1px); }
.link-icon { width: 38px; height: 38px; flex: none; border-radius: 10px; background: var(--tint); color: var(--accent); font-size: 19px; }
.links a:nth-child(3n+2) .link-icon { color: var(--positive); background: color-mix(in srgb, var(--positive) 11%, var(--surface)); }
.links a:nth-child(3n) .link-icon { color: var(--warning); background: color-mix(in srgb, var(--warning) 11%, var(--surface)); }
.arrow { color: var(--muted); margin-left: auto; }
dl { margin: 12px 0 0; display: grid; grid-template-columns: auto 1fr; }
dt, dd { margin: 0; padding: 13px 0; border-bottom: 1px solid var(--line); }
dt { color: var(--muted); }
dd { text-align: right; overflow-wrap: anywhere; }
dt:last-of-type, dd:last-child { border: none; }
dd .el-tag { margin: 2px; }
@media (max-width: 1080px) { .overview { grid-template-columns: 1fr; } }
@media (max-width: 620px) {
  .welcome { min-height: 184px; }
  .welcome > div { max-width: 100%; }
  .welcome .stack-art { right: -28px; width: 56%; opacity: .25; }
  .links { grid-template-columns: 1fr; }
}
</style>
