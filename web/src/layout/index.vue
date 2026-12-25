<template>
  <div class="layout">
    <aside v-if="!compact" class="sidebar" :class="{ collapsed }">
      <button class="brand" aria-label="返回首页" @click="router.replace('/')">
        <BrandMark /><span v-if="!collapsed">pay-gateway</span>
      </button>
      <Navigation :collapsed="collapsed" />
    </aside>
    <el-drawer v-else v-model="showNav" direction="ltr" size="min(288px, 85vw)" title="导航菜单"
               class="mobile-nav" append-to-body>
      <Navigation @select="showNav = false" />
    </el-drawer>
    <section class="workspace">
      <header class="topbar">
        <div class="bar-group pages">
          <button type="button" class="icon-button" :aria-label="compact ? '打开导航' : collapsed ? '展开导航' : '收起导航'"
                  @click="compact ? showNav = true : collapsed = !collapsed">
            <el-icon><Expand v-if="compact || collapsed" /><Fold v-else /></el-icon>
          </button>
          <PageTabs :tabs="tabs" :active="route.path" @close="closeTab" />
        </div>
        <div class="bar-group">
          <ThemeToggle />
          <span class="divider"></span>
          <el-dropdown trigger="click" @command="logout">
            <button class="profile" aria-label="账户菜单">
              <el-avatar :size="34" :src="userStore.userInfo?.avatar">{{ nickname.slice(0, 1).toUpperCase() }}</el-avatar>
              <span class="nickname">{{ nickname }}</span>
              <el-icon><ArrowDown /></el-icon>
            </button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item command="logout"><el-icon><SwitchButton /></el-icon>退出登录</el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </header>
      <main ref="content" class="main-content">
        <div class="content-inner">
          <!-- 每个标签保留独立的路由快照，避免同一目录下的嵌套 RouterView 跟随其他标签切换。 -->
          <KeepAlive v-for="tab in tabs" :key="tab.fullPath">
            <router-view v-if="tab.path === route.path" :route="tab" />
          </KeepAlive>
        </div>
      </main>
    </section>
  </div>
</template>

<script setup>
import { computed, nextTick, ref, shallowRef, watch, onUnmounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Fold, Expand, ArrowDown, SwitchButton } from '@element-plus/icons-vue'
import { useUserStore } from '@/store/modules/user'
import ThemeToggle from '@/components/ThemeToggle.vue'
import BrandMark from '@/components/BrandMark.vue'
import Navigation from './Navigation.vue'
import PageTabs from './PageTabs.vue'

const route = useRoute()
const router = useRouter()
const userStore = useUserStore()
const nickname = computed(() => userStore.userInfo?.nickname || userStore.userInfo?.username || '管理员')
const content = ref(null)
const tabs = shallowRef([router.resolve('/dashboard')])
const scrollPositions = new Map()

watch(router.currentRoute, (to, from) => {
  if (!to.matched.some(record => record.name === 'Layout')) return
  const existing = tabs.value.find(tab => tab.path === to.path)
  tabs.value = existing
    ? tabs.value.map(tab => tab === existing ? to : tab)
    : [...tabs.value, to]

  if (from && content.value) {
    scrollPositions.set(from.path, content.value.scrollTop)
    if (existing?.fullPath !== to.fullPath) scrollPositions.delete(to.path)
    nextTick(() => content.value?.scrollTo(0, scrollPositions.get(to.path) || 0))
  }
}, { immediate: true })

async function closeTab(path) {
  const index = tabs.value.findIndex(tab => tab.path === path)
  if (index <= 0) return
  if (route.path === path) {
    const next = tabs.value[index + 1] || tabs.value[index - 1]
    if (await router.replace(next.fullPath)) return
  }
  tabs.value = tabs.value.filter(tab => tab.path !== path)
  scrollPositions.delete(path)
}

const collapsed = ref(false)
const showNav = ref(false)
const media = window.matchMedia('(max-width: 900px)')
const compact = ref(media.matches)
function resize() {
  compact.value = media.matches
  showNav.value = false
}
media.addEventListener('change', resize)
onUnmounted(() => media.removeEventListener('change', resize))

async function logout() {
  await userStore.doLogout()
  router.replace('/login')
}
</script>

<style scoped>
.layout { height: 100%; display: flex; }
.sidebar { width: 236px; background: var(--surface); border-right: 1px solid var(--line); transition: width .2s; display: flex; flex-direction: column; flex: none; }
.sidebar.collapsed { width: 80px; }
.brand {
  flex: none; display: flex; gap: 11px; align-items: center; height: 72px; padding: 0 22px;
  cursor: pointer; font-size: 21px; letter-spacing: -.65px; font-weight: 720; border: none;
  background: transparent; color: var(--ink); white-space: nowrap;
}
.brand svg { flex: none; }
.workspace { flex: 1; min-width: 0; display: flex; flex-direction: column; }
.topbar, .bar-group, .profile { display: flex; align-items: center; gap: 12px; }
.topbar { background: var(--surface); justify-content: space-between; padding: 0 var(--gutter) 0 calc(var(--gutter) - 6px); border-bottom: 1px solid var(--line); min-height: 68px; }
.bar-group { flex: none; }
.pages { flex: 1; min-width: 0; }
.pages > .icon-button { flex: none; }
.divider { height: 24px; width: 1px; background: var(--line); }
.profile { cursor: pointer; color: var(--ink); gap: 9px; border: none; background: none; font-weight: 500; padding: 4px; }
.profile .el-avatar { font-weight: 650; color: var(--accent); background: var(--tint); }
.nickname { max-width: 110px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.main-content { flex: 1; overflow: auto; padding: var(--gutter); }
.content-inner { max-width: 1680px; margin-inline: auto; }
@media(max-width:700px) {
  .topbar { min-height: 58px; }
  .topbar, .bar-group { gap: 6px; }
  .nickname, .divider, .profile .el-icon { display: none; }
}
</style>
