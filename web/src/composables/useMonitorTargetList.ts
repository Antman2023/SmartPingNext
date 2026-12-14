import { computed, ref, watch, type Ref } from 'vue'

export const monitorSizes = [12, 16, 24, 36, 48, 96, -1]
const densityKey = 'smartping.monitor.compact'
const storageKey = 'smartping.monitor.pageSize'

function readSize() {
  try {
    const size = Number(localStorage.getItem(storageKey))
    if (monitorSizes.includes(size)) return size
  } catch { /* Storage may be disabled. */ }
  return 12
}

export function useMonitorTargetList<T>(
  targets: Ref<T[]>,
  nameOf: (target: T) => string,
  addressOf: (target: T) => string,
  displayName: (name: string) => string
) {
  const compact = ref(false)
  try {
    compact.value = localStorage.getItem(densityKey) === 'true'
  } catch { /* Storage may be disabled. */ }
  watch(compact, (value) => {
    try {
      localStorage.setItem(densityKey, String(value))
    } catch { /* Keep the current selection in memory. */ }
  })
  const targetQuery = ref('')
  const query = computed(() => targetQuery.value.trim().toLowerCase())
  const matchingTargets = computed(() => {
    const search = query.value
    if (!search) return targets.value
    return targets.value.filter((target) => {
      const name = nameOf(target)
      return addressOf(target).toLowerCase().includes(search) ||
        name.toLowerCase().includes(search) ||
        displayName(name).toLowerCase().includes(search)
    })
  })
  const targetMatchCount = computed(() => matchingTargets.value.length)
  const page = ref(1)
  const pageSize = ref(readSize())
  watch(pageSize, (size, previous) => {
    page.value = size < 0 || previous < 0 ? 1 : Math.floor(((page.value - 1) * previous) / size) + 1
    try {
      localStorage.setItem(storageKey, String(size))
    } catch { /* Keep the current selection in memory. */ }
  }, { flush: 'sync' })
  const currentPage = computed({
    get: () => {
      if (pageSize.value < 0) return 1
      const lastPage = Math.max(1, Math.ceil(targetMatchCount.value / pageSize.value))
      return Math.min(page.value, lastPage)
    },
    set: (value) => { page.value = value }
  })
  const visibleTargets = computed(() => {
    if (pageSize.value < 0) return matchingTargets.value
    const first = (currentPage.value - 1) * pageSize.value
    return matchingTargets.value.slice(first, first + pageSize.value)
  })

  watch([targets, query], () => { page.value = 1 }, { flush: 'sync' })

  return { compact, targetQuery, targetMatchCount, currentPage, visibleTargets, pageSize }
}
