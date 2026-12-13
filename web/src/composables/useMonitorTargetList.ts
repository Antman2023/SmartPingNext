import { computed, ref, watch, type Ref } from 'vue'

const TARGETS_PER_PAGE = 12

export function useMonitorTargetList<T>(
  targets: Ref<T[]>,
  nameOf: (target: T) => string,
  addressOf: (target: T) => string,
  displayName: (name: string) => string
) {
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
  const currentPage = computed({
    get: () => Math.min(page.value, Math.max(1, Math.ceil(targetMatchCount.value / TARGETS_PER_PAGE))),
    set: (value) => { page.value = value }
  })
  const visibleTargets = computed(() => {
    const first = (currentPage.value - 1) * TARGETS_PER_PAGE
    return matchingTargets.value.slice(first, first + TARGETS_PER_PAGE)
  })

  watch([targets, query], () => { page.value = 1 }, { flush: 'sync' })

  return { targetQuery, targetMatchCount, currentPage, visibleTargets, pageSize: TARGETS_PER_PAGE }
}
