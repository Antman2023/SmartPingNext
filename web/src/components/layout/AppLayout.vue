<template>
  <div class="app-layout" :class="{ 'has-collapsed-sidebar': isDesktopSidebarCollapsed }">
    <AppNavbar />
    <div class="app-layout__body">
      <AppSidebar />
      <main class="app-main">
        <slot />
      </main>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import AppNavbar from './AppNavbar.vue'
import AppSidebar from './AppSidebar.vue'
import { useSidebarStore } from '@/stores/sidebar'
import { useConfigStore } from '@/stores/config'
import { useViewportCompact } from '@/composables/useViewportCompact'

const sidebarStore = useSidebarStore()
const configStore = useConfigStore()
const { isCompact } = useViewportCompact()
const isDesktopSidebarCollapsed = computed(() => !isCompact.value && sidebarStore.isCollapsed)

onMounted(() => {
  if (!configStore.config) {
    configStore.loadConfig()
  }
})
</script>

<style scoped lang="scss">
.app-layout {
  --sidebar-offset: var(--app-sidebar-width);
  --content-gutter: max(28px, (100% - var(--sidebar-offset) - var(--app-content-max-width)) / 2);

  &.has-collapsed-sidebar {
    --sidebar-offset: var(--app-sidebar-collapsed-width);
  }

  min-height: 100vh;
  display: flex;
  flex-direction: column;
  position: relative;
}

.app-layout__body {
  display: block;
  flex: 1;
  padding-top: var(--app-navbar-height);
  min-height: 100vh;
}

.app-main {
  margin-left: var(--sidebar-offset);
  min-width: 0;
  min-height: calc(100vh - var(--app-navbar-height));
  transition: margin-left 0.3s ease, padding-inline 0.3s ease;
  padding: 28px var(--content-gutter) 36px;
  overflow: auto;
}

@media (max-width: 960px) {
  .app-main {
    margin-left: 0;
    padding: 20px 16px 28px;
  }
}
</style>
