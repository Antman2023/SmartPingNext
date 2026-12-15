import { computed, ref, watch, type Ref } from 'vue'

export const autoSize = 0
export const monitorSizes = [autoSize, 10, 12, 16, 20, 24, 30, 36, 40, 48, 50, 96, -1]
const densityKey = 'smartping.monitor.compact'
const storageKey = 'smartping.monitor.pageSize'

function readSize() {
  try {
    const size = Number(localStorage.getItem(storageKey) || 12)
    if (monitorSizes.includes(size)) return size
  } catch { /* Storage may be disabled. */ }
  return 12
}

export function fitMonitorPage(columns: number, available: number, height: number, gap: number) {
  if (!columns || !height) return 12
  return columns * Math.max(1, Math.floor((available + gap) / (height + gap)))
}

function useGridCapacity(pageSize: Ref<number>, compact: Ref<boolean>) {
  const grid = ref<HTMLElement>()
  const capacity = ref(12)
  watch([grid, pageSize, compact], ([element, size], _, cleanup) => {
    if (!element || size !== autoSize) return
    const panel = element.closest('.monitor-panel')
    const main = element.closest('.app-main')
    let frame = 0
    const measure = () => {
      const tile = element.firstElementChild
      if (!tile || !panel || !main) return
      const style = getComputedStyle(element)
      // auto-fit retains zero-width tracks on a short final page.
      const columns = style.gridTemplateColumns.split(/\s+/).length
      // Layout offsets ignore both the entrance animation and the current scroll position.
      let top = 0
      for (let node: HTMLElement | null = element; node; node = node.offsetParent as HTMLElement | null) {
        top += node.offsetTop + node.clientTop
      }
      const bottom = parseFloat(getComputedStyle(panel).paddingBottom) +
        parseFloat(getComputedStyle(main).paddingBottom) + 1
      capacity.value = fitMonitorPage(columns, window.innerHeight - top - bottom,
        parseFloat(getComputedStyle(tile).height), parseFloat(style.rowGap))
    }
    const schedule = () => {
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(measure)
    }
    const observer = new ResizeObserver(schedule)
    observer.observe(element)
    if (panel) observer.observe(panel)
    window.addEventListener('resize', schedule)
    schedule()
    cleanup(() => {
      observer.disconnect()
      window.removeEventListener('resize', schedule)
      cancelAnimationFrame(frame)
    })
  }, { flush: 'post' })
  return { grid, capacity }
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
  const { grid, capacity } = useGridCapacity(pageSize, compact)
  const effectiveSize = computed(() => pageSize.value === autoSize ? capacity.value : pageSize.value)
  watch(effectiveSize, (size, previous) => {
    page.value = size < 0 || previous < 0 ? 1 : Math.floor(((page.value - 1) * previous) / size) + 1
  }, { flush: 'sync' })
  watch(pageSize, (size) => {
    try {
      localStorage.setItem(storageKey, String(size))
    } catch { /* Keep the current selection in memory. */ }
  }, { flush: 'sync' })
  const currentPage = computed({
    get: () => {
      if (effectiveSize.value < 0) return 1
      const lastPage = Math.max(1, Math.ceil(targetMatchCount.value / effectiveSize.value))
      return Math.min(page.value, lastPage)
    },
    set: (value) => { page.value = value }
  })
  const visibleTargets = computed(() => {
    if (effectiveSize.value < 0) return matchingTargets.value
    const first = (currentPage.value - 1) * effectiveSize.value
    return matchingTargets.value.slice(first, first + effectiveSize.value)
  })

  watch([targets, query], () => { page.value = 1 }, { flush: 'sync' })

  function setGrid(element: unknown) {
    grid.value = element instanceof HTMLElement ? element : undefined
  }

  return { setGrid, effectiveSize, compact, targetQuery, targetMatchCount, currentPage, visibleTargets, pageSize }
}
