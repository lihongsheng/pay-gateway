<template>
  <nav class="navigation" :class="{ compact: collapsed }" aria-label="主导航">
    <el-menu :default-active="route.path" :collapse="collapsed" :collapse-transition="false"
             :default-openeds="groups" router @select="$emit('select')">
      <SubTree v-for="item in permStore.routes" :key="item.path || item.name" :item="item" base="" />
    </el-menu>
  </nav>
</template>

<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { usePermissionStore } from '@/store/modules/permission'
import SubTree from './SubTree.vue'

defineProps({ collapsed: Boolean })
defineEmits(['select'])
const route = useRoute()
const permStore = usePermissionStore()
const groups = computed(() => permStore.routes.filter(r => r.children?.length).map(r => '/' + r.path))
</script>

<style>
.navigation { padding: 14px 14px 24px; overflow: auto; }
.navigation .el-menu {
  --el-menu-item-height: 44px; --el-menu-sub-item-height: 40px;
  --el-menu-hover-bg-color: var(--soft); --el-menu-text-color: var(--body);
  --el-menu-base-level-padding: 14px; --el-menu-level-padding: 16px;
  border-right: none; background: transparent;
}
.navigation .el-menu-item, .navigation .el-sub-menu__title {
  border-radius: 9px; font-weight: 500; margin: 3px 0; gap: 6px;
}
.navigation .el-menu-item.is-active { color: var(--accent); background: var(--tint); font-weight: 600; }
.navigation .el-sub-menu .el-menu-item { min-width: 0; font-size: 14px; }
.navigation .el-menu .el-icon:not(.el-sub-menu__icon-arrow) { font-size: 18px; }
.navigation .el-menu .el-sub-menu .el-menu-item .el-icon { font-size: 16px; }
.navigation.compact { padding: 14px 8px; }
.navigation .el-menu--collapse { width: 100%; }
.navigation.compact :is(.el-menu-tooltip__trigger, .el-sub-menu__title) { justify-content: center; padding: 0; gap: 0; }
.mobile-nav .el-drawer__header { margin-bottom: 0; color: var(--ink); }
.mobile-nav .el-drawer__body { padding-inline: 0; }
</style>
