import { nodeEndpoint } from '../utils/nodeEndpoint.js'
import { isAlertData, sortAlertDates, sortAlertRecords } from '../utils/alertData.js'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { runInNewContext } from 'node:vm'
import ts from 'typescript'
import * as vue from 'vue'
import { compileScript, parse } from 'vue/compiler-sfc'
import { mapWithConcurrency } from '../utils/concurrency.js'
import type { AlertData, AlertLog, MtrResult } from '../types/index.js'

const source = readFileSync(new URL('../../src/views/AlertsView.vue', import.meta.url), 'utf8')
const { descriptor } = parse(source)
const compiled = ts.transpileModule(compileScript(descriptor, { id: 'alerts-test' }).content, {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 }
}).outputText

interface AlertsSetup {
  alertQuery: vue.Ref<string>
  currentPage: vue.Ref<number>
  visibleAlerts: vue.ComputedRef<AlertLog[]>
  showMtr: (row: AlertLog) => void
  mtrData: vue.Ref<MtrResult[]>
  mtrVisible: vue.Ref<boolean>
  formatLossRate: (row: MtrResult) => string
  dates: vue.Ref<string[]>
  selectedDate: vue.Ref<string>
  alerts: vue.Ref<Array<AlertLog & { refreshFailed: boolean }>>
  hasRetainedAlerts: vue.ComputedRef<boolean>
  lastUpdatedAt: vue.Ref<Date | null>
  alertsLoadError: vue.Ref<boolean>
  failedNodes: vue.ComputedRef<number>
  configLoading: vue.Ref<boolean>
  alertsLoading: vue.Ref<boolean>
  nodes: vue.Ref<Array<{ name: string; addr: string; loading: boolean; error: boolean }>>
  loadConfig: () => Promise<void>
  loadAlerts: (date?: string) => Promise<void>
  loadAllAlerts: () => Promise<void> | undefined
  retryAlerts: () => Promise<void> | undefined
  loadAlertsByDate: (date: string) => Promise<void> | undefined
}

function alertLog(source: string, time = '2026-09-06 12:00'): AlertLog {
  return {
    Logtime: time,
    Targetip: '192.0.2.3',
    Targetname: 'target',
    Fromip: source,
    Fromname: source,
    Tracert: '[]'
  }
}

test('partial alert refresh retains failed source records and replaces successful source records', async (t) => {
  const { view, getAlerts } = createView(t)
  const a = alertLog('192.0.2.1')
  const b = alertLog('192.0.2.2', '2026-09-06 13:00')
  getAlerts.mock.mockImplementation(async (url) => ({
    dates: ['2026-09-06'], logs: [url.includes('192.0.2.1') ? a : b]
  }))
  await view.loadConfig()
  const nextA = { ...a, Logtime: '2026-09-06 14:00' }
  getAlerts.mock.mockImplementation(async (url) => {
    if (url.includes('192.0.2.2')) throw new Error('offline')
    return { dates: ['2026-09-06'], logs: [nextA] }
  })
  await view.retryAlerts()
  assert.deepEqual(Array.from(view.alerts.value, (log) => log.Logtime), [nextA.Logtime, b.Logtime])
  assert.deepEqual(Array.from(view.alerts.value, (log) => log.refreshFailed), [false, true])
  assert.equal(view.hasRetainedAlerts.value, true)
  assert.equal(view.failedNodes.value, 1)
  assert.equal(view.alertsLoadError.value, false)

  // A valid empty response replaces cached records, including after failure.
  getAlerts.mock.mockImplementation(async () => ({ dates: [], logs: [] }))
  await view.retryAlerts()
  assert.equal(view.alerts.value.length, 0)
  assert.equal(view.hasRetainedAlerts.value, false)
  assert.equal(view.failedNodes.value, 0)
})

test('total alert refresh failure preserves records and timestamp until sources recover', async (t) => {
  const { view, getAlerts } = createView(t)
  getAlerts.mock.mockImplementation(async (url) => ({ dates: ['2026-09-06'], logs: [alertLog(url)] }))
  await view.loadConfig()
  const updatedAt = view.lastUpdatedAt.value
  getAlerts.mock.mockImplementation(async () => { throw new Error('offline') })
  for (let retry = 0; retry < 2; retry++) {
    await view.retryAlerts()
    assert.equal(view.alerts.value.length, 2)
    assert.ok(view.alerts.value.every((log) => log.refreshFailed))
    assert.equal(view.hasRetainedAlerts.value, true)
    assert.equal(view.lastUpdatedAt.value, updatedAt)
    assert.equal(view.alertsLoadError.value, true)
  }
  getAlerts.mock.mockImplementation(async (url) => ({ dates: ['2026-09-06'], logs: [alertLog(url)] }))
  await view.retryAlerts()
  assert.equal(view.alerts.value.length, 2)
  assert.ok(view.alerts.value.every((log) => !log.refreshFailed))
  assert.equal(view.hasRetainedAlerts.value, false)
  assert.equal(view.alertsLoadError.value, false)
  assert.notEqual(view.lastUpdatedAt.value, updatedAt)
})

test('malformed alert refresh preserves only the affected source previous records', async (t) => {
  const { view, getAlerts } = createView(t)
  getAlerts.mock.mockImplementation(async (url) => ({ dates: ['2026-09-06'], logs: [alertLog(url)] }))
  await view.loadConfig()
  getAlerts.mock.mockImplementation(async (url) => url.includes('192.0.2.2')
    ? { dates: [], logs: [null] } as unknown as AlertData
    : { dates: [], logs: [] })
  await view.retryAlerts()
  assert.equal(view.alerts.value.length, 1)
  assert.ok(view.alerts.value[0]!.Fromip.includes('192.0.2.2'))
  assert.equal(view.alerts.value[0]!.refreshFailed, true)
  assert.equal(view.hasRetainedAlerts.value, true)
  assert.equal(view.failedNodes.value, 1)
})

test('invalid alert dates and times retain source snapshots and successful update time', async (t) => {
  const { view, getAlerts } = createView(t)
  getAlerts.mock.mockImplementation(async (url) => ({ dates: ['2026-09-06'], logs: [alertLog(url)] }))
  await view.loadConfig()
  const updatedAt = view.lastUpdatedAt.value
  const originalRecords = Array.from(view.alerts.value, (record) => record.Logtime)
  for (const response of [
    { dates: ['2026-02-30'], logs: [] },
    { dates: ['tomorrow'], logs: [] },
    { dates: ['2026-09-06'], logs: [alertLog('new', '2026-09-06 25:00')] },
    { dates: ['2026-09-06'], logs: [alertLog('new', '2026-02-30 12:00')] }
  ]) {
    getAlerts.mock.mockImplementation(async () => response)
    await view.retryAlerts()
    assert.equal(view.failedNodes.value, 2)
    assert.equal(view.alertsLoadError.value, true)
    assert.equal(view.lastUpdatedAt.value, updatedAt)
    assert.deepEqual([...view.dates.value], ['2026-09-06'])
    assert.deepEqual(Array.from(view.alerts.value, (record) => record.Logtime), originalRecords)
    assert.ok(view.alerts.value.every((record) => record.refreshFailed))
  }

  getAlerts.mock.mockImplementation(async (url) => url.includes('192.0.2.2')
    ? { dates: ['invalid'], logs: [] }
    : { dates: ['2026-09-07'], logs: [alertLog(url, '2026-09-07 00:00')] })
  await view.retryAlerts()
  assert.equal(view.failedNodes.value, 1)
  assert.equal(view.alertsLoadError.value, false)
  assert.notEqual(view.lastUpdatedAt.value, updatedAt)
  assert.deepEqual([...view.dates.value], ['2026-09-07', '2026-09-06'])
  assert.deepEqual(Array.from(view.alerts.value, (record) => record.refreshFailed), [false, true])

  getAlerts.mock.mockImplementation(async () => ({ dates: [], logs: [] }))
  await view.retryAlerts()
  assert.equal(view.failedNodes.value, 0)
  assert.equal(view.alertsLoadError.value, false)
  assert.equal(view.hasRetainedAlerts.value, false)
  assert.equal(view.alerts.value.length, 0)
  assert.equal(view.dates.value.length, 0)
})

test('an initially invalid alert timestamp can recover with compatible stored records', async (t) => {
  const { view, getAlerts } = createView(t)
  getAlerts.mock.mockImplementation(async (url) => ({
    dates: ['2026-09-06'], logs: [alertLog(url, 'not-a-timestamp')]
  }))
  await view.loadConfig()
  assert.equal(view.failedNodes.value, 2)
  assert.equal(view.alertsLoadError.value, true)
  assert.equal(view.lastUpdatedAt.value, null)
  assert.equal(view.alerts.value.length, 0)
  assert.equal(view.dates.value.length, 0)

  // SQLite's date() can report the UTC day while the record keeps its offset.
  const time = '2026-09-06 23:59:59.123-08:00'
  getAlerts.mock.mockImplementation(async (url) => ({
    dates: ['2026-09-07'], logs: [alertLog(url, time)]
  }))
  await view.retryAlerts()
  assert.equal(view.failedNodes.value, 0)
  assert.equal(view.alertsLoadError.value, false)
  assert.ok(view.lastUpdatedAt.value)
  assert.deepEqual([...view.dates.value], ['2026-09-07'])
  assert.deepEqual(Array.from(view.alerts.value, (record) => record.Logtime), [time, time])
})

test('alert aggregation orders mixed time formats and retains source failure markers', async (t) => {
  const { view, getAlerts } = createView(t)
  const noon = alertLog('a', '2026-09-06T12:00')
  const afternoon = alertLog('b', '2026-09-06 13:00')
  const archiveDates = ['-0002-01-01', '-0001-01-01', '2026-09-06']
  getAlerts.mock.mockImplementation(async (url) => ({
    dates: archiveDates, logs: [url.includes('192.0.2.1') ? noon : afternoon]
  }))
  await view.loadConfig()
  assert.deepEqual(Array.from(view.alerts.value, (record) => record.Logtime), [afternoon.Logtime, noon.Logtime])
  assert.deepEqual([...view.dates.value], ['2026-09-06', '-0001-01-01', '-0002-01-01'])
  getAlerts.mock.mockImplementation(async (url) => {
    if (url.includes('192.0.2.2')) throw new Error('offline')
    return { dates: ['2026-09-06'], logs: [alertLog('a', '2026-09-06  14:00')] }
  })
  await view.retryAlerts()
  assert.deepEqual(Array.from(view.alerts.value, (record) => record.Logtime), ['2026-09-06  14:00', afternoon.Logtime])
  assert.deepEqual(Array.from(view.alerts.value, (record) => record.refreshFailed), [false, true])
  assert.deepEqual([...view.dates.value], ['2026-09-06', '-0001-01-01', '-0002-01-01'])
  assert.equal(view.failedNodes.value, 1)
  assert.equal(view.hasRetainedAlerts.value, true)
})

test('date changes discard cached source records even when returning to a previous date', async (t) => {
  const { view, getAlerts } = createView(t)
  await view.loadConfig()
  getAlerts.mock.mockImplementation(async (url) => ({ dates: ['2026-09-06'], logs: [alertLog(url)] }))
  await view.loadAlertsByDate('2026-09-06')
  getAlerts.mock.mockImplementation(async () => { throw new Error('offline') })
  await view.loadAlertsByDate('2026-09-05')
  await view.loadAlertsByDate('2026-09-06')
  assert.equal(view.alerts.value.length, 0)
  assert.equal(view.hasRetainedAlerts.value, false)
  assert.equal(view.lastUpdatedAt.value, null)
})

for (const change of ['port', 'local address', 'removed source']) {
  test(`config reload discards cached alert records after changing ${change}`, async (t) => {
    const { view, getAlerts, config } = createView(t)
    getAlerts.mock.mockImplementation(async (url) => ({ dates: ['2026-09-06'], logs: [alertLog(url)] }))
    await view.loadConfig()
    if (change === 'port') config.Port++
    else if (change === 'local address') config.Addr = '192.0.2.1'
    else config.Network = { a: config.Network.a } as typeof config.Network
    getAlerts.mock.mockImplementation(async () => { throw new Error('offline') })
    await view.loadConfig()
    assert.equal(view.alerts.value.length, 0)
    assert.equal(view.hasRetainedAlerts.value, false)
    assert.equal(view.lastUpdatedAt.value, null)
  })
}

test('alert freshness follows the responding source rather than log payload addresses', async (t) => {
  const { view, getAlerts } = createView(t)
  const log = alertLog('192.0.2.9')
  getAlerts.mock.mockImplementation(async (url) => ({
    dates: ['2026-09-06'], logs: url.includes('192.0.2.2') ? [log] : []
  }))
  await view.loadConfig()
  getAlerts.mock.mockImplementation(async (url) => {
    if (url.includes('192.0.2.2')) throw new Error('offline')
    return { dates: [], logs: [] }
  })
  await view.retryAlerts()
  assert.equal(view.alerts.value.length, 1)
  assert.equal(view.alerts.value[0]!.Fromip, log.Fromip)
  assert.equal(view.alerts.value[0]!.refreshFailed, true)
})

test('superseded refresh responses cannot replace or mark retained alert records', async (t) => {
  const { view, getAlerts } = createView(t)
  getAlerts.mock.mockImplementation(async (url) => ({ dates: ['2026-09-06'], logs: [alertLog(url)] }))
  await view.loadConfig()
  const pending: Array<{ resolve: (data: AlertData) => void, reject: (error: Error) => void }> = []
  getAlerts.mock.mockImplementation(() => new Promise((resolve, reject) => pending.push({ resolve, reject })))
  const previous = view.retryAlerts()
  getAlerts.mock.mockImplementation(async (url) => {
    if (url.includes('192.0.2.2')) throw new Error('offline')
    return { dates: ['2026-09-07'], logs: [alertLog(url, '2026-09-07 12:00')] }
  })
  await view.retryAlerts()
  const logs = view.alerts.value
  const updatedAt = view.lastUpdatedAt.value
  pending[0]!.reject(new Error('late failure'))
  pending[1]!.resolve({ dates: ['outdated'], logs: [alertLog('outdated')] })
  await previous
  assert.equal(view.alerts.value, logs)
  assert.equal(view.hasRetainedAlerts.value, true)
  assert.equal(view.failedNodes.value, 1)
  assert.equal(view.lastUpdatedAt.value, updatedAt)
  assert.deepEqual([...view.dates.value], ['2026-09-07', '2026-09-06'])
})

test('unmount aborts alert refresh and late responses cannot modify retained records', async (t) => {
  const { view, getAlerts, unmount } = createView(t)
  getAlerts.mock.mockImplementation(async (url) => ({ dates: ['2026-09-06'], logs: [alertLog(url)] }))
  await view.loadConfig()
  const logs = view.alerts.value
  const updatedAt = view.lastUpdatedAt.value
  const pending: Array<(data: AlertData) => void> = []
  const signals: AbortSignal[] = []
  getAlerts.mock.mockImplementation((_url, _date, signal) => {
    signals.push(signal!)
    return new Promise((resolve) => pending.push(resolve))
  })
  const request = view.retryAlerts()
  unmount()
  assert.equal(signals.length, 2)
  assert.ok(signals.every((signal) => signal.aborted))
  pending.forEach((resolve) => resolve({ dates: ['outdated'], logs: [alertLog('outdated')] }))
  await request
  assert.equal(view.alerts.value, logs)
  assert.equal(view.lastUpdatedAt.value, updatedAt)
  assert.equal(view.hasRetainedAlerts.value, false)
  assert.deepEqual([...view.dates.value], ['2026-09-06'])
})

function createView(t: test.TestContext) {
  const showError = t.mock.fn((_message: string) => {})
  const getAlerts = t.mock.fn(async (_baseUrl: string, _date?: string, _signal?: AbortSignal): Promise<AlertData> => ({
    dates: [],
    logs: []
  }))
  const config: {
    Addr: string
    Port: number
    Network: Record<string, { Addr: string; Name: string; Topology: object[] }>
  } = {
    Addr: '127.0.0.1',
    Port: 8899,
    Network: {
      a: { Addr: '192.0.2.1', Name: 'a', Topology: [{}] },
      b: { Addr: '192.0.2.2', Name: 'b', Topology: [{}] }
    }
  }
  const fetchConfig = t.mock.fn(async (_signal?: AbortSignal) => config)
  let unmount!: () => void
  const dependencies: Record<string, unknown> = {
    vue: { ...vue, onMounted: () => {}, onUnmounted: (callback: () => void) => { unmount = callback } },
    'vue-i18n': { useI18n: () => ({ t: (key: string) => key }) },
    'vue-router': { useRouter: () => ({}) },
    'element-plus': { ElMessage: { error: showError } },
    '@element-plus/icons-vue': {},
    '@/plugins/elementPlusAlertsStyles': {},
    '@/components/common/RefreshStatus.vue': {},
    '@/api': {
      isRequestCanceled: (error: unknown) =>
        error instanceof DOMException && error.name === 'AbortError'
    },
    '@/api/config': { fetchConfig },
    '@/api/alert': { getAlerts },
    '@/utils/alertData': { isAlertData, sortAlertDates, sortAlertRecords },
    '@/utils/concurrency': { mapWithConcurrency },
    '@/utils/nodeEndpoint': { nodeEndpoint },
    '@/utils/format': { displayName: (name: string) => name, formatTime: () => '12:00' }
  }
  const exports: { default?: { setup: (props: object, context: object) => AlertsSetup } } = {}
  runInNewContext(compiled, {
    exports,
    AbortController,
    console: { error: () => {} },
    require: (name: string) => {
      assert.ok(name in dependencies, `Unexpected dependency: ${name}`)
      return dependencies[name]
    }
  })
  const scope = vue.effectScope()
  t.after(() => { unmount(); scope.stop() })
  const view = scope.run(() => exports.default!.setup({}, { expose: () => {} }))!
  return { view, getAlerts, config, fetchConfig, showError, unmount }
}

test('MTR details reject invalid measurements while preserving valid zero and full loss', (t) => {
  const { view, showError } = createView(t)
  const valid = { Host: '192.0.2.1', Send: 3, Loss: 1, Last: 1000, Avg: 1000, Best: 0, Wrst: 2000, StDev: 0.001 }
  const display = (data: unknown) => view.showMtr({ Tracert: JSON.stringify(data) } as AlertLog)
  display([valid])
  assert.equal(view.mtrVisible.value, true)
  assert.equal(view.formatLossRate(view.mtrData.value[0]!), '33.33%')
  const baseline = view.mtrData.value
  const invalid = [
    ...['Send', 'Loss', 'Last', 'Avg', 'Best', 'Wrst', 'StDev'].map((key) => ({ ...valid, [key]: -1 })),
    { ...valid, Send: 1.5 }, { ...valid, Loss: 0.5 }, { ...valid, Loss: 4 },
    { ...valid, Send: Number.MAX_SAFE_INTEGER + 1 }
  ]
  for (const value of invalid) {
    view.mtrVisible.value = false
    display([value])
    assert.equal(view.mtrData.value, baseline)
    assert.equal(view.mtrVisible.value, false)
  }
  assert.equal(showError.mock.callCount(), invalid.length)
  assert.ok(showError.mock.calls.every((call) => call.arguments[0] === 'alerts.mtrUnavailable'))
  for (const sent of [0, 3]) {
    display([{ Host: '???', Send: sent, Loss: sent, Last: 0, Avg: 0, Best: 0, Wrst: 0, StDev: 0 }])
    assert.equal(view.mtrVisible.value, true)
    assert.equal(view.formatLossRate(view.mtrData.value[0]!), sent ? '100.00%' : '--')
  }
})

test('alert aggregation reads the local node directly and remote nodes through the proxy', async (t) => {
  const { view, getAlerts, config } = createView(t)
  config.Addr = '192.0.2.1'
  await view.loadConfig()
  assert.deepEqual(getAlerts.mock.calls.map((call) => call.arguments[0]), ['', 'http://192.0.2.2:8899'])
  await view.loadAlertsByDate('2026-09-20')
  const calls = getAlerts.mock.calls.slice(-2)
  assert.deepEqual(calls.map((call) => call.arguments[0]), ['', 'http://192.0.2.2:8899'])
  assert.ok(calls.every((call) => call.arguments[1] === '2026-09-20'))
  assert.equal(view.failedNodes.value, 0)
})

test('alert archives retain offline node dates and replace them after recovery', async (t) => {
  const { view, getAlerts } = createView(t)
  getAlerts.mock.mockImplementation(async (url) => ({
    dates: [url.includes('192.0.2.1') ? '2026-09-06' : '2026-09-05'],
    logs: []
  }))
  await view.loadConfig()
  assert.deepEqual([...view.dates.value], ['2026-09-06', '2026-09-05'])
  getAlerts.mock.mockImplementation(async (url) => {
    if (url.includes('192.0.2.2')) throw new Error('offline')
    return { dates: ['2026-09-07'], logs: [] }
  })
  await view.retryAlerts()
  assert.deepEqual([...view.dates.value], ['2026-09-07', '2026-09-05'])
  assert.equal(view.failedNodes.value, 1)
  getAlerts.mock.mockImplementation(async () => ({ dates: [], logs: [] }))
  await view.retryAlerts()
  assert.equal(view.dates.value.length, 0)
  assert.equal(view.failedNodes.value, 0)
})

test('failed alert refresh does not record a successful update', async (t) => {
  const { view, getAlerts } = createView(t)
  getAlerts.mock.mockImplementation(async () => {
    throw new Error('offline')
  })
  await view.loadConfig()
  assert.equal(view.lastUpdatedAt.value, null)
  getAlerts.mock.mockImplementation(async () => ({ dates: ['2026-09-06'], logs: [] }))
  await view.retryAlerts()
  const updatedAt = view.lastUpdatedAt.value
  assert.ok(updatedAt)
  getAlerts.mock.mockImplementation(async () => {
    throw new Error('offline')
  })
  await view.retryAlerts()
  assert.equal(view.lastUpdatedAt.value, updatedAt)
  assert.equal(view.alertsLoadError.value, true)
  assert.deepEqual([...view.dates.value], ['2026-09-06'])
})

test('malformed alert responses fail only the affected node and recover on retry', async (t) => {
  const { view, getAlerts } = createView(t)
  const log: AlertLog = {
    Logtime: '2026-09-06 12:00',
    Targetip: '192.0.2.3',
    Targetname: 'target',
    Fromip: '192.0.2.1',
    Fromname: 'a',
    Tracert: '[]'
  }
  const good = { dates: ['2026-09-06'], logs: [log] }
  const malformed: unknown[] = [
    null,
    {},
    { dates: null, logs: [] },
    { dates: [42], logs: [] },
    { dates: ['bad archive'], logs: null },
    { dates: ['bad archive'], logs: [null] },
    ...Object.keys(log).map((key) => ({
      dates: ['bad archive'],
      logs: [{ ...log, [key]: 42 }]
    }))
  ]
  await view.loadConfig()
  for (const response of malformed) {
    getAlerts.mock.mockImplementation(async (url) =>
      url.includes('192.0.2.1') ? good : (response as AlertData)
    )
    await view.retryAlerts()
    assert.equal(view.failedNodes.value, 1)
    assert.equal(view.alertsLoadError.value, false)
    assert.equal(view.alerts.value.length, 1)
    assert.equal(view.alerts.value[0]!.Targetip, log.Targetip)
    assert.deepEqual([...view.dates.value], good.dates)
    assert.ok(view.lastUpdatedAt.value)
  }
  const lastUpdated = view.lastUpdatedAt.value
  getAlerts.mock.mockImplementation(
    async () => ({ dates: [], logs: [null] }) as unknown as AlertData
  )
  await view.retryAlerts()
  assert.equal(view.failedNodes.value, 2)
  assert.equal(view.alertsLoadError.value, true)
  assert.equal(view.lastUpdatedAt.value, lastUpdated)
  getAlerts.mock.mockImplementation(async () => ({ dates: [], logs: [] }))
  await view.retryAlerts()
  assert.equal(view.failedNodes.value, 0)
  assert.equal(view.alertsLoadError.value, false)
  assert.equal(view.alerts.value.length, 0)
  assert.equal(view.dates.value.length, 0)
})

test('switching alert dates clears old records and ignores superseded results', async (t) => {
  const { view, getAlerts } = createView(t)
  const log: AlertLog = {
    Logtime: '2026-09-06 12:00',
    Targetip: '192.0.2.3',
    Targetname: 'target',
    Fromip: '192.0.2.1',
    Fromname: 'a',
    Tracert: '[]'
  }
  getAlerts.mock.mockImplementation(async () => ({ dates: ['2026-09-06'], logs: [log] }))
  await view.loadConfig()
  const resolvers: Array<(data: AlertData) => void> = []
  getAlerts.mock.mockImplementation(() => new Promise((resolve) => resolvers.push(resolve)))
  const oldRequest = view.retryAlerts()
  getAlerts.mock.mockImplementation(async () => {
    throw new Error('offline')
  })
  const nextRequest = view.loadAlertsByDate('2026-09-05')
  assert.equal(view.alerts.value.length, 0)
  assert.equal(view.lastUpdatedAt.value, null)
  await nextRequest
  resolvers.forEach((resolve) => resolve({ dates: ['outdated'], logs: [log] }))
  await oldRequest
  assert.equal(view.alerts.value.length, 0)
  assert.equal(view.lastUpdatedAt.value, null)
  assert.deepEqual([...view.dates.value], ['2026-09-06'])
})

test('alert config reload preserves the selected date and removes obsolete archives', async (t) => {
  const { view, getAlerts, config } = createView(t)
  getAlerts.mock.mockImplementation(async () => ({ dates: ['2026-09-06'], logs: [] }))
  await view.loadConfig()
  await view.loadAlertsByDate('2026-09-05')
  getAlerts.mock.mockImplementation(async (_url, date) => {
    assert.equal(date, '2026-09-05')
    return { dates: ['2026-09-05'], logs: [] }
  })
  await view.loadConfig()
  assert.deepEqual([...view.dates.value], ['2026-09-05'])
  config.Network = {} as typeof config.Network
  await view.loadConfig()
  assert.equal(view.dates.value.length, 0)
  assert.equal(view.lastUpdatedAt.value, null)
})

test('alert unmount blocks late config, date, refresh and direct query callbacks', async (t) => {
  const { view, getAlerts, fetchConfig, unmount } = createView(t)
  getAlerts.mock.mockImplementation(async (url) => ({ dates: ['2026-09-06'], logs: [alertLog(url)] }))
  await view.loadConfig()
  await view.loadAlertsByDate('2026-09-06')
  const configCalls = fetchConfig.mock.callCount()
  const alertCalls = getAlerts.mock.callCount()
  const records = view.alerts.value
  const dates = view.dates.value
  const updatedAt = view.lastUpdatedAt.value
  unmount()
  await view.loadConfig()
  await view.loadAlerts('2026-09-05')
  await view.loadAlertsByDate('2026-09-05')
  await view.loadAllAlerts()
  await view.retryAlerts()
  assert.equal(fetchConfig.mock.callCount(), configCalls)
  assert.equal(getAlerts.mock.callCount(), alertCalls)
  assert.equal(view.selectedDate.value, '2026-09-06')
  assert.equal(view.alerts.value, records)
  assert.equal(view.dates.value, dates)
  assert.equal(view.lastUpdatedAt.value, updatedAt)
  assert.equal(view.configLoading.value, false)
  assert.equal(view.alertsLoading.value, false)
  assert.ok(view.nodes.value.every((node) => !node.loading && !node.error))
})

test('alert config reload pauses date and refresh callbacks then queries the new sources', async (t) => {
  const { view, getAlerts, fetchConfig } = createView(t)
  getAlerts.mock.mockImplementation(async (url) => ({ dates: ['2026-09-06'], logs: [alertLog(url)] }))
  await view.loadConfig()
  await view.loadAlertsByDate('2026-09-06')
  const records = view.alerts.value
  const dates = view.dates.value
  const updatedAt = view.lastUpdatedAt.value
  let release!: () => void
  const gate = new Promise<void>((resolve) => { release = resolve })
  t.after(() => release())
  fetchConfig.mock.mockImplementation(async () => {
    await gate
    return { Addr: '192.0.2.10', Port: 9000, Network: {
      local: { Addr: '192.0.2.10', Name: 'new local', Topology: [{}] },
      remote: { Addr: '192.0.2.20', Name: 'new remote', Topology: [{}] }
    } }
  })
  getAlerts.mock.resetCalls()
  const pending = view.loadConfig()
  await view.loadAlertsByDate('2026-09-05')
  await view.retryAlerts()
  await view.loadAllAlerts()
  try {
    assert.equal(getAlerts.mock.callCount(), 0)
    assert.equal(view.selectedDate.value, '2026-09-06')
    assert.equal(view.alerts.value, records)
    assert.equal(view.dates.value, dates)
    assert.equal(view.lastUpdatedAt.value, updatedAt)
    assert.equal(view.alertsLoading.value, false)
  } finally {
    release()
    await pending
  }
  assert.deepEqual(getAlerts.mock.calls.map((call) => call.arguments[0]), ['', 'http://192.0.2.20:9000'])
  assert.ok(getAlerts.mock.calls.every((call) => call.arguments[1] === '2026-09-06'))
  await view.loadAlertsByDate('2026-09-05')
  assert.equal(view.selectedDate.value, '2026-09-05')
  assert.ok(getAlerts.mock.calls.slice(-2).every((call) => call.arguments[1] === '2026-09-05'))
  assert.equal(view.configLoading.value, false)
  assert.equal(view.alertsLoading.value, false)
})

test('alert retry recovers from an initial config load failure', async (t) => {
  const { view, getAlerts, fetchConfig } = createView(t)
  fetchConfig.mock.mockImplementationOnce(async () => { throw new Error('offline') })
  await view.loadConfig()
  assert.equal(view.alertsLoadError.value, true)
  assert.equal(view.configLoading.value, false)
  assert.equal(getAlerts.mock.callCount(), 0)
  getAlerts.mock.mockImplementation(async (url) => ({ dates: ['2026-09-06'], logs: [alertLog(url)] }))
  await view.retryAlerts()
  assert.equal(fetchConfig.mock.callCount(), 2)
  assert.equal(getAlerts.mock.callCount(), 2)
  assert.equal(view.alertsLoadError.value, false)
  assert.equal(view.alerts.value.length, 2)
  assert.equal(view.configLoading.value, false)
  assert.equal(view.alertsLoading.value, false)
})

test('alert unmount cancels active nodes without dispatching queued queries or accepting late results', async (t) => {
  for (const fail of [false, true]) {
    const { view, getAlerts, config, unmount } = createView(t)
    config.Network = Object.fromEntries(Array.from({ length: 6 }, (_, i) => {
      const addr = `192.0.2.${i + 1}`
      return [addr, { Addr: addr, Name: addr, Topology: [{}] }]
    }))
    getAlerts.mock.mockImplementation(async (url) => ({ dates: ['2026-09-06'], logs: [alertLog(url)] }))
    await view.loadConfig()
    const records = view.alerts.value
    const dates = view.dates.value
    const updatedAt = view.lastUpdatedAt.value
    let release!: () => void
    const gate = new Promise<void>((resolve) => { release = resolve })
    t.after(() => release())
    getAlerts.mock.resetCalls()
    getAlerts.mock.mockImplementation(async () => {
      await gate
      if (fail) throw new Error('late failure')
      return { dates: ['outdated'], logs: [alertLog('outdated')] }
    })
    const pending = view.retryAlerts()
    assert.equal(getAlerts.mock.callCount(), 4)
    unmount()
    assert.ok(getAlerts.mock.calls.every((call) => call.arguments[2]!.aborted))
    release()
    await pending
    assert.equal(getAlerts.mock.callCount(), 4)
    assert.equal(view.alerts.value, records)
    assert.equal(view.dates.value, dates)
    assert.equal(view.lastUpdatedAt.value, updatedAt)
    assert.equal(view.hasRetainedAlerts.value, false)
    assert.equal(view.failedNodes.value, 0)
    assert.equal(view.alertsLoadError.value, false)
  }
})

test('alert unmount cancels config reload and ignores its late success or failure', async (t) => {
  for (const fail of [false, true]) {
    const { view, getAlerts, fetchConfig, config, showError, unmount } = createView(t)
    getAlerts.mock.mockImplementation(async (url) => ({ dates: ['2026-09-06'], logs: [alertLog(url)] }))
    await view.loadConfig()
    await view.loadAlertsByDate('2026-09-06')
    const records = view.alerts.value
    const dates = view.dates.value
    const updatedAt = view.lastUpdatedAt.value
    let release!: () => void
    const gate = new Promise<void>((resolve) => { release = resolve })
    t.after(() => release())
    fetchConfig.mock.mockImplementation(async () => {
      await gate
      if (fail) throw new Error('late config failure')
      return { ...config, Addr: '192.0.2.10', Port: 9000 }
    })
    const alertCalls = getAlerts.mock.callCount()
    const pending = view.loadConfig()
    const signal = fetchConfig.mock.calls.at(-1)!.arguments[0]!
    unmount()
    assert.equal(signal.aborted, true)
    release()
    await pending
    assert.equal(getAlerts.mock.callCount(), alertCalls)
    assert.equal(view.selectedDate.value, '2026-09-06')
    assert.equal(view.alerts.value, records)
    assert.equal(view.dates.value, dates)
    assert.equal(view.lastUpdatedAt.value, updatedAt)
    assert.equal(view.alertsLoadError.value, false)
    assert.equal(showError.mock.callCount(), 0)
  }
})

test('alert search matches both endpoints across pages without fetching again', async (t) => {
  const { view, getAlerts } = createView(t)
  const logs = Array.from({ length: 41 }, (_, i) => alertLog('192.0.2.' + i))
  Object.assign(logs[40]!, {
    Fromname: 'Edge North', Targetname: 'Gateway', Targetip: '2001:DB8::99'
  })
  getAlerts.mock.mockImplementation(async (url) => ({
    dates: [], logs: url.includes('192.0.2.1') ? logs : []
  }))
  await view.loadConfig()
  assert.equal(view.visibleAlerts.value.length, 20)
  view.currentPage.value = 3
  assert.equal(view.visibleAlerts.value.length, 1)
  for (const query of [' NORTH ', 'gateWAY', '192.0.2.40', 'db8::99']) {
    view.alertQuery.value = query
    assert.equal(view.currentPage.value, 1)
    assert.equal(view.visibleAlerts.value.length, 1)
    assert.equal(view.visibleAlerts.value[0], view.alerts.value[40])
  }
  view.alertQuery.value = 'missing'
  assert.equal(view.visibleAlerts.value.length, 0)
  view.alertQuery.value = ''
  assert.equal(view.visibleAlerts.value.length, 20)
  assert.equal(view.alerts.value.length, 41)
  assert.equal(getAlerts.mock.callCount(), 2)
})

test('alert refresh preserves valid pages, clamps shrinking results and resets on date change', async (t) => {
  const { view, getAlerts } = createView(t)
  const logs = Array.from({ length: 41 }, (_, i) => alertLog('source-' + i))
  getAlerts.mock.mockImplementation(async (url) => ({
    dates: ['2026-09-06'], logs: url.includes('192.0.2.1') ? logs.slice() : []
  }))
  await view.loadConfig()
  view.alertQuery.value = 'source'
  view.currentPage.value = 3
  await view.retryAlerts()
  assert.equal(view.currentPage.value, 3)
  logs.length = 23
  await view.retryAlerts()
  assert.equal(view.currentPage.value, 2)
  assert.equal(view.visibleAlerts.value.length, 3)
  await view.loadAlertsByDate('2026-09-06')
  assert.equal(view.currentPage.value, 1)
  assert.equal(view.alertQuery.value, 'source')
})
