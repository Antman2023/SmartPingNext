<template>
  <div class="page-shell mapping-view">
    <div class="page-header">
      <div class="page-heading">
        <span class="page-eyebrow">{{ $t('mapping.title') }}</span>
        <h1 class="page-title">{{ displayName(config?.Name || 'SmartPingNext') }}</h1>
        <p class="page-subtitle">{{ $t('mapping.subtitle') }}</p>
      </div>

      <div class="page-actions">
        <div class="page-kpis">
          <div class="page-kpi">
            <span class="page-kpi__label">{{ $t('common.sources') }}</span>
            <strong class="page-kpi__value">{{ visibleAgents.length }}</strong>
          </div>
          <div class="page-kpi">
            <span class="page-kpi__label">{{ $t('common.selectedDate') }}</span>
            <strong class="page-kpi__value mapping-view__date-kpi">{{
              selectedDate || '--'
            }}</strong>
          </div>
        </div>

        <section class="surface-panel surface-panel--tight">
          <div class="control-row">
            <el-date-picker
              v-model="selectedDate"
              type="datetime"
              :placeholder="$t('mapping.selectTime')"
              :disabled="configLoading || !config"
              format="YYYY-MM-DD HH:mm"
              value-format="YYYY-MM-DD HH:mm"
              @change="loadMappingData"
            />
            <el-button
              :icon="Download"
              :disabled="!canSaveMapImage"
              @click="saveMapImage"
            >
              {{ $t('common.saveImage') }}
            </el-button>
          </div>
        </section>

        <RefreshStatus
          class="surface-panel surface-panel--tight"
          :loading="configLoading || mappingLoading"
          :last-updated="lastUpdatedLabel"
          @refresh="refreshMapping"
        />
      </div>
    </div>

    <div class="page-frame">
      <div class="page-main">
        <section class="surface-panel">
          <div class="surface-panel__header">
            <div>
              <h2 class="surface-panel__title">{{ $t('mapping.title') }}</h2>
              <p class="surface-panel__description">
                {{ currentAgentName }} · {{ selectedDate || (hasMappingData ? latestData?.subtext : $t('common.status')) }}
              </p>
            </div>
            <div class="metric-inline">
              <strong>{{ visibleAgents.length }}</strong>
              <span>{{ $t('common.sources') }}</span>
            </div>
          </div>

          <div class="control-row map-filters">
            <select v-model="family" :disabled="configLoading" class="ip-select" :aria-label="$t('common.ipFamily')" @change="changeFamily">
              <option value="">{{ $t('common.allFamilies') }}</option>
              <option value="v4">IPv4</option>
              <option value="v6">IPv6</option>
            </select>
            <label>{{ $t('common.networkLine') }}
              <select class="ip-select" :value="activeLine" @change="selectedLine = ($event.target as HTMLSelectElement).value">
                <option v-if="lines.length" value="all">{{ $t('mapping.allLines') }}</option>
                <option v-for="line in lines" :key="line" :value="line">{{ lineLabel(line) }}</option>
              </select>
            </label>
            <label v-if="provinces.length">{{ $t('common.compareProvince') }}
              <select :value="provinces.includes(province) ? province : ''" class="ip-select" @change="province = ($event.target as HTMLSelectElement).value">
                <option value="">—</option>
                <option v-for="name in provinces" :key="name" :value="name">{{ name }}</option>
              </select>
            </label>
          </div>
          <div v-if="province && provinces.includes(province)" class="control-row map-filters">
            <span v-for="line in lines" :key="line">
              {{ lineLabel(line) }} · {{ comparison(line) }}
            </span>
          </div>
          <div v-if="hasRetainedMapping" class="mapping-view__refresh-error" role="status">
            <el-icon><Warning /></el-icon>
            <span>{{ $t('common.showingPreviousData') }}</span>
            <el-button size="small" :disabled="configLoading || mappingLoading" @click="loadMappingData">
              {{ $t('common.retry') }}
            </el-button>
          </div>

          <div
            v-loading="configLoading || mappingLoading || chartLoading"
            class="mapping-view__map-shell"
          >
            <div ref="chartRef" class="mapping-view__map"></div>

            <div v-if="chartError" class="empty-state mapping-view__state">
              <el-icon class="mapping-view__state-icon text-danger"><Warning /></el-icon>
              <span>{{ $t('mapping.chartLoadFailed') }}</span>
              <el-button size="small" @click="initChart">{{ $t('common.retry') }}</el-button>
            </div>

            <div v-else-if="configError && !config" class="empty-state mapping-view__state">
              <el-icon class="mapping-view__state-icon text-danger"><Warning /></el-icon>
              <span>{{ $t('common.configLoadFailedNetwork') }}</span>
              <el-button size="small" @click="loadConfig">{{ $t('common.retry') }}</el-button>
            </div>

            <div v-else-if="mappingError && !latestData" class="empty-state mapping-view__state">
              <el-icon class="mapping-view__state-icon text-danger"><Warning /></el-icon>
              <span>{{ $t('common.dataLoadFailed') }}</span>
              <el-button size="small" @click="loadMappingData">{{ $t('common.retry') }}</el-button>
            </div>

            <div v-else-if="latestData && !hasMappingData" class="empty-state mapping-view__state">
              <span>{{ latestData.noRecentData ? $t('mapping.noRecentData') : $t('mapping.noData') }}</span>
            </div>
          </div>
        </section>
      </div>

      <aside class="page-aside page-aside--narrow">
        <section class="surface-panel surface-panel--soft">
          <div class="surface-panel__header">
            <div>
              <h2 class="surface-panel__title">{{ $t('common.nodeList') }}</h2>
              <p class="surface-panel__description">
                {{ $t('common.sources') }} · {{ visibleAgents.length }}
              </p>
            </div>
          </div>

          <div class="list-stack">
            <button
              v-for="agent in visibleAgents"
              :key="agent.addr"
              type="button"
              class="list-row mapping-view__agent"
              :class="{ 'is-active': currentAgent === agent.addr }"
              :disabled="configLoading"
              @click="switchAgent(agent)"
            >
              <div class="list-row__meta">
                <el-icon v-if="agent.loading" class="is-loading"><Loading /></el-icon>
                <div v-else class="mapping-view__agent-dot"></div>
                <div class="list-row__text">
                  <span class="list-row__title" :title="displayName(agent.name)">{{ displayName(agent.name) }}</span>
                  <span class="list-row__caption">
                    {{ addressFor(agent.addr, agent.alternate, family) || agent.addr }}<template v-if="agent.addr === config?.Addr"> · {{ $t('mapping.local') }}</template><template v-if="agent.cloudLocal"> · {{ $t('config.cloudConfig') }}</template>
                  </span>
                </div>
              </div>
            </button>
          </div>
        </section>
      </aside>
    </div>
  </div>
</template>

<script setup lang="ts">
import { addressFor, createMonitorAgent, type MonitorAgent } from '@/composables/useMonitorAgents'
import { nodeEndpoint } from '@/utils/nodeEndpoint'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElDatePicker, ElMessage } from 'element-plus'
import { Download, Loading, Warning } from '@element-plus/icons-vue'
import type { EChartsOption } from 'echarts'
import type { EChartsType } from 'echarts/core'
import '@/plugins/elementPlusMappingStyles'
import RefreshStatus from '@/components/common/RefreshStatus.vue'
import { isRequestCanceled } from '@/api'
import { fetchConfig } from '@/api/config'
import { getMapping, getProxyMapping } from '@/api/mapping'
import { useSidebarStore } from '@/stores/sidebar'
import { useThemeStore } from '@/stores/theme'
import { displayName, formatTime } from '@/utils/format'
import { escapeTooltipText, formatMappingTooltip } from '@/utils/chartTooltip'
import { downloadChartImage } from '@/utils/chartExport'
import { debounce } from '@/utils/debounce'
import type { ChinaMapData, Config } from '@/types'

const { t, locale } = useI18n()
const config = ref<Config | null>(null)
const agents = ref<MonitorAgent[]>([])
const selectedDate = ref('')
const currentBaseUrl = ref('')
const currentAgent = ref('')
const chartRef = ref<HTMLDivElement>()
const sidebarStore = useSidebarStore()
const themeStore = useThemeStore()
const isMapReady = ref(false)
const chartLoading = ref(true)
const chartError = ref(false)
const configLoading = ref(true)
const configError = ref(false)
const mappingLoading = ref(false)
const mappingError = ref(false)
const lastUpdatedAt = ref<Date | null>(null)
const latestData = ref<ChinaMapData | null>(null)
let chart: EChartsType | null = null
let chartLoadPromise: Promise<void> | null = null
let isUnmounted = false
let configRequestId = 0
let mappingRequestId = 0
let configAbortController: AbortController | null = null
let mappingAbortController: AbortController | null = null
let mappingQueryKey: string | null = null
let resizeTimer: number | null = null

const currentAgentName = computed(() => {
  if (!currentAgent.value) {
    return displayName(config.value?.Name || 'SmartPingNext')
  }

  const matched = agents.value.find((agent) => agent.addr === currentAgent.value)
  return matched ? displayName(matched.name) : currentAgent.value
})
const filterKey = 'smartping.mapping.filters'
function loadFilters() {
  try {
    const saved = JSON.parse(window.localStorage.getItem(filterKey) || '{}')
    return {
      family: ['v4', 'v6'].includes(saved.family) ? String(saved.family) : '',
      line: typeof saved.line === 'string' ? saved.line : 'all',
      province: typeof saved.province === 'string' ? saved.province : ''
    }
  } catch {
    return { family: '', line: 'all', province: '' }
  }
}
const savedFilters = loadFilters()
const family = ref(savedFilters.family)
const selectedLine = ref<string>(savedFilters.line)
const province = ref<string>(savedFilters.province)
watch([family, selectedLine, province], ([family, line, province]) => {
  try {
    window.localStorage.setItem(filterKey, JSON.stringify({ family, line, province }))
  } catch {
    // Filters still work when browser storage is unavailable.
  }
})
const visibleAgents = computed(() => agents.value.filter(agent =>
  agent.addr === config.value?.Addr || addressFor(agent.addr, agent.alternate, family.value)))
const lineLabel = (key: string) => {
  const names: Record<string, string> = {
    all: t('mapping.allLines'), ctcc: t('mapping.telecom'), cucc: t('mapping.unicom'), cmcc: t('mapping.mobile')
  }
  return key.startsWith('line:') ? key.slice(5) : names[key] || key
}
const prefix = computed(() => family.value ? family.value + ':' : '')
const points = (line: string) => latestData.value?.avgdelay[prefix.value + line] ?? []
const lines = computed(() => {
  const keys = Object.keys(latestData.value?.avgdelay ?? {})
  const custom = keys.filter(key => key.startsWith(prefix.value + 'line:'))
    .map(key => key.slice(prefix.value.length)).sort()
  return ['ctcc', 'cucc', 'cmcc', ...custom].filter(key => points(key).length)
})
const activeLine = computed(() => {
  if (!lines.value.length) return ''
  if (lines.value.includes(selectedLine.value)) return selectedLine.value
  return selectedLine.value === 'all' ? 'all' : lines.value[0]!
})
const fastest = computed(() => {
  const minima = new Map<string, number>()
  for (const line of lines.value) {
    for (const { name, value } of points(line)) {
      minima.set(name, Math.min(minima.get(name) ?? Infinity, value))
    }
  }
  return Array.from(minima, ([name, value]) => ({ name, value }))
})
const provinces = computed(() => Array.from(new Set(lines.value.flatMap(line =>
  points(line).map(point => point.name)))).sort())
const comparison = (line: string, name = province.value) => {
  const value = points(line).find(point => point.name === name)?.value
  return value === undefined ? '—' : value.toFixed(2) + ' ms'
}
const hasMappingData = computed(() => !!activeLine.value)
const lastUpdatedLabel = computed(() =>
  lastUpdatedAt.value ? formatTime(lastUpdatedAt.value) : ''
)
const hasRetainedMapping = computed(() => mappingError.value && latestData.value !== null)
const canSaveMapImage = computed(() => latestData.value !== null && isMapReady.value &&
  !configLoading.value && !mappingLoading.value && !chartLoading.value && !chartError.value)

const loadConfig = async () => {
  if (isUnmounted) {
    return
  }
  configAbortController?.abort()
  mappingAbortController?.abort()
  mappingAbortController = null
  mappingRequestId++
  mappingLoading.value = false
  agents.value.forEach((agent) => (agent.loading = false))
  const controller = new AbortController()
  configAbortController = controller
  const requestId = ++configRequestId
  configLoading.value = true
  configError.value = false
  try {
    const cfg = await fetchConfig(controller.signal)
    if (isUnmounted || requestId !== configRequestId) {
      return
    }
    config.value = cfg
    currentAgent.value = cfg.Addr
    currentBaseUrl.value = ''

    agents.value = Object.values(cfg.Network)
      .filter((node) => node.Smartping || node.Addr === cfg.Addr)
      .map(node => createMonitorAgent(cfg, node))

    if (!agents.value.some(agent => agent.addr === cfg.Addr)) {
      agents.value.push({
        addr: cfg.Addr, name: cfg.Name || cfg.Addr, cloudLocal: cfg.Mode?.Type === 'cloud', loading: false
      })
    }

    await requestMappingData()
  } catch (error) {
    if (isRequestCanceled(error) || isUnmounted || requestId !== configRequestId) {
      return
    }
    console.error('加载配置失败', error)
    configError.value = true
    if (config.value) {
      ElMessage.error(t('common.configLoadFailedNetwork'))
    }
  } finally {
    if (configAbortController === controller) {
      configAbortController = null
    }
    if (!isUnmounted && requestId === configRequestId) {
      configLoading.value = false
    }
  }
}

// A configuration load queries its accepted snapshot before clearing its
// loading state. Public callbacks resume once that query finishes.
const requestMappingData = async () => {
  if (isUnmounted || !config.value) {
    return
  }

  mappingAbortController?.abort()
  const controller = new AbortController()
  mappingAbortController = controller
  const requestId = ++mappingRequestId
  const baseUrl = currentBaseUrl.value
  const date = selectedDate.value
  const queryKey = JSON.stringify([currentAgent.value, baseUrl, date || ''])
  if (queryKey !== mappingQueryKey) {
    mappingQueryKey = queryKey
    latestData.value = null
    lastUpdatedAt.value = null
    try {
      chart?.clear()
    } catch (error) {
      // A broken renderer must not prevent the new query or strand source
      // loading state. The chart retry will render only the new query's data.
      isMapReady.value = false
      chartError.value = true
      console.error('清空地图失败', error)
    }
  }
  mappingLoading.value = true
  mappingError.value = false
  try {
    const data = baseUrl
      ? await getProxyMapping(baseUrl, date, controller.signal)
      : await getMapping(date, controller.signal)

    if (isUnmounted || requestId !== mappingRequestId) {
      return
    }

    latestData.value = data
    if (isMapReady.value) {
      updateChart(data)
    }
    lastUpdatedAt.value = new Date()
  } catch (error) {
    if (isRequestCanceled(error) || isUnmounted || requestId !== mappingRequestId) {
      return
    }
    console.error('加载地图数据失败', error)
    mappingError.value = true
    if (latestData.value) {
      ElMessage.error(t('common.dataLoadFailed'))
    }
  } finally {
    if (mappingAbortController === controller) {
      mappingAbortController = null
    }
    if (!isUnmounted && requestId === mappingRequestId) {
      mappingLoading.value = false
      agents.value.forEach((agent) => {
        agent.loading = false
      })
    }
  }
}

const loadMappingData = async () => {
  if (isUnmounted || configLoading.value || !config.value) {
    return
  }
  await requestMappingData()
}

const refreshMapping = () => {
  if (isUnmounted || configLoading.value) {
    return
  }
  return config.value ? loadMappingData() : loadConfig()
}

const changeFamily = () => {
  const agent = visibleAgents.value.find(item => item.addr === currentAgent.value)
  if (!agent || agent.addr === config.value?.Addr) {
    if (currentBaseUrl.value) {
      currentBaseUrl.value = ''
      currentAgent.value = config.value?.Addr || ''
      return loadMappingData()
    }
    return
  }
  return switchAgent(agent)
}

const switchAgent = async (agent: MonitorAgent) => {
  if (isUnmounted || configLoading.value || !config.value || !agents.value.includes(agent)) {
    return
  }
  agents.value.forEach((item) => {
    item.loading = false
  })
  agent.loading = true
  currentAgent.value = agent.addr
  currentBaseUrl.value = agent.addr === config.value?.Addr
    ? '' : `http://${nodeEndpoint(addressFor(agent.addr, agent.alternate, family.value) || agent.addr, config.value.Port)}`
  await loadMappingData()
}

const updateChart = (data: ChinaMapData) => {
  if (!chart || !isMapReady.value) {
    return
  }

  const styles = window.getComputedStyle(document.documentElement)
  const textColor = styles.getPropertyValue('--color-text-primary').trim() || '#303133'
  const secondaryTextColor = styles.getPropertyValue('--color-text-secondary').trim() || '#606266'

  const option: EChartsOption = {
    backgroundColor: 'transparent',
    title: {
      text: data.text,
      subtext: data.noRecentData ? '' : data.subtext,
      left: 'center',
      textStyle: {
        color: textColor,
        fontWeight: 700,
        fontSize: 20
      },
      subtextStyle: {
        color: secondaryTextColor
      }
    },
    tooltip: {
      trigger: 'item',
      confine: true,
      formatter: (params) => {
        const item = Array.isArray(params) ? params[0] : params
        if (!item || activeLine.value !== 'all') return formatMappingTooltip(item ?? {})
        const heading = formatMappingTooltip({ ...item, seriesName: t('mapping.fastest') })
        return [heading, ...lines.value.map(line =>
          escapeTooltipText(lineLabel(line)) + ': ' + comparison(line, item.name)
        )].join('<br/>')
      }
    },
    visualMap: {
      min: 0,
      max: 200,
      left: 24,
      bottom: 24,
      text: [t('common.high'), t('common.low')],
      textStyle: {
        color: secondaryTextColor
      },
      pieces: [
        { gt: 200, color: '#dc5c65' },
        { gt: 150, lte: 200, color: '#de9b19' },
        { gt: 100, lte: 150, color: '#99c33c' },
        { gt: 50, lte: 100, color: '#2f7df6' },
        { lte: 50, color: '#1f9f6a' }
      ]
    },
    series: [{
      id: 'selected-line',
      name: lineLabel(activeLine.value),
      type: 'map',
      map: 'china',
      data: activeLine.value === 'all' ? fastest.value : data.avgdelay[prefix.value + activeLine.value] ?? [],
      emphasis: { label: { color: '#ffffff' } }
    }]
  }

  try {
    chart.setOption(option, { notMerge: true })
  } catch (error) {
    // Rendering can fail independently of a successful response. Keep the
    // accepted data so the chart retry can draw it without another request.
    isMapReady.value = false
    chartError.value = true
    console.error('绘制地图失败', error)
  }
}

const initChart = (): Promise<void> => {
  if (isUnmounted) {
    return Promise.resolve()
  }
  if (chartLoadPromise) {
    return chartLoadPromise
  }

  chartLoading.value = true
  chartError.value = false
  const promise = (async () => {
    try {
      const [{ echarts }, { default: chinaMap }] = await Promise.all([
        import('@/utils/echartsMap'),
        import('china-map-geojson/lib/china')
      ])
      if (isUnmounted || !chartRef.value) {
        return
      }

      echarts.registerMap('china', chinaMap)
      // Retire the previous renderer before replacing it. A failed init must
      // not leave a disposed chart marked ready for data updates or export.
      isMapReady.value = false
      chart?.dispose()
      chart = null
      chart = echarts.init(chartRef.value)
      isMapReady.value = true
      if (latestData.value) {
        updateChart(latestData.value)
      }
    } catch (error) {
      if (!isUnmounted) {
        isMapReady.value = false
        chartError.value = true
        console.error('加载地图组件失败', error)
      }
    } finally {
      if (!isUnmounted) {
        chartLoading.value = false
      }
    }
  })()

  chartLoadPromise = promise
  void promise.finally(() => {
    if (chartLoadPromise === promise) {
      chartLoadPromise = null
    }
  })
  return promise
}

const resizeChart = debounce(() => {
  if (isUnmounted || !chart || !isMapReady.value || chartLoading.value) return
  try {
    chart.resize()
  } catch (error) {
    isMapReady.value = false
    chartError.value = true
    console.error('调整地图尺寸失败', error)
  }
}, 200)

const handleResize = () => {
  if (!isUnmounted) resizeChart()
}

watch(
  () => sidebarStore.isCollapsed,
  () => {
    if (isUnmounted) return
    if (resizeTimer !== null) {
      window.clearTimeout(resizeTimer)
    }
    resizeTimer = window.setTimeout(() => {
      resizeTimer = null
      if (!isUnmounted) {
        handleResize()
      }
    }, 400)
  }
)

watch(
  [() => themeStore.theme, locale, selectedLine, family],
  () => {
    if (latestData.value) {
      updateChart(latestData.value)
    }
  },
  { flush: 'post' }
)

const saveMapImage = () => {
  if (isUnmounted || !chart || !canSaveMapImage.value) {
    return
  }

  try {
    downloadChartImage(chart, `smartping-map-${Date.now()}.png`, themeStore.theme === 'dark')
  } catch (error) {
    // Export failures do not invalidate the displayed chart or its data.
    console.error('导出地图图片失败', error)
    ElMessage.error(t('common.saveImageFailed'))
  }
}

onMounted(async () => {
  window.addEventListener('resize', handleResize)
  void initChart()
  await loadConfig()
})

onUnmounted(() => {
  isUnmounted = true
  resizeChart.cancel()
  configAbortController?.abort()
  mappingAbortController?.abort()
  configRequestId++
  mappingRequestId++
  if (resizeTimer !== null) {
    window.clearTimeout(resizeTimer)
    resizeTimer = null
  }
  isMapReady.value = false
  chartLoading.value = false
  latestData.value = null
  chartLoadPromise = null
  const previousChart = chart
  chart = null
  window.removeEventListener('resize', handleResize)
  try {
    previousChart?.dispose()
  } catch (error) {
    // A renderer failure must not retain our reference or window listener.
    console.error('销毁地图失败', error)
  }
})
</script>

<style scoped lang="scss">
.map-filters {
  gap: 12px;
  flex-wrap: wrap;
  margin-bottom: 12px;

  label, span { font-size: 13px; }
}

.mapping-view__date-kpi {
  font-size: 14px;
}

.mapping-view__map-shell {
  position: relative;
  min-height: 520px;
  height: min(72vh, 760px);
}

.mapping-view__refresh-error {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 12px;
  color: var(--color-danger);
  font-size: 13px;
}

.mapping-view__map {
  width: 100%;
  height: 100%;
}

.mapping-view__state {
  position: absolute;
  inset: 0;
  min-height: 0;
  padding: 24px;
  background: color-mix(in srgb, var(--color-bg-primary) 94%, transparent);
}

.mapping-view__state-icon {
  font-size: 28px;
}

.mapping-view__agent {
  width: 100%;
  border: none;
  cursor: pointer;
  font: inherit;

  &:disabled {
    cursor: wait;
    opacity: 0.6;
  }
}

.mapping-view__agent-dot {
  width: 10px;
  height: 10px;
  border-radius: 999px;
  background: var(--color-primary);
  animation: subtle-pulse 2.4s ease infinite;
}

@media (max-width: 900px) {
  .mapping-view__map-shell {
    min-height: 420px;
    height: 58vh;
  }
}
</style>
