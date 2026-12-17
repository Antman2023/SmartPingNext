<template>
  <div class="page-shell reverse-view">
    <div class="page-frame">
      <div class="page-main">
        <section class="surface-panel monitor-panel" :class="{ 'is-compact': compact }">
          <header class="monitor-summary">
            <h1>{{ $t('reverse.title') }} · {{ displayName(config?.Name || 'SmartPingNext') }}</h1>
            <select
              :value="family"
              :disabled="configLoading"
              class="ip-select"
              :aria-label="$t('common.ipFamily')"
              @change="changeFamily($event)"
            >
              <option value="">{{ $t('common.allFamilies') }}</option>
              <option value="v4">IPv4</option>
              <option value="v6">IPv6</option>
            </select>
            <div class="monitor-summary__counts">
              <span>{{ $t('common.loaded') }} {{ loadedTargets }}/{{ reverseTargets.length }}</span>
              <span v-if="failedTargets" class="has-errors">
                {{ $t('common.loadFailed') }} {{ failedTargets }}
              </span>
            </div>
            <MonitorRefreshControl
              v-model="autoRefresh"
              :refreshing="configLoading || isRefreshing"
              :last-updated="lastUpdatedLabel"
              @refresh="refreshMonitor"
            />
          </header>

          <div v-if="configLoading && (!config || searching)" class="empty-state" aria-live="polite">
            <el-icon class="is-loading"><Loading /></el-icon>
            <span>{{ $t('common.loading') }}</span>
          </div>

          <div v-else-if="configError && !config" class="empty-state">
            <el-icon class="reverse-view__empty-icon reverse-view__empty-icon--danger">
              <Warning />
            </el-icon>
            <span>{{ $t('common.configLoadFailedNetwork') }}</span>
            <el-button size="small" @click="loadConfig()">{{ $t('common.retry') }}</el-button>
          </div>

          <div v-else-if="!reverseTargets.length" class="empty-state">
            <el-icon class="reverse-view__empty-icon"><InfoFilled /></el-icon>
            <span>{{ $t('common.noReverseTargets') }}</span>
          </div>

          <template v-else>
            <MonitorTargetToolbar
              v-model:query="targetQuery"
              v-model:page="currentPage"
              v-model:page-size="pageSize"
              :effective-size="effectiveSize"
              :total="targetMatchCount"
              :disabled="configLoading"
            />
            <div v-if="!targetMatchCount" class="empty-state" role="status">
              <span>{{ $t('common.noMatchingMonitorTargets') }}</span>
            </div>
            <div v-else :ref="setGrid" class="monitor-grid">
              <article
                v-for="target in visibleTargets"
                :key="target.fromAddr + '/' + target.targetIp"
                class="monitor-tile reverse-view__tile"
                role="button"
                :tabindex="configLoading ? -1 : 0"
                :aria-disabled="configLoading"
                @click="showDetail(target)"
                @keydown.enter.prevent="showDetail(target)"
                @keydown.space.prevent="showDetail(target)"
              >
                <div class="monitor-tile__header">
                  <h2 class="monitor-tile__title" :title="displayName(target.fromName)">
                    {{ displayName(target.fromName) }}
                  </h2>
                  <span
                    class="monitor-tile__status"
                    role="img"
                    :class="getStatusClass(target)"
                    :title="getStatusText(target)"
                    :aria-label="getStatusText(target)"
                  />
                </div>

                <div class="monitor-tile__body">
                  <MonitorChartSlot v-if="target.chartData" :lazy="visibleTargets.length > 48">
                    <PingMiniChart :data="target.chartData" :height="compact ? 128 : 138" />
                  </MonitorChartSlot>
                  <div v-else-if="target.loading" class="reverse-view__state">
                    <el-icon class="is-loading"><Loading /></el-icon>
                  </div>
                  <div v-else class="reverse-view__state reverse-view__state--danger">
                    <el-icon><Warning /></el-icon>
                    <span>{{ $t('common.loadFailed') }}</span>
                  </div>
                </div>
                <span class="sr-only">{{
                  $t('reverse.openDetail', { name: displayName(target.fromName) })
                }}</span>
              </article>
            </div>
          </template>
        </section>
      </div>

      <aside v-if="visibleAgents.length && (searching || visibleAgents.length > 1 || visibleAgents[0]?.addr !== currentAgent)" class="page-aside page-aside--narrow">
        <section class="surface-panel surface-panel--soft">
          <div class="surface-panel__header">
            <div>
              <h2 class="surface-panel__title">{{ $t('common.nodeList') }}</h2>
              <p class="surface-panel__description">
                {{ $t('common.probes') }} · {{ visibleAgents.length }}
              </p>
            </div>
          </div>

          <div class="list-stack">
            <button
              v-for="agent in visibleAgents"
              :key="agent.addr"
              type="button"
              class="list-row reverse-view__agent"
              :class="{ 'is-active': currentAgent === agent.addr }"
              :disabled="configLoading && !searching"
              :aria-pressed="currentAgent === agent.addr"
              @click="switchAgent(agent)"
            >
              <div class="list-row__meta">
                <el-icon v-if="agent.loading" class="is-loading"><Loading /></el-icon>
                <div v-else class="reverse-view__agent-dot"></div>
                <div class="list-row__text">
                  <span class="list-row__title" :title="displayName(agent.name)">{{ displayName(agent.name) }}</span>
                  <span class="list-row__caption">
                    {{ activeAddress(agent) || agent.addr }}<template v-if="agent.cloudLocal"> · {{ $t('config.cloudConfig') }}</template>
                  </span>
                </div>
              </div>
            </button>
          </div>
        </section>
      </aside>
    </div>

    <el-dialog v-model="detailVisible" :title="detailTitle" width="960px" destroy-on-close>
      <div class="detail-content">
        <div class="detail-toolbar">
          <el-date-picker
            v-model="startTime"
            type="datetime"
            :placeholder="$t('dashboard.startTime')"
            format="YYYY-MM-DD HH:mm"
            value-format="YYYY-MM-DD HH:mm"
            @change="useCustomTimeRange"
          />
          <el-date-picker
            v-model="endTime"
            type="datetime"
            :placeholder="$t('dashboard.endTime')"
            format="YYYY-MM-DD HH:mm"
            value-format="YYYY-MM-DD HH:mm"
            @change="useCustomTimeRange"
          />
          <el-button type="primary" :loading="detailLoading" @click="loadDetailData">
            {{ $t('common.query') }}
          </el-button>
          <el-button :disabled="!canSaveChartImage" @click="saveChartImage">
            {{ $t('common.saveImage') }}
          </el-button>
          <el-button-group>
            <el-button
              v-for="range in timeRanges"
              :key="range.hours"
              @click="setTimeRange(range.hours)"
            >
              {{ range.label }}
            </el-button>
          </el-button-group>
          <span class="reverse-view__refresh-label">{{ $t('common.autoRefresh') }}</span>
          <el-switch
            v-model="detailAutoRefresh"
            size="small"
            :aria-label="$t('common.autoRefresh')"
          />
        </div>

        <section v-loading="detailLoading" class="surface-panel monitor-detail-panel">
          <div
            v-if="detailData && !detailLoading && (detailError || !detailRangeMatches)"
            class="detail-refresh-error"
            role="status"
          >
            <el-icon><Warning /></el-icon>
            <span v-if="detailError">{{ $t('common.showingPreviousData') }}</span>
            <span v-else>{{ $t('common.detailRangeChanged') }}</span>
          </div>
          <PingChart v-if="detailData" ref="pingChartRef" :data="detailData" :height="400" />
          <div v-else-if="detailError" class="empty-state reverse-view__detail-error">
            <el-icon><Warning /></el-icon>
            <span>{{ $t('common.dataLoadFailed') }}</span>
            <el-button size="small" @click="loadDetailData">{{ $t('common.retry') }}</el-button>
          </div>
          <div v-else class="empty-state">
            <span>{{ $t('common.loading') }}</span>
          </div>
        </section>
      </div>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { nodeEndpoint } from '@/utils/nodeEndpoint'
import { computed, defineAsyncComponent, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElDatePicker, ElDialog, ElMessage, ElSwitch } from 'element-plus'
import { InfoFilled, Loading, Warning } from '@element-plus/icons-vue'
import '@/plugins/elementPlusMonitorStyles'
import MonitorChartSlot from '@/components/common/MonitorChartSlot.vue'
import MonitorRefreshControl from '@/components/common/MonitorRefreshControl.vue'
import MonitorTargetToolbar from '@/components/common/MonitorTargetToolbar.vue'
import { orderedAddresses, orderedNodes } from '@/utils/configResponse'
import { useMonitorAgents, type MonitorAgent } from '@/composables/useMonitorAgents'
import { useMonitorTargetList } from '@/composables/useMonitorTargetList'
import { isRequestCanceled } from '@/api'
import { fetchConfig, fetchProxyConfig } from '@/api/config'
import { getProxyPingData } from '@/api/ping'
import { preloadAsync } from '@/utils/preloadAsync'
import { displayName, formatDateTime, formatTime } from '@/utils/format'
import { loadMonitorCharts } from '@/utils/monitorCharts'
import { isValidTimeRange, normalizeTimeRangeHours } from '@/utils/timeRange'
import { resolveRefreshInterval } from '@/utils/refreshInterval'
import type { Config, PingLogData } from '@/types'

const PingMiniChart = defineAsyncComponent(preloadAsync(() => import('@/components/charts/PingMiniChart.vue')))
const PingChart = defineAsyncComponent(() => import('@/components/charts/PingChart.vue'))

interface ReverseTarget {
  fromName: string
  fromAddr: string
  fromPort: number
  chartData: PingLogData | null
  loading: boolean
  error: boolean
  targetIp: string
}

const { t } = useI18n()
const config = ref<Config | null>(null)
const { agents, currentAgent, proxyFor, acceptConfig, family, visibleAgents,
  activeAddress, selectedFor, splitIdentity, ipFamily, addressFor } = useMonitorAgents(true)
const reverseTargets = ref<ReverseTarget[]>([])
const {
  setGrid, compact, targetQuery, targetMatchCount, currentPage, visibleTargets, pageSize, effectiveSize
} = useMonitorTargetList(
  reverseTargets, (target) => target.fromName, (target) => target.fromAddr, displayName
)

const detailVisible = ref(false)
const detailSourceName = ref('')
const detailTitle = computed(() =>
  `${displayName(detailSourceName.value)} -> ${displayName(config.value?.Name || '')}`
)
const detailData = ref<PingLogData | null>(null)
const detailDataRange = ref<{ start: string; end: string } | null>(null)
const detailLoading = ref(false)
const detailError = ref(false)
const startTime = ref('')
const endTime = ref('')
const relativeTimeRangeHours = ref<number | null>(null)
const currentTarget = ref<ReverseTarget | null>(null)
const pingChartRef = ref<{ saveAsImage: () => void } | null>(null)

const autoRefresh = ref(false)
const configLoading = ref(true)
const configError = ref(false)
const isRefreshing = ref(false)
const lastUpdatedAt = ref<Date | null>(null)
let refreshTimer: ReturnType<typeof setInterval> | null = null
const detailAutoRefresh = ref(false)
let detailRefreshTimer: ReturnType<typeof setInterval> | null = null
let isUnmounted = false
let configRequestId = 0
let chartRequestId = 0
let detailRequestId = 0
let configAbortController: AbortController | null = null
let chartAbortController: AbortController | null = null
let detailAbortController: AbortController | null = null
let detailQueryKey: string | null = null
const refreshInterval = computed(() => resolveRefreshInterval(config.value?.Base.Refresh))
const lastUpdatedLabel = computed(() =>
  lastUpdatedAt.value ? formatTime(lastUpdatedAt.value) : ''
)
const detailRangeMatches = computed(() =>
  detailDataRange.value?.start === startTime.value && detailDataRange.value.end === endTime.value
)
const canSaveChartImage = computed(() => detailVisible.value && detailData.value !== null &&
  detailRangeMatches.value &&
  pingChartRef.value !== null && !configLoading.value && !detailLoading.value)

const timeRanges = computed(() => [
  { label: t('dashboard.timeRanges.hour1'), hours: 1 },
  { label: t('dashboard.timeRanges.hour3'), hours: 3 },
  { label: t('dashboard.timeRanges.hour6'), hours: 6 },
  { label: t('dashboard.timeRanges.hour12'), hours: 12 },
  { label: t('dashboard.timeRanges.day1'), hours: 24 },
  { label: t('dashboard.timeRanges.day3'), hours: 72 },
  { label: t('dashboard.timeRanges.day7'), hours: 168 }
])

const loadedTargets = computed(
  () => reverseTargets.value.filter((target) => !target.loading && !target.error && !!target.chartData).length
)
const failedTargets = computed(
  () => reverseTargets.value.filter((target) => !target.loading && (target.error || !target.chartData)).length
)

const changeFamily = async (event: Event) => {
  const select = event.target as HTMLSelectElement
  const next = select.value
  select.value = family.value
  await loadConfig(selectedFor(next), next)
}

function targetsFor(cfg: Config, next: string) {
  const targets: ReverseTarget[] = []
  const alternate = cfg.Network[cfg.Addr]?.AlternateAddr
  const destinations = orderedAddresses(cfg.Addr, alternate)
  for (const [addr, network] of orderedNodes(cfg.Network)) {
    if (addr === cfg.Addr) continue
    for (const targetIp of destinations) {
      const protocol = ipFamily(targetIp)
      if (!addressFor(targetIp, undefined, next) || !network.Ping.includes(targetIp)) continue
      const source = addressFor(addr, network.AlternateAddr, protocol) ||
        (!next && addressFor(addr, network.AlternateAddr, ''))
      if (!source) continue
      targets.push({
        fromName: alternate ? network.Name + ' · IP' + protocol : network.Name,
        fromAddr: source,
        fromPort: cfg.Port,
        chartData: null,
        loading: false,
        error: false,
        targetIp
      })
    }
  }
  return targets
}

function hasSamples({ chartData }: ReverseTarget) {
  return chartData && [chartData.losspk, chartData.avgdelay, chartData.mindelay, chartData.maxdelay]
    .some(series => series.some(value => value !== '-'))
}

const searching = ref(false)
let rememberedProbe = ''

function preferenceKey(local: string, protocol: string) {
  return `smartping.reverse.${local}.${protocol || 'all'}`
}

function candidatesFor(local: string, protocol: string) {
  const candidates = [...visibleAgents.value]
  try {
    const preferred = sessionStorage.getItem(preferenceKey(local, protocol))
    const index = candidates.findIndex(agent => agent.addr === preferred)
    if (index > 0) candidates.unshift(...candidates.splice(index, 1))
  } catch {
    // Storage may be disabled. Keep the configured order.
  }
  return candidates
}

let entryAddress = ''

const loadConfig = async (agent?: MonitorAgent, next = family.value) => {
  if (isUnmounted) return
  // Invalidate detail synchronously; the dialog watcher runs on a later tick.
  detailAbortController?.abort()
  detailAbortController = null
  detailRequestId++
  detailVisible.value = false
  detailAutoRefresh.value = false
  detailLoading.value = false
  detailError.value = false
  detailData.value = null
  configAbortController?.abort()
  chartAbortController?.abort()
  chartAbortController = null
  chartRequestId++
  isRefreshing.value = false
  reverseTargets.value.forEach((target) => (target.loading = false))
  const controller = new AbortController()
  configAbortController = controller
  const requestId = ++configRequestId
  searching.value = false
  configLoading.value = true
  configError.value = false
  try {
    const proxyUrl = proxyFor(agent, next)
    const cfg = proxyUrl
      ? await fetchProxyConfig(proxyUrl, controller.signal)
      : await fetchConfig(controller.signal)
    if (isUnmounted || requestId !== configRequestId) {
      return
    }

    if (proxyUrl && agent && splitIdentity(cfg, agent, next)) {
      ElMessage.warning(t('common.splitIdentity'))
      return
    }
    family.value = next
    config.value = cfg
    lastUpdatedAt.value = null
    acceptConfig(cfg, agent)
    if (!proxyUrl) entryAddress = cfg.Addr
    rememberedProbe = ''

    reverseTargets.value = targetsFor(cfg, next)

    // Only the entry server knows which probes are reachable. Keep its list
    // while checking each remote's own configuration in sidebar order.
    if (!agent && !selectedFor(next) && visibleAgents.value.length) {
      searching.value = true
      for (const candidate of candidatesFor(cfg.Addr, next)) {
        candidate.loading = true
        try {
          const remote = await fetchProxyConfig(proxyFor(candidate, next), controller.signal, 5000)
          if (controller.signal.aborted || isUnmounted || requestId !== configRequestId) return
          if (splitIdentity(remote, candidate, next)) continue
          const targets = targetsFor(remote, next)
          if (!targets.length) continue
          acceptConfig(remote, candidate)
          config.value = remote
          reverseTargets.value = targets
          await loadAllCharts()
          if (controller.signal.aborted || isUnmounted || requestId !== configRequestId) return
          if (reverseTargets.value.some(hasSamples)) return
          lastUpdatedAt.value = null
        } catch {
          if (controller.signal.aborted || isUnmounted || requestId !== configRequestId) return
        } finally {
          candidate.loading = false
        }
      }
      acceptConfig(cfg)
      config.value = cfg
      reverseTargets.value = []
      return
    }

    configLoading.value = false
    await loadAllCharts()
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
      searching.value = false
      configLoading.value = false
    }
  }
}

const loadAllCharts = async () => {
  if (isUnmounted) return
  chartAbortController?.abort()
  const controller = new AbortController()
  chartAbortController = controller
  const requestId = ++chartRequestId
  const targets = [...reverseTargets.value]
  targets.forEach((target) => (target.loading = true))
  isRefreshing.value = true
  try {
    // Give small initial batches a chance to reach a fast source sooner.
    // Keep the normal request budget on refresh and for large networks.
    const workers = searching.value && targets.length > 4 && targets.length <= 12 ? 6 : 4
    await loadMonitorCharts(
      targets,
      workers,
      () => visibleTargets.value,
      (target) => loadChartData(target, requestId, controller.signal),
      controller.signal
    )
  } catch (error) {
    if (!isRequestCanceled(error)) throw error
  } finally {
    if (chartAbortController === controller) {
      chartAbortController = null
    }
    if (!isUnmounted && requestId === chartRequestId) {
      isRefreshing.value = false
      targets.forEach((target) => (target.loading = false))
    }
  }
}

const loadChartData = async (target: ReverseTarget, requestId: number, signal: AbortSignal) => {
  target.loading = true
  const baseUrl = `http://${nodeEndpoint(target.fromAddr, target.fromPort)}`
  const targetIp = target.targetIp
  try {
    const data = await getProxyPingData(baseUrl, targetIp, undefined, undefined, signal)
    if (isUnmounted || requestId !== chartRequestId) {
      return
    }
    target.chartData = data
    if (hasSamples(target) && currentAgent.value !== entryAddress) {
      // Reveal the winning probe immediately. The existing chart workers
      // continue in the background and are cancelled on manual selection.
      if (searching.value) {
        searching.value = false
        configLoading.value = false
      }
      if (rememberedProbe !== currentAgent.value) {
        rememberedProbe = currentAgent.value
        try {
          sessionStorage.setItem(preferenceKey(entryAddress, family.value), currentAgent.value)
        } catch {
          // The preference is optional.
        }
      }
    }
    target.error = false
    lastUpdatedAt.value = new Date()
  } catch (error) {
    if (isRequestCanceled(error) || isUnmounted || requestId !== chartRequestId) {
      return
    }
    console.error('加载图表数据失败', error)
    target.error = true
  } finally {
    if (!isUnmounted && requestId === chartRequestId) {
      target.loading = false
    }
  }
}

const switchAgent = async (agent: MonitorAgent) => {
  if (isUnmounted || (configLoading.value && !searching.value) || !config.value || !agents.value.includes(agent)) return
  agent.loading = true
  try {
    await loadConfig(agent)
  } finally {
    agent.loading = false
  }
}

const DEFAULT_TIME_RANGE_HOURS = normalizeTimeRangeHours(import.meta.env.VITE_DEFAULT_TIME_RANGE)

const showDetail = async (target: ReverseTarget) => {
  if (isUnmounted || configLoading.value || !reverseTargets.value.includes(target)) return
  detailRequestId++
  detailQueryKey = null
  detailData.value = null
  detailLoading.value = false
  detailError.value = false
  detailSourceName.value = target.fromName
  currentTarget.value = target
  detailVisible.value = true
  setTimeRange(DEFAULT_TIME_RANGE_HOURS, false)
  await loadDetailData()
}

const loadDetailData = async () => {
  if (isUnmounted || configLoading.value || !detailVisible.value || !currentTarget.value) {
    return
  }

  detailAbortController?.abort()
  detailAbortController = null
  const requestId = ++detailRequestId
  const target = currentTarget.value
  const baseUrl = `http://${nodeEndpoint(target.fromAddr, target.fromPort)}`
  if (relativeTimeRangeHours.value !== null) {
    setTimeRange(relativeTimeRangeHours.value, false)
  }
  const start = startTime.value
  const end = endTime.value
  if (!isValidTimeRange(start, end)) {
    detailLoading.value = false
    ElMessage.warning(t('common.invalidTimeRange'))
    return
  }
  const queryKey = JSON.stringify([baseUrl, target.targetIp, relativeTimeRangeHours.value ?? [start, end]])
  if (queryKey !== detailQueryKey) {
    detailQueryKey = queryKey
    detailData.value = null
  }
  const controller = new AbortController()
  detailAbortController = controller
  detailLoading.value = true
  detailError.value = false
  try {
    const data = await getProxyPingData(baseUrl, target.targetIp, start, end, controller.signal)
    if (isUnmounted || requestId !== detailRequestId || !detailVisible.value) {
      return
    }
    detailData.value = data
    detailDataRange.value = { start, end }
  } catch (error) {
    if (
      isRequestCanceled(error) ||
      isUnmounted ||
      requestId !== detailRequestId ||
      !detailVisible.value
    ) {
      return
    }
    console.error('加载数据失败', error)
    detailError.value = true
  } finally {
    if (detailAbortController === controller) {
      detailAbortController = null
    }
    if (!isUnmounted && requestId === detailRequestId && detailVisible.value) {
      detailLoading.value = false
    }
  }
}

const useCustomTimeRange = () => {
  if (isUnmounted || configLoading.value || !detailVisible.value) return
  relativeTimeRangeHours.value = null
}

const setTimeRange = (hours: number, shouldLoad = true) => {
  if (isUnmounted || configLoading.value || !detailVisible.value) return
  relativeTimeRangeHours.value = hours
  const end = new Date()
  const start = new Date(end.getTime() - hours * 60 * 60 * 1000)
  startTime.value = formatDateTime(start)
  endTime.value = formatDateTime(end)

  if (shouldLoad) {
    loadDetailData()
  }
}

const saveChartImage = () => {
  if (isUnmounted || !canSaveChartImage.value) return
  pingChartRef.value?.saveAsImage()
}

const getStatusClass = (target: ReverseTarget) => {
  if (target.loading) {
    return 'status-chip--active'
  }
  if (target.error && target.chartData) return 'status-chip--warning'
  if (target.error || !target.chartData) {
    return 'status-chip--danger'
  }
  return 'status-chip--success'
}

const getStatusText = (target: ReverseTarget) => {
  if (target.loading) {
    return t('common.loading')
  }
  if (target.error && target.chartData) {
    return t('common.refreshFailed')
  }
  if (!target.chartData) {
    return t('common.loadFailed')
  }
  return t('common.loaded')
}

const refreshChartsIfVisible = () => {
  if (document.visibilityState === 'visible' && !configLoading.value && !isRefreshing.value) {
    loadAllCharts()
  }
}

const refreshMonitor = () => {
  if (isUnmounted || configLoading.value || isRefreshing.value) return
  if (config.value && (reverseTargets.value.length || selectedFor(family.value))) {
    return loadAllCharts()
  }
  return loadConfig()
}

const refreshDetailIfVisible = () => {
  if (!isValidTimeRange(startTime.value, endTime.value)) return
  if (document.visibilityState === 'visible' && detailVisible.value && !detailLoading.value) {
    return loadDetailData()
  }
}

const handleVisibilityChange = () => {
  if (document.visibilityState !== 'visible') {
    return
  }
  if (autoRefresh.value) {
    refreshChartsIfVisible()
  }
  if (detailAutoRefresh.value && detailVisible.value) {
    refreshDetailIfVisible()
  }
}

onMounted(() => {
  document.addEventListener('visibilitychange', handleVisibilityChange)
  loadConfig()
})

watch([autoRefresh, refreshInterval], ([enabled, interval]) => {
  if (refreshTimer) {
    clearInterval(refreshTimer)
    refreshTimer = null
  }

  if (enabled) {
    refreshTimer = setInterval(refreshChartsIfVisible, interval)
  }
})

watch([detailAutoRefresh, refreshInterval], ([enabled, interval]) => {
  if (detailRefreshTimer) {
    clearInterval(detailRefreshTimer)
    detailRefreshTimer = null
  }

  if (enabled) {
    detailRefreshTimer = setInterval(refreshDetailIfVisible, interval)
  }
})

watch(detailVisible, (visible) => {
  if (!visible) {
    detailAbortController?.abort()
    detailAbortController = null
    detailRequestId++
    detailAutoRefresh.value = false
    detailLoading.value = false
    detailError.value = false
  }
})

onUnmounted(() => {
  isUnmounted = true
  configAbortController?.abort()
  chartAbortController?.abort()
  detailAbortController?.abort()
  document.removeEventListener('visibilitychange', handleVisibilityChange)
  configRequestId++
  chartRequestId++
  detailRequestId++
  if (refreshTimer) {
    clearInterval(refreshTimer)
    refreshTimer = null
  }

  if (detailRefreshTimer) {
    clearInterval(detailRefreshTimer)
    detailRefreshTimer = null
  }
})
</script>

<style scoped lang="scss">
.reverse-view__tile {
  animation: page-rise 0.45s ease both;
}

.reverse-view__state {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  color: var(--color-text-secondary);
}

.reverse-view__state--danger {
  color: var(--color-danger);
}

.reverse-view__empty-icon {
  font-size: 26px;
  color: var(--color-text-secondary);
}

.reverse-view__empty-icon--danger {
  color: var(--color-danger);
}

.reverse-view__agent {
  width: 100%;
  border: none;
  cursor: pointer;
  font: inherit;

  &:disabled {
    cursor: wait;
    opacity: 0.6;
  }
}

.reverse-view__agent-dot {
  flex-shrink: 0;
  width: 10px;
  height: 10px;
  border-radius: 999px;
  background: var(--color-primary);
  animation: subtle-pulse 2.4s ease infinite;
}

.reverse-view__detail-error .el-icon {
  font-size: 24px;
  color: var(--color-danger);
}

.reverse-view__refresh-label {
  font-size: 13px;
  color: var(--color-text-secondary);
}
</style>
