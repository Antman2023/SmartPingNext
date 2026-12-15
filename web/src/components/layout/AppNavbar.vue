<template>
  <nav class="app-navbar" :aria-label="$t('nav.applicationHeader')">
    <div class="app-navbar__left">
      <button
        type="button"
        class="app-navbar__toggle"
        :class="{ 'is-collapsed': !isSidebarExpanded }"
        :aria-label="sidebarToggleLabel"
        :title="sidebarToggleLabel"
        aria-controls="app-sidebar"
        :aria-expanded="isSidebarExpanded"
        @click="handleSidebarToggle"
      >
        <Close
          v-if="isCompact && sidebarStore.isMobileOpen"
          class="app-navbar__toggle-icon"
          aria-hidden="true"
        />
        <Menu v-else-if="isCompact" class="app-navbar__toggle-icon" aria-hidden="true" />
        <DArrowLeft
          v-else-if="isSidebarExpanded"
          class="app-navbar__toggle-icon"
          aria-hidden="true"
        />
        <DArrowRight v-else class="app-navbar__toggle-icon" aria-hidden="true" />
      </button>
      <RouterLink to="/" class="app-navbar__title" @click="sidebarStore.closeMobile">
        SmartPingNext
      </RouterLink>
    </div>
    <div class="app-navbar__actions">
      <div v-if="nodeCount || version" class="app-navbar__metrics">
        <span v-if="nodeCount" class="app-navbar__metric"
          >{{ nodeCount }} {{ $t('common.node') }}</span
        >
        <span v-if="version" class="app-navbar__metric">{{ version }}</span>
      </div>
      <ThemeToggle />
    </div>
  </nav>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { DArrowLeft, DArrowRight, Menu, Close } from '@element-plus/icons-vue'
import ThemeToggle from '@/components/common/ThemeToggle.vue'
import { useSidebarStore } from '@/stores/sidebar'
import { useConfigStore } from '@/stores/config'
import { useViewportCompact } from '@/composables/useViewportCompact'

const sidebarStore = useSidebarStore()
const configStore = useConfigStore()
const { t } = useI18n()
const { isCompact } = useViewportCompact()

const version = computed(() => {
  const raw = configStore.config?.Ver?.trim() ?? ''
  return /^v*\d/i.test(raw) ? 'v' + raw.replace(/^v+/i, '') : raw
})
const nodeCount = computed(() => Object.keys(configStore.config?.Network || {}).length)
const isSidebarExpanded = computed(() =>
  isCompact.value ? sidebarStore.isMobileOpen : !sidebarStore.isCollapsed
)
const sidebarToggleLabel = computed(() => {
  if (isCompact.value) {
    return t(sidebarStore.isMobileOpen ? 'nav.closeNavigation' : 'nav.openNavigation')
  }
  return t(sidebarStore.isCollapsed ? 'nav.expandNavigation' : 'nav.collapseNavigation')
})

const handleSidebarToggle = () => {
  if (isCompact.value) {
    sidebarStore.toggleMobile()
    return
  }
  sidebarStore.toggleCollapse()
}
</script>

<style scoped lang="scss">
.app-navbar {
  position: fixed;
  top: 0;
  left: 0;
  right: 0;
  height: var(--app-navbar-height);
  background-color: var(--navbar-bg);
  color: var(--navbar-text);
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 22px 0 calc(var(--sidebar-offset) + var(--content-gutter));
  transition: padding-left 0.3s ease;
  z-index: 1000;
  border-bottom: 1px solid var(--color-border-light);
  box-shadow: var(--shadow-sm);
  backdrop-filter: blur(22px);
}

.app-navbar__left {
  display: flex;
  align-items: center;
  gap: 14px;
}

.app-navbar__toggle {
  position: absolute;
  left: 22px;
  width: 44px;
  height: 44px;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  flex-shrink: 0;
  border-radius: 14px;
  border: 1px solid var(--color-border-light);
  background: color-mix(in srgb, var(--color-bg-primary) 82%, transparent);
  color: var(--navbar-text);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.18);

  &:hover {
    transform: translateY(-1px);
    border-color: color-mix(in srgb, var(--color-primary) 20%, transparent);
    box-shadow: var(--shadow-sm);
  }
}

.app-navbar__toggle-icon {
  width: 18px;
  height: 18px;
}

.app-navbar__title {
  text-decoration: none;
  font-size: 18px;
  font-weight: 700;
  letter-spacing: -0.04em;
  color: var(--navbar-text);
}

.app-navbar__metric {
  display: inline-flex;
  align-items: center;
  padding: 6px 10px;
  border-radius: 999px;
  border: 1px solid var(--color-border-light);
  background: color-mix(in srgb, var(--color-bg-primary) 80%, transparent);
  color: var(--color-text-regular);
  font-size: 12px;
  font-weight: 500;
}

.app-navbar__actions {
  display: flex;
  align-items: center;
  gap: 12px;
}

.app-navbar__metrics {
  display: flex;
  align-items: center;
  gap: 8px;
}

@media (max-width: 960px) {
  .app-navbar__toggle {
    position: static;
  }

  .app-navbar {
    padding: 0 16px;
    transition: none;
  }
}

@media (max-width: 900px) {
  .app-navbar {
    padding: 0 14px;
  }

  .app-navbar__metrics {
    display: none;
  }
}
</style>
