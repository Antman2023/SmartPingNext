<template>
  <el-config-provider :locale="elementLocale">
    <AppLayout>
      <router-view />
    </AppLayout>
  </el-config-provider>
</template>

<script setup lang="ts">
import { onErrorCaptured, watchEffect } from 'vue'
import { ElMessage } from 'element-plus'
import { useRoute } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import { useLocale } from '@/composables/useLocale'
import { useI18n } from 'vue-i18n'
import { useConfigStore } from '@/stores/config'
import { pageTitle } from '@/router/pageTitle'

const { elementLocale } = useLocale()
const { t } = useI18n()
const route = useRoute()

const configStore = useConfigStore()

watchEffect(() => {
  const key = route.meta.titleKey
  document.title = pageTitle(key ? t(key) : '', configStore.config?.Name)
})

// 全局错误边界
onErrorCaptured((error: Error, instance, info) => {
  console.error('Vue Error:', error)
  console.error('Component:', instance)
  console.error('Error Info:', info)

  ElMessage.error(t('common.componentError', { message: error.message }))

  // 返回 false 阻止错误继续向上传播
  return false
})
</script>
