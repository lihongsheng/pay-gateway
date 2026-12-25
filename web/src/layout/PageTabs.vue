<template>
  <nav ref="bar" class="page-tabs" aria-label="已打开页面">
    <div ref="track" class="tab-track">
      <div v-for="(tab, index) in tabs" :key="tab.path" class="page-tab"
           :class="{ active: tab.path === active }">
        <router-link :to="tab.fullPath" :title="title(tab)">
          <el-icon v-if="index === 0"><House /></el-icon>
          <span>{{ title(tab) }}</span>
        </router-link>
        <button v-if="index > 0" type="button" class="close-tab"
                :aria-label="'关闭' + title(tab)" @click="$emit('close', tab.path)">
          <el-icon><Close /></el-icon>
        </button>
      </div>
    </div>
    <el-dropdown v-if="overflow" trigger="click" :max-height="320" @command="router.push($event)">
      <button type="button" class="icon-button more" aria-label="切换已打开页面">
        <el-icon><ArrowDown /></el-icon>
      </button>
      <template #dropdown>
        <el-dropdown-menu>
          <el-dropdown-item v-for="tab in tabs" :key="tab.path" :command="tab.fullPath"
                            :class="{ selected: tab.path === active }">
            {{ title(tab) }}
          </el-dropdown-item>
        </el-dropdown-menu>
      </template>
    </el-dropdown>
  </nav>
</template>

<script setup>
import { nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ArrowDown, Close, House } from '@element-plus/icons-vue'

const props = defineProps({ tabs: Array, active: String })
defineEmits(['close'])
const router = useRouter()
const bar = ref(null)
const track = ref(null)
const overflow = ref(false)

function title(tab) {
  return tab.meta.title || tab.name || tab.path
}

async function revealActive() {
  overflow.value = track.value.scrollWidth > bar.value.clientWidth
  await nextTick()
  track.value?.querySelector('.active')?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
}

const observer = new ResizeObserver(revealActive)
onMounted(() => observer.observe(bar.value))
onUnmounted(() => observer.disconnect())
watch(() => props.tabs, revealActive, { flush: 'post' })
</script>

<style scoped>
.page-tabs, .tab-track, .page-tab, .page-tab a { display: flex; align-items: center; }
.page-tabs { flex: 1; min-width: 0; gap: 4px; }
.tab-track { flex: 1; gap: 6px; overflow-x: auto; scrollbar-width: none; }
.tab-track::-webkit-scrollbar { display: none; }
.page-tab {
  flex: none; max-width: 100%; border-radius: 9px; color: var(--body);
  background: var(--soft); transition: background .15s, color .15s;
}
.page-tab:hover { color: var(--accent); }
.page-tab.active { color: var(--accent); background: var(--tint); font-weight: 600; }
.page-tab a {
  min-width: 0; height: 36px; gap: 6px; padding: 0 4px 0 12px; color: inherit;
  border-radius: inherit; text-decoration: none; outline-offset: -2px;
}
.page-tab a:only-child { padding-right: 12px; }
.page-tab a span { max-width: 160px; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.close-tab {
  flex: none; display: grid; place-items: center; width: 24px; height: 24px; margin-right: 5px;
  padding: 0; border: none; background: transparent; color: var(--muted); border-radius: 6px; cursor: pointer;
}
.active .close-tab, .selected { color: var(--accent); }
.close-tab:hover { color: var(--ink); background: var(--line); }
.more { width: 30px; font-size: 15px; }
@media (max-width: 700px) {
  .page-tab a { padding-left: 8px; }
  .close-tab { width: 28px; height: 28px; margin-right: 3px; }
}
</style>
