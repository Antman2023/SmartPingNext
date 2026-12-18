<template>
  <div class="page-shell tools-view">
    <div class="page-header">
      <div class="page-heading">
        <span class="page-eyebrow">{{ $t('tools.title') }}</span>
        <h1 class="page-title">{{ $t('tools.title') }}</h1>
        <p class="page-subtitle">{{ $t('tools.subtitle') }}</p>
      </div>

      <div class="page-actions">
        <div class="page-kpis">
          <div class="page-kpi">
            <span class="page-kpi__label">{{ $t('common.probes') }}</span>
            <strong class="page-kpi__value">{{ checkedCount }}</strong>
          </div>
          <div class="page-kpi">
            <span class="page-kpi__label">{{ $t('common.loaded') }}</span>
            <strong class="page-kpi__value">{{ successCount }}</strong>
          </div>
          <div class="page-kpi">
            <span class="page-kpi__label">{{ $t('common.issues') }}</span>
            <strong class="page-kpi__value">{{ errorCount }}</strong>
          </div>
          <div class="page-kpi">
            <span class="page-kpi__label">{{ $t('tools.lastRun') }}</span>
            <strong class="page-kpi__value tools-view__time-kpi">{{ lastRunLabel || '--' }}</strong>
          </div>
        </div>
      </div>
    </div>

    <section v-if="configLoading && !config" class="surface-panel empty-state">
      <el-icon class="is-loading"><Loading /></el-icon>
      <span>{{ $t('common.loading') }}</span>
    </section>

    <section v-else-if="configError && !config" class="surface-panel empty-state">
      <el-icon class="tools-view__state-icon text-danger"><Warning /></el-icon>
      <span>{{ $t('common.configLoadFailedNetwork') }}</span>
      <el-button size="small" @click="loadConfig">{{ $t('common.retry') }}</el-button>
    </section>

    <template v-else>
      <section class="surface-panel">
        <div class="surface-panel__header">
          <div>
            <h2 class="surface-panel__title">{{ $t('tools.check') }}</h2>
            <p class="surface-panel__description">{{ target || $t('tools.enterTarget') }}</p>
          </div>
        </div>

        <div class="tools-view__search">
          <select
            v-model="toolType"
            class="ip-select"
            :disabled="checking"
            :aria-label="$t('tools.toolType')"
            @change="resetResults"
          >
            <option value="ping">ICMP PING</option>
            <option value="mtr">MTR</option>
          </select>
          <select
            v-model="family"
            class="ip-select"
            :disabled="checking"
            :aria-label="$t('common.ipFamily')"
            @change="resetResults"
          >
            <option value="auto">{{ $t('tools.autoFamily') }}</option>
            <option value="v4">IPv4</option>
            <option value="v6">IPv6</option>
          </select>
          <el-input
            v-model="target"
            :aria-label="$t('tools.enterTarget')"
            :placeholder="$t('tools.enterTarget')"
            @keyup.enter="runCheck"
          />
          <div class="tools-view__run-actions">
            <el-button type="primary" :loading="checking" :disabled="configLoading" @click="runCheck">
              {{ $t('tools.check') }}
            </el-button>
            <el-button :disabled="!checking" @click="cancelCheck">{{ $t('tools.stopCheck') }}</el-button>
          </div>
        </div>
      </section>

      <section class="surface-panel">
        <div class="surface-panel__header">
          <div>
            <h2 class="surface-panel__title">{{ $t('tools.title') }}</h2>
            <p v-if="runTarget" class="surface-panel__description">
              {{ $t('tools.resultTarget', { target: runTarget }) }}
            </p>
            <p v-else class="surface-panel__description">{{ results.length }} {{ $t('common.probes') }}</p>
          </div>
        </div>

        <div class="table-scroll">
          <el-table
            :data="sortedResults"
            :default-sort="defaultSort"
            row-key="addr"
            stripe
            style="width: 100%"
            @sort-change="updateSort"
          >
            <el-table-column width="54" align="center">
              <template #header>
                <el-checkbox
                  :model-value="allProbesChecked"
                  :indeterminate="someProbesChecked"
                  :disabled="checking || configLoading || !results.length"
                  :aria-label="$t('tools.toggleAllProbes')"
                  @change="setAllProbesChecked"
                />
              </template>
              <template #default="{ row }">
                <el-checkbox
                  v-model="row.checked"
                  :disabled="checking || configLoading"
                  :aria-label="$t('tools.toggleProbe', { name: row.name })"
                />
              </template>
            </el-table-column>
            <el-table-column prop="name" :label="$t('common.node')" min-width="140">
              <template #default="{ row }">
                {{ row.name }}<template v-if="row.addr === config?.Addr"> · {{ $t('mapping.local') }}</template>
              </template>
            </el-table-column>
            <el-table-column :label="$t('tools.resolvedIP')" min-width="160">
              <template #default="{ row }">
                <span class="mono">{{ row.result?.ip || '-' }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="toolType === 'mtr'" :label="$t('tools.route')" min-width="610">
              <template #default="{ row }">
                <table v-if="row.result?.mtr" class="tools-view__hops">
                  <thead>
                    <tr>
                      <th v-for="key in ['hop', 'host', 'sent', 'packetLoss', 'average', 'range']" :key="key">
                        {{ $t(`tools.${key}`) }}
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="(hop, index) in row.result.mtr" :key="index">
                      <td>{{ Number(index) + 1 }}</td>
                      <td class="mono">{{ hop.Host }}</td>
                      <td>{{ hop.Send }}</td>
                      <td :class="{ 'text-danger': hop.Loss > 0 }">{{ (100 * hop.Loss / hop.Send).toFixed(1) }}%</td>
                      <td>{{ hop.Loss === hop.Send ? '—' : milliseconds(hop.Avg) }}</td>
                      <td>{{ hop.Loss === hop.Send ? '—' : milliseconds(hop.Best) + ' / ' + milliseconds(hop.Wrst) }}</td>
                    </tr>
                  </tbody>
                </table>
                <span v-else>—</span>
              </template>
            </el-table-column>
            <template v-else>
              <el-table-column :label="$t('tools.sent')" width="80" align="center">
                <template #default="{ row }">
                  {{ row.result?.ping?.SendPk ?? '-' }}
                </template>
              </el-table-column>
              <el-table-column :label="$t('tools.received')" width="80" align="center">
                <template #default="{ row }">
                  {{ row.result?.ping?.RevcPk ?? '-' }}
                </template>
              </el-table-column>
              <el-table-column
                prop="LossPk"
                :label="$t('tools.packetLoss')"
                width="110"
                align="center"
                sortable="custom"
              >
                <template #default="{ row }">
                  <span :class="{ 'text-danger': row.result?.ping?.LossPk > 0 }">
                    {{ row.result?.ping?.LossPk !== undefined ? row.result.ping.LossPk + '%' : '-' }}
                  </span>
                </template>
              </el-table-column>
              <el-table-column
                prop="AvgDelay"
                :label="$t('tools.latencyByAverage')"
                min-width="200"
                sortable="custom"
              >
                <template #default="{ row }">
                  <template v-if="row.result?.ping?.RevcPk > 0">
                    <span class="tools-view__delay mono">
                      {{ row.result.ping.MinDelay?.toFixed(1) || '-' }} /
                      {{ row.result.ping.AvgDelay?.toFixed(1) || '-' }} /
                      {{ row.result.ping.MaxDelay?.toFixed(1) || '-' }} ms
                    </span>
                  </template>
                  <span v-else>-</span>
                </template>
              </el-table-column>
            </template>
            <el-table-column :label="$t('common.status')" width="108" align="center">
              <template #default="{ row }">
                <el-icon v-if="row.loading" class="is-loading"><Loading /></el-icon>
                <el-tooltip
                  v-else-if="row.error || row.result?.status === 'false'"
                  :content="rowErrorMessage(row as ResultRow)"
                  placement="top"
                >
                  <span class="tools-view__status text-danger">
                    <el-icon><Warning /></el-icon>
                    <span>{{ $t('tools.failed') }}</span>
                  </span>
                </el-tooltip>
                <span
                  v-else-if="row.result?.status === 'true'"
                  class="tools-view__status text-success"
                >
                  <el-icon><SuccessFilled /></el-icon>
                  <span>{{ $t(toolType === 'mtr' ? 'tools.completed' : 'tools.succeeded') }}</span>
                </span>
                <span v-else class="tools-view__status tools-view__status--muted">
                  {{ row.canceled ? $t('tools.canceled') : $t('tools.notRun') }}
                </span>
              </template>
            </el-table-column>
            <template #empty>
              <div class="empty-state tools-view__empty">
                <span>{{ $t('tools.noProbeNodes') }}</span>
              </div>
            </template>
          </el-table>
        </div>
      </section>
    </template>
  </div>
</template>

<script setup lang="ts">
import { nodeEndpoint } from '@/utils/nodeEndpoint'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import {
  ElCheckbox,
  ElInput,
  ElMessage,
  ElTable,
  ElTableColumn,
  ElTooltip
} from 'element-plus'
import { useI18n } from 'vue-i18n'
import '@/plugins/elementPlusToolsStyles'
import { Loading, SuccessFilled, Warning } from '@element-plus/icons-vue'
import { isRequestCanceled } from '@/api'
import { fetchConfig } from '@/api/config'
import { runTools, type ToolFamily } from '@/api/tools'
import { mapWithConcurrency } from '@/utils/concurrency'
import { formatTime } from '@/utils/format'
import type { Config, MtrResponse, ToolsResult } from '@/types'

interface ResultRow {
  name: string
  addr: string
  port: number
  checked: boolean
  loading: boolean
  canceled: boolean
  result: ToolsResult | MtrResponse | null
  error: string | null
}

type SortMetric = 'AvgDelay' | 'LossPk'
type SortOrder = 'ascending' | 'descending'

const defaultSort = { prop: 'AvgDelay', order: 'ascending' } as const
const { t } = useI18n()
const config = ref<Config | null>(null)
const toolType = ref<'ping' | 'mtr'>('ping')
const family = ref<ToolFamily>('auto')
const target = ref('')
const runTarget = ref('')
const checking = ref(false)
const results = ref<ResultRow[]>([])
const sort = ref<{ prop: SortMetric; order: SortOrder } | null>(defaultSort)
const configLoading = ref(true)
const configError = ref(false)
const lastRunAt = ref<Date | null>(null)
let isUnmounted = false
let configRequestId = 0
let checkRequestId = 0
let configAbortController: AbortController | null = null
let checkAbortController: AbortController | null = null
const CHECK_CONCURRENCY = 4

const updateSort = ({ prop, order }: { prop: string | null; order: SortOrder | null }) => {
  sort.value = order && (prop === 'AvgDelay' || prop === 'LossPk') ? { prop, order } : null
}

const sortValue = (row: ResultRow, metric: SortMetric): number | undefined => {
  const ping = row.result?.ping
  if (!ping || (metric === 'AvgDelay' && ping.RevcPk === 0)) return undefined
  return ping[metric]
}

const sortedResults = computed(() => {
  const active = sort.value
  if (!active) return results.value

  const direction = active.order === 'ascending' ? 1 : -1
  return [...results.value].sort((left, right) => {
    const leftValue = sortValue(left, active.prop)
    const rightValue = sortValue(right, active.prop)
    if (leftValue === undefined) return rightValue === undefined ? 0 : 1
    if (rightValue === undefined) return -1
    return (leftValue - rightValue) * direction
  })
})

const checkedRows = computed(() => results.value.filter((row) => row.checked))
const checkedCount = computed(() => checkedRows.value.length)
const allProbesChecked = computed(() => checkedCount.value > 0 && checkedCount.value === results.value.length)
const someProbesChecked = computed(() => checkedCount.value > 0 && !allProbesChecked.value)
const successCount = computed(
  () => results.value.filter((row) => row.result?.status === 'true').length
)
const errorCount = computed(
  () => results.value.filter((row) => row.error || row.result?.status === 'false').length
)
const lastRunLabel = computed(() => (lastRunAt.value ? formatTime(lastRunAt.value) : ''))

const setAllProbesChecked = (checked: string | number | boolean) => {
  if (typeof checked !== 'boolean' || isUnmounted || configLoading.value || checking.value) return
  for (const row of results.value) {
    row.checked = checked
  }
}

const cancelCheck = () => {
  const controller = checkAbortController
  if (!controller || isUnmounted) return

  checkAbortController = null
  checkRequestId++
  for (const row of results.value) {
    if (row.loading) {
      row.loading = false
      row.canceled = true
    }
  }
  lastRunAt.value = new Date()
  checking.value = false
  controller.abort()
}

const loadConfig = async () => {
  if (isUnmounted) {
    return
  }
  configAbortController?.abort()
  cancelCheck()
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
    target.value = cfg.Addr
    runTarget.value = ''
    lastRunAt.value = null

    const probes = Object.values(cfg.Network)
      .filter(node => node.Smartping || node.Addr === cfg.Addr)
      .map(({ Addr, Name }) => ({ Addr, Name }))
    if (!probes.some(node => node.Addr === cfg.Addr)) {
      probes.push({ Addr: cfg.Addr, Name: cfg.Name || cfg.Addr })
    }
    results.value = probes.map((node) => ({
      name: node.Addr === cfg.Addr ? cfg.Name || node.Name || cfg.Addr : node.Name,
      addr: node.Addr,
      port: cfg.Port,
      checked: true,
      loading: false,
      canceled: false,
      result: null,
      error: null
    }))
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

const resetResults = () => {
  runTarget.value = ''
  lastRunAt.value = null
  for (const row of results.value) {
    row.result = null
    row.error = null
    row.canceled = false
  }
}

const milliseconds = (ns: number) => (ns / 1e6).toFixed(2) + ' ms'

const isMtrResponse = (value: unknown): value is MtrResponse => {
  const result = value as MtrResponse | null
  return result?.status === 'true' && typeof result.ip === 'string' && !!result.ip &&
    result.error === '' && Array.isArray(result.mtr) && result.mtr.length > 0 &&
    result.mtr.length <= 32 && result.mtr.every(hop =>
      typeof hop?.Host === 'string' && !!hop.Host && Number.isSafeInteger(hop.Send) &&
      hop.Send > 0 && Number.isSafeInteger(hop.Loss) && hop.Loss >= 0 && hop.Loss <= hop.Send &&
      [hop.Best, hop.Avg, hop.Wrst].every(n => Number.isFinite(n) && n >= 0) &&
      hop.Best <= hop.Avg && hop.Avg <= hop.Wrst)
}

const isToolsResult = (value: unknown): value is ToolsResult => {
  if (typeof value !== 'object' || value === null) return false
  const result = value as Record<string, unknown>
  if (
    result.status !== 'true' ||
    typeof result.ip !== 'string' ||
    typeof result.error !== 'string' ||
    typeof result.ping !== 'object' ||
    result.ping === null
  )
    return false
  const ping = result.ping as Record<string, unknown>
  if (!['SendPk', 'RevcPk', 'LossPk', 'MinDelay', 'AvgDelay', 'MaxDelay'].every(
    (key) => typeof ping[key] === 'number' && Number.isFinite(ping[key]) && ping[key] >= 0
  )) return false
  const sent = ping.SendPk as number
  const received = ping.RevcPk as number
  if (!Number.isSafeInteger(sent) || !Number.isSafeInteger(received) || sent === 0 ||
    received > sent || !Number.isInteger(ping.LossPk) || (ping.LossPk as number) > 100) return false
  // Match the node's integer percentage without losing precision when safe
  // counters are multiplied by 100. A successful result must include probes.
  const expectedLoss = Number((BigInt(sent) - BigInt(received)) * 100n / BigInt(sent))
  if (ping.LossPk !== expectedLoss) return false
  // No received replies use failure placeholders rather than measured RTTs.
  if (received === 0) return true
  const minimum = ping.MinDelay as number
  const average = ping.AvgDelay as number
  const maximum = ping.MaxDelay as number
  return minimum <= average && average <= maximum &&
    (received !== 1 || minimum === maximum)
}

const runCheck = async () => {
  if (isUnmounted || configLoading.value || checking.value) {
    return
  }

  const normalizedTarget = target.value.trim()
  if (!normalizedTarget) {
    ElMessage.warning(t('tools.enterTarget'))
    return
  }

  const selected = checkedRows.value
  if (selected.length === 0) {
    ElMessage.warning(t('tools.selectProbe'))
    return
  }

  const mode = toolType.value
  const requestedFamily = family.value
  const requestId = ++checkRequestId
  const controller = new AbortController()
  checkAbortController = controller
  target.value = normalizedTarget
  runTarget.value = normalizedTarget
  checking.value = true
  results.value.forEach((row) => {
    row.loading = row.checked
    row.canceled = false
    row.result = null
    row.error = null
  })

  try {
    await mapWithConcurrency(
      selected,
      CHECK_CONCURRENCY,
      async (row) => {
        try {
          const result = await runTools(
            row.addr === config.value?.Addr ? '' : nodeEndpoint(row.addr, row.port),
            normalizedTarget,
            controller.signal,
            mode,
            requestedFamily
          )
          if (isUnmounted || requestId !== checkRequestId) {
            return
          }
          if (result?.status === 'false' && typeof result.error === 'string' && result.error.trim()) {
            throw new Error(result.error)
          }
          if (!(mode === 'mtr' ? isMtrResponse(result) : isToolsResult(result))) {
            throw new Error(t('tools.invalidResponse'))
          }
          // Older probes can ignore the family parameter and return IPv4.
          if (requestedFamily !== 'auto' && result.ip.includes(':') !== (requestedFamily === 'v6')) {
            throw new Error(t('tools.familyMismatch'))
          }
          row.result = result
        } catch (error: unknown) {
          if (isRequestCanceled(error) || isUnmounted || requestId !== checkRequestId) {
            return
          }
          row.error = error instanceof Error ? error.message : t('tools.requestFailed')
        } finally {
          if (!isUnmounted && requestId === checkRequestId) {
            row.loading = false
          }
        }
      },
      controller.signal
    )
  } catch (error) {
    if (!isRequestCanceled(error)) throw error
  } finally {
    if (checkAbortController === controller) {
      checkAbortController = null
    }
    if (!isUnmounted && requestId === checkRequestId) {
      checking.value = false
      lastRunAt.value = new Date()
    }
  }
}

const rowErrorMessage = (row: ResultRow) =>
  row.error || row.result?.error || t('tools.requestFailed')

onMounted(() => {
  loadConfig()
})

onUnmounted(() => {
  isUnmounted = true
  configAbortController?.abort()
  checkAbortController?.abort()
  configRequestId++
  checkRequestId++
})
</script>

<style scoped lang="scss">
.tools-view__hops {
  width: 100%;
  text-align: left;
  font-variant-numeric: tabular-nums;
  border-collapse: collapse;
}

.tools-view__hops th,
.tools-view__hops td {
  padding: 4px;
  overflow-wrap: anywhere;
  border-bottom: 1px solid var(--el-border-color-lighter);
}

.tools-view__search {
  display: grid;
  grid-template-columns: 135px 120px minmax(0, 1fr) auto;
  gap: 12px;
}

.tools-view__search .ip-select {
  min-height: 32px;
}

.tools-view__run-actions {
  display: flex;
  gap: 8px;
}

.tools-view__run-actions :deep(.el-button + .el-button) {
  margin-left: 0;
}

.tools-view__delay {
  color: var(--color-text-regular);
}

.tools-view__time-kpi {
  font-size: 14px;
}

.tools-view__state-icon {
  font-size: 28px;
}

.tools-view__status {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  font-size: 12px;
  white-space: nowrap;
}

.tools-view__status--muted {
  color: var(--color-text-secondary);
}

.tools-view__empty {
  min-height: 160px;
}

@media (max-width: 900px) {
  .tools-view__search {
    grid-template-columns: 1fr;
  }

  .tools-view__run-actions :deep(.el-button) {
    flex: 1;
  }
}
</style>
