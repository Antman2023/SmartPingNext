import { defineStore } from 'pinia'
import { ref, watch } from 'vue'

const densityKey = 'smartping.monitor.compact'

export const useMonitorDisplayStore = defineStore('monitorDisplay', () => {
  const compact = ref(false)
  try {
    compact.value = localStorage.getItem(densityKey) === 'true'
  } catch { /* Storage may be disabled. */ }

  watch(compact, (value) => {
    try {
      localStorage.setItem(densityKey, String(value))
    } catch { /* Keep the current selection in memory. */ }
  }, { flush: 'sync' })

  return { compact }
})
