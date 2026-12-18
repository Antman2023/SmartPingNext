import { orderedAddresses, orderedNodes } from '../utils/configResponse.js'
import { useMonitorAgents, type MonitorAgent } from '../composables/useMonitorAgents.js'
import { nodeEndpoint } from '../utils/nodeEndpoint.js'
import { preloadAsync } from '../utils/preloadAsync.js'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test, { beforeEach } from 'node:test'
import { createPinia, setActivePinia } from 'pinia'
import { useMonitorDisplayStore } from '../stores/monitorDisplay.js'
import { setImmediate } from 'node:timers/promises'
import { runInNewContext } from 'node:vm'
import ts from 'typescript'
import * as vue from 'vue'
import { compileScript, parse } from 'vue/compiler-sfc'
import { loadMonitorCharts } from '../utils/monitorCharts.js'
import { isValidTimeRange, normalizeTimeRangeHours } from '../utils/timeRange.js'
import { resolveRefreshInterval } from '../utils/refreshInterval.js'
import type { PingLogData } from '../types/index.js'
import { isPingLogData } from '../utils/pingData.js'
import { autoSize, fitMonitorPage, monitorSizes, useMonitorTargetList } from '../composables/useMonitorTargetList.js'

beforeEach(() => { setActivePinia(createPinia()) })

test('monitor density follows interface settings across both views', () => {
  const identity = (value: string) => value
  const makeList = () => useMonitorTargetList(vue.ref(['node']), identity, identity, identity)
  const forward = makeList()
  const settings = useMonitorDisplayStore()
  assert.equal(forward.compact.value, false)
  settings.compact = true
  assert.equal(forward.compact.value, true)
  const reverse = makeList()
  assert.equal(reverse.compact.value, true)
  settings.compact = false
  assert.equal(reverse.compact.value, false)
})

interface Target {
  name: string
  addr: string
  fromName: string
  targetIp: string
  loading: boolean
  error: boolean
  chartData: PingLogData | null
  fromAddr: string
  fromPort: number
}
interface MonitorSetup {
  visibleAgents: vue.ComputedRef<MonitorAgent[]>
  currentAgent: vue.Ref<string>
  agents: vue.Ref<MonitorAgent[]>
  switchAgent: (agent: MonitorAgent) => Promise<void>
  refreshMonitor: () => Promise<void> | undefined
  config: vue.Ref<{ Base: { Refresh: unknown } } | null>
  autoRefresh: vue.Ref<boolean>
  detailAutoRefresh: vue.Ref<boolean>
  pingTargets?: vue.Ref<Target[]>
  reverseTargets?: vue.Ref<Target[]>
  targetQuery: vue.Ref<string>
  targetMatchCount: vue.ComputedRef<number>
  visibleTargets: vue.ComputedRef<Target[]>
  currentPage: vue.WritableComputedRef<number>
  loadedTargets: vue.ComputedRef<number>
  failedTargets: vue.ComputedRef<number>
  isRefreshing: vue.Ref<boolean>
  lastUpdatedAt: vue.Ref<Date | null>
  loadAllCharts: () => Promise<void>
  loadConfig: (agent?: MonitorAgent, family?: string) => Promise<void>
  configLoading: vue.Ref<boolean>
  detailVisible: vue.Ref<boolean>
  detailTitle: vue.ComputedRef<string>
  detailLoading: vue.Ref<boolean>
  detailError: vue.Ref<boolean>
  detailData: vue.Ref<PingLogData | null>
  pingChartRef: vue.Ref<{ saveAsImage: () => void } | null>
  canSaveChartImage: vue.ComputedRef<boolean>
  saveChartImage: () => void
  currentTargetIp?: vue.Ref<string>
  currentTarget?: vue.Ref<Target | null>
  loadDetailData: () => Promise<void>
  showDetail: (target: Target) => Promise<void>
  startTime: vue.Ref<string>
  endTime: vue.Ref<string>
  relativeTimeRangeHours: vue.Ref<number | null>
  setTimeRange: (hours: number, shouldLoad?: boolean) => void
  useCustomTimeRange: () => void
  refreshChartsIfVisible: () => void
  refreshDetailIfVisible: () => Promise<void> | void
  getStatusText: (target: Target) => string
  getStatusClass: (target: Target) => string
}
const sample: PingLogData = {
  lastcheck: ['2026-09-06 12:00'],
  avgdelay: ['10'],
  maxdelay: ['10'],
  mindelay: ['10'],
  losspk: ['0']
}

const compiledPingApi = ts.transpileModule(readFileSync(new URL('../../src/api/ping.ts', import.meta.url), 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 }
}).outputText

for (const name of ['DashboardView', 'ReverseView']) {
  const source = readFileSync(new URL(`../../src/views/${name}.vue`, import.meta.url), 'utf8')
  const { descriptor } = parse(source)
  const compiled = ts.transpileModule(compileScript(descriptor, { id: name }).content, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 }
  }).outputText.replace(/import\.meta\.env/g, 'testEnv')

  function createView(t: test.TestContext, testEnv: Record<string, string> = {}, validateResponses = false) {
    const setInterval = t.mock.fn((_callback: () => void, _interval: number) => 1)
    const clearInterval = t.mock.fn((_id: number) => {})
    const showWarning = t.mock.fn((_message: string) => {})
    const locale = vue.ref('zh')
    let now = Date.parse('2026-09-20T12:00:00Z')
    class ClockDate extends Date {
      constructor(value?: number) { super(value ?? now) }
    }
    const getPing = t.mock.fn(async (..._args: unknown[]): Promise<PingLogData> => sample)
    const pingApi: Record<string, unknown> = validateResponses ? {} : { getPingData: getPing, getProxyPingData: getPing }
    if (validateResponses) {
      runInNewContext(compiledPingApi, {
        exports: pingApi, URL, URLSearchParams,
        require: (id: string) => {
          if (id === './index') return { default: { get: getPing }, proxyRequestConfig: () => ({}) }
          if (id === '@/locales') return { default: { global: { t: (key: string) => key } } }
          if (id === '@/utils/pingData') return { isPingLogData }
          throw new Error(`Unexpected Ping API dependency: ${id}`)
        }
      })
    }
    const fetchConfig = t.mock.fn(async (..._args: unknown[]) => ({ Addr: '127.0.0.1', Base: { Refresh: 1 }, Network: {} }))
    const document = { visibilityState: 'visible', addEventListener: t.mock.fn(), removeEventListener: t.mock.fn() }
    let unmount!: () => void
    const dependencies: Record<string, unknown> = {
      vue: { ...vue, onMounted: () => {}, onUnmounted: (callback: () => void) => { unmount = callback } },
      'vue-i18n': { useI18n: () => ({ t: (key: string) => key }) },
      'element-plus': { ElMessage: { error: () => {}, warning: showWarning } },
      '@element-plus/icons-vue': {},
      '@/plugins/elementPlusMonitorStyles': {},
      '@/components/common/MonitorChartSlot.vue': {},
      '@/components/common/MonitorRefreshControl.vue': {},
      '@/components/common/MonitorTargetToolbar.vue': {},
      '@/utils/configResponse': { orderedAddresses, orderedNodes },
      '@/composables/useMonitorAgents': { useMonitorAgents },
      '@/composables/useMonitorTargetList': { useMonitorTargetList },
      '@/components/charts/PingMiniChart.vue': {},
      '@/api': {
        isRequestCanceled: (error: unknown) =>
          error instanceof DOMException && error.name === 'AbortError'
      },
      '@/api/config': {
        fetchConfig, fetchProxyConfig: fetchConfig
      },
      '@/api/ping': pingApi,
      '@/utils/monitorCharts': { loadMonitorCharts },
      '@/utils/timeRange': { isValidTimeRange, normalizeTimeRangeHours },
      '@/utils/refreshInterval': { resolveRefreshInterval },
      '@/utils/preloadAsync': { preloadAsync },
      '@/utils/nodeEndpoint': { nodeEndpoint },
      '@/utils/format': {
        displayName: (value: string) => value === '本机' && locale.value === 'en' ? 'Local' : value,
        formatTime: () => '12:00',
        formatDateTime: (value: Date) => value.toISOString().slice(0, 16).replace('T', ' ')
      }
    }
    const exports: { default?: { setup: (props: object, context: object) => MonitorSetup } } = {}
    const storage = new Map<string, string>()
    runInNewContext(compiled, {
      sessionStorage: {
        getItem: (key: string) => storage.get(key),
        setItem: (key: string, value: string) => storage.set(key, value)
      },
      exports,
      testEnv,
      AbortController,
      setInterval,
      clearInterval,
      Date: ClockDate,
      document,
      console: { error: () => {} },
      require: (id: string) => {
        assert.ok(id in dependencies, `Unexpected dependency: ${id}`)
        return dependencies[id]
      }
    })
    const scope = vue.effectScope()
    t.after(() => scope.stop())
    const view = scope.run(() => exports.default!.setup({}, { expose: () => {} }))!
    // Most cases exercise a populated monitor after initial loading.
    view.configLoading.value = false
    view.startTime.value = '2026-09-06 06:00'
    view.endTime.value = '2026-09-06 12:00'
    const targets = (view.pingTargets || view.reverseTargets)!
    targets.value = Array.from({ length: 6 }, (_, index) => ({
      name: '本机',
      addr: `192.0.2.${index + 1}`,
      fromName: '本机',
      targetIp: `192.0.2.${index + 1}`,
      fromAddr: `192.0.2.${index + 1}`,
      fromPort: 8899,
      loading: false,
      error: false,
      chartData: null
    }))
    return { view, targets, getPing, fetchConfig, document, locale, showWarning, warning: showWarning, setInterval, clearInterval, unmount,
      advanceTime: (ms: number) => { now += ms } }
  }

  test(`${name}: details are available during the first chart batch without duplicating a refresh`, async (t) => {
    const { view, targets, fetchConfig, getPing } = createView(t)
    view.configLoading.value = true
    await view.refreshMonitor()
    assert.equal(fetchConfig.mock.callCount(), 0, 'initial loading must not be restarted')
    await view.loadConfig()
    let releaseConfig!: () => void
    let releasePing!: () => void
    const configGate = new Promise<void>((resolve) => { releaseConfig = resolve })
    const pingGate = new Promise<void>((resolve) => { releasePing = resolve })
    t.after(() => { releaseConfig(); releasePing() })
    fetchConfig.mock.mockImplementation(async () => {
      await configGate
      return { Addr: '10.0.0.2', Port: 9000, Base: { Refresh: 1 }, Network: {
        '10.0.0.2': { Name: 'local', Addr: '10.0.0.2', Smartping: true, Ping: ['192.0.2.2'] },
        '192.0.2.2': { Name: 'remote', Addr: '192.0.2.2', Smartping: true, Ping: ['10.0.0.2'] }
      } }
    })
    getPing.mock.mockImplementationOnce(async () => { await pingGate; return sample })
    const pending = view.loadConfig()
    try {
      await view.refreshMonitor()
      assert.equal(getPing.mock.callCount(), 0)
      releaseConfig()
      await setImmediate()
      assert.equal(getPing.mock.callCount(), 1)
      assert.equal(view.configLoading.value, false)
      assert.equal(view.isRefreshing.value, true)
      const args = getPing.mock.calls[0]!.arguments
      const signal = args.at(-1) as AbortSignal
      await view.refreshMonitor()
      assert.equal(getPing.mock.callCount(), 1)
      assert.equal(signal.aborted, false)
      if (name === 'ReverseView') assert.equal(args[0], 'http://192.0.2.2:9000')
      else assert.equal(args[0], '192.0.2.2')
      await view.showDetail(targets.value[0]!)
      assert.equal(view.detailVisible.value, true)
      assert.deepEqual(view.detailData.value, sample)
      assert.equal(getPing.mock.callCount(), 2)
      assert.equal(signal.aborted, false)
    } finally {
      releaseConfig()
      releasePing()
      await pending
    }
    await view.refreshMonitor()
    assert.equal(getPing.mock.callCount(), 3)
    assert.equal(view.configLoading.value, false)
  })

  test(`${name}: pagination limits rendered targets and search preserves complete refreshes`, async (t) => {
    const { view, targets, getPing, locale } = createView(t)
    const example = targets.value[0]!
    targets.value = Array.from({ length: 37 }, (_, i) => {
      const address = `192.0.2.${i + 1}`
      const node = i === 36 ? '本机' : `Probe ${i + 1}`
      return { ...example, addr: address, fromAddr: address, name: node, fromName: node }
    })
    assert.equal(view.targetMatchCount.value, 37)
    assert.equal(view.visibleTargets.value.length, 12)
    view.currentPage.value = 4
    assert.equal(view.visibleTargets.value[0], targets.value[36])
    assert.equal(view.visibleTargets.value.length, 1)

    view.targetQuery.value = '  PrObE '
    assert.equal(view.currentPage.value, 1)
    assert.equal(view.targetMatchCount.value, 36)
    view.currentPage.value = 2
    await view.loadAllCharts()
    assert.equal(getPing.mock.callCount(), 37)
    assert.equal(view.loadedTargets.value, 37)
    assert.equal(view.currentPage.value, 2)
    assert.equal(view.visibleTargets.value[0], targets.value[12])

    view.targetQuery.value = '192.0.2.37'
    assert.equal(view.currentPage.value, 1)
    assert.equal(view.visibleTargets.value[0], targets.value[36])
    view.targetQuery.value = 'local'
    assert.equal(view.targetMatchCount.value, 0)
    locale.value = 'en'
    assert.equal(view.targetMatchCount.value, 1)
    assert.equal(view.visibleTargets.value[0], targets.value[36])

    view.targetQuery.value = '本机'
    assert.equal(view.targetMatchCount.value, 1)
    view.targetQuery.value = 'probe'
    view.currentPage.value = 3
    targets.value = targets.value.slice(10)
    assert.equal(view.targetQuery.value, 'probe')
    assert.equal(view.currentPage.value, 1)
    assert.equal(view.visibleTargets.value[0], targets.value[0])
  })

  test(`${name}: chart dispatch prioritizes the live page and search without restarting requests`, async (t) => {
    const { view, targets, getPing } = createView(t)
    const addresses = Array.from({ length: 37 }, (_, i) => `192.0.2.${i + 1}`)
    const example = targets.value[0]!
    targets.value = addresses.map((addr) => ({ ...example, addr, fromAddr: addr, targetIp: addr }))
    const dispatched: string[] = []
    const releases = new Map<string, () => void>()
    let finishBatch!: () => void
    const batchGate = new Promise<void>((resolve) => { finishBatch = resolve })
    getPing.mock.mockImplementation(async (requestTarget) => {
      const endpoint = String(requestTarget)
      const address = name === 'ReverseView' ? new URL(endpoint).hostname : endpoint
      dispatched.push(address)
      const chartGate = new Promise<void>((resolve) => { releases.set(address, resolve) })
      await Promise.race([chartGate, batchGate])
      return sample
    })

    view.currentPage.value = 2
    const batch = view.loadAllCharts()
    const workers = name === 'ReverseView' ? 4 : 3
    const signal = getPing.mock.calls[0]!.arguments.at(-1) as AbortSignal
    try {
      assert.deepEqual(dispatched, addresses.slice(12, 12 + workers))
      view.currentPage.value = 3
      assert.equal(dispatched.length, workers)
      releases.get(addresses[12]!)!()
      await setImmediate()
      assert.equal(dispatched.length, workers + 1)
      assert.equal(dispatched.at(-1), addresses[24])

      view.targetQuery.value = addresses[36]!
      releases.get(addresses[24]!)!()
      await setImmediate()
      assert.equal(dispatched.length, workers + 2)
      assert.equal(dispatched.at(-1), addresses[36])

      view.targetQuery.value = 'no-match'
      releases.get(addresses[36]!)!()
      await setImmediate()
      assert.equal(dispatched.length, workers + 3)
      assert.equal(dispatched.at(-1), addresses[0])
      assert.equal(signal.aborted, false)
    } finally {
      finishBatch()
      await batch
    }

    assert.equal(dispatched.length, addresses.length)
    assert.deepEqual([...dispatched].sort(), [...addresses].sort())
    assert.equal(view.loadedTargets.value, addresses.length)
    assert.equal(view.isRefreshing.value, false)
  })

  test(`${name}: paired addresses follow node order then IPv4 first without rewriting Ping`, async t => {
    const { view, targets, fetchConfig } = createView(t)
    const a = '192.0.2.1', b = '192.0.2.2', c = '192.0.2.3'
    const a6 = '2001:db8::1', b6 = '2001:db8::2', c6 = '2001:db8::3'
    const original = [b6, c6, b, c]
    const entry = { Addr: a6, Port: 8899, Base: { Refresh: 1 }, Network: {
      [a6]: { Name: 'Router', Addr: a6, AlternateAddr: a, Smartping: true, Ping: [...original] },
      [b]: { Name: 'B', Addr: b, AlternateAddr: b6, Smartping: true, Order: 2, Ping: [a6, a] },
      [c6]: { Name: 'C', Addr: c6, AlternateAddr: c, Smartping: true, Order: 1, Ping: [a6, a] }
    } }
    fetchConfig.mock.mockImplementation(async () => entry)
    const addresses = () => Array.from(targets.value, row => name === 'DashboardView' ? row.addr : row.fromAddr)
    await view.loadConfig()
    assert.deepEqual(addresses(), [c, c6, b, b6])
    assert.deepEqual(entry.Network[a6].Ping, original)
    entry.Network[b].Order = entry.Network[c6].Order = 0
    await view.loadConfig()
    assert.deepEqual(addresses(), [b, b6, c, c6])
    await view.loadConfig(undefined, 'v4')
    assert.deepEqual(addresses(), [b, c])
    assert.deepEqual(entry.Network[a6].Ping, original)
  })

  test(`${name}: IPv6 charts and details use the paired endpoint and exact target`, async (t) => {
    const { view, targets, getPing, fetchConfig } = createView(t)
    const a = '192.0.2.1'
    const b = '192.0.2.2'
    const a6 = '2001:db8::1'
    const b6 = '2001:db8::2'
    const entry = { Addr: a, Port: 8899, Base: { Refresh: 1 }, Network: {
      [a]: { Name: 'A', Addr: a, AlternateAddr: a6, Smartping: true, Ping: [b, b6] },
      [b]: { Name: 'B', Addr: b, AlternateAddr: b6, Smartping: true, Ping: [a, a6] }
    } }
    fetchConfig.mock.mockImplementation(async () => entry)
    await view.loadConfig(undefined, 'v6')
    assert.equal(targets.value.length, 1)
    const remote = view.agents.value[1]!
    fetchConfig.mock.mockImplementationOnce(async () => ({ ...entry, Addr: b }))
    await view.switchAgent(remote)
    assert.equal(fetchConfig.mock.calls.at(-1)?.arguments[0], 'http://[2001:db8::2]:8899')
    assert.equal(targets.value.length, 1)
    const expected = name === 'DashboardView'
      ? ['http://[2001:db8::2]:8899', a6] : ['http://[2001:db8::1]:8899', b6]
    assert.deepEqual(Array.from(getPing.mock.calls.at(-1)!.arguments).slice(0, 2), expected)
    await view.showDetail(targets.value[0]!)
    assert.deepEqual(Array.from(getPing.mock.calls.at(-1)!.arguments).slice(0, 2), expected)
    await view.loadConfig(undefined, 'v4')
    assert.equal(targets.value.length, 1)
    assert.equal(getPing.mock.calls.at(-1)?.arguments[name === 'DashboardView' ? 0 : 1], name === 'DashboardView' ? b : a)
  })

  test(`${name}: a split IPv6 record cannot display the IPv4 server as the selected probe`, async t => {
    const { view, fetchConfig, showWarning } = createView(t)
    const home = '192.0.2.1'
    const remote = '192.0.2.2'
    const split = '2001:db8::2'
    const Network = Object.fromEntries([home, remote, split].map(Addr =>
      [Addr, { Addr, Name: Addr, Smartping: true, Ping: [] }]))
    const cfg = { Network, Addr: home, Port: 8899, Base: { Refresh: 1 } }
    fetchConfig.mock.mockImplementation(async () => cfg)
    await view.loadConfig()
    fetchConfig.mock.mockImplementationOnce(async () => ({ ...cfg, Addr: remote }))
    await view.switchAgent(view.agents.value.find(agent => agent.addr === split)!)
    assert.equal(view.currentAgent.value, home)
    assert.equal(showWarning.mock.calls.at(-1)?.arguments[0], 'common.splitIdentity')
  })

  test(`${name}: cloud sync keeps the entry server name only on its own row`, async (t) => {
    const { view, fetchConfig } = createView(t)
    const local = '127.0.0.1'
    const remote = '2001:db8::2'
    const entry = {
      Name: 'Router', Addr: local, Port: 8899, Base: { Refresh: 1 }, Mode: { Type: 'cloud' },
      Network: {
        [local]: { Name: 'Singapore', Addr: local, Smartping: false, Ping: [] },
        [remote]: { Name: 'Tokyo', Addr: remote, Smartping: true, Ping: [] }
      }
    }
    fetchConfig.mock.mockImplementation(async () => entry)
    await view.loadConfig()
    const rows = () => Array.from(view.agents.value, agent => [agent.name, agent.cloudLocal])
    assert.deepEqual(rows(), [['Router', true], ['Tokyo', false]])
    await view.switchAgent(view.agents.value[1]!)
    assert.equal(view.currentAgent.value, remote)
    entry.Network[local].Name = 'Updated'
    await view.switchAgent(view.agents.value[0]!)
    assert.equal(view.currentAgent.value, local)
    assert.deepEqual(rows(), [['Router', true], ['Tokyo', false]])
    assert.equal(entry.Network[local].Name, 'Updated')
    entry.Name = ' '
    await view.loadConfig()
    assert.deepEqual(rows()[0], ['Updated', true])
    entry.Name = 'Router'
    entry.Mode.Type = 'local'
    await view.loadConfig()
    assert.deepEqual(rows()[0], ['Updated', false])
  })

  if (name === 'ReverseView') {
    test('Reverse monitoring selects the first working probe after offline, empty and failed probes', async t => {
      const { view, targets, fetchConfig, getPing } = createView(t)
      const home = '127.0.0.1'
      const peers = ['10.0.0.1', '10.0.0.2', '10.0.0.3', '10.0.0.4', '10.0.0.5', '10.0.0.6']
      const source = '10.0.0.9'
      const node = (Addr: string, Ping: string[] = []) => ({ Name: Addr, Addr, Smartping: true, Ping })
      const entry = { Addr: home, Port: 8899, Base: { Refresh: 1 },
        Network: Object.fromEntries([home, ...peers].map(ip => [ip, node(ip)])) }
      fetchConfig.mock.mockImplementation(async url => {
        if (typeof url !== 'string') return entry
        const Addr = new URL(url).hostname
        if (Addr === peers[0]) throw new Error('offline')
        return { ...entry, Addr, Network: { [Addr]: node(Addr), [source]: node(source, Addr === peers[1] ? [] : [Addr]) } }
      })
      const empty = { ...sample, avgdelay: ['-'], mindelay: ['-'], maxdelay: ['-'], losspk: ['-'] }
      getPing.mock.mockImplementation(async (_, target) => {
        if (target === peers[2]) throw new Error('offline')
        if (target === peers[3]) return empty
        return { ...empty, losspk: ['100'] }
      })
      await view.loadConfig()
      assert.equal(fetchConfig.mock.callCount(), 6)
      assert.equal(getPing.mock.callCount(), 3)
      assert.equal(view.currentAgent.value, peers[4])
      assert.equal(targets.value[0]?.targetIp, peers[4])
      assert.equal(view.visibleAgents.value.length, peers.length)
      await view.loadConfig()
      assert.equal(fetchConfig.mock.callCount(), 8)
      assert.equal(fetchConfig.mock.calls.at(-1)?.arguments[0], 'http://10.0.0.5:8899')
      await view.switchAgent(view.visibleAgents.value[1]!)
      assert.equal(view.currentAgent.value, peers[1])
      assert.equal(targets.value.length, 0)
    })

    test('initial reverse selection reaches a fast sixth source while five are pending', async t => {
      const { view, fetchConfig, getPing } = createView(t)
      const local = '127.0.0.1'
      const peer = '10.0.0.1'
      const node = (Addr: string) => ({ Name: Addr, Addr, Ping: [peer], Smartping: true })
      const entry = { Addr: local, Port: 8899, Base: { Refresh: 1 }, Network: { [local]: node(local), [peer]: node(peer) } }
      const sources = Object.fromEntries(Array.from({ length: 6 }, (_, i) => {
        const ip = '10.0.0.' + (i + 2)
        return [ip, node(ip)]
      }))
      fetchConfig.mock.mockImplementation(async url => typeof url !== 'string' ? entry : {
        ...entry, Addr: peer, Network: { [peer]: node(peer), ...sources }
      })
      let release!: () => void
      const gate = new Promise<void>(resolve => { release = resolve })
      getPing.mock.mockImplementation(async url => {
        if (!String(url).includes('10.0.0.7')) await gate
        return sample
      })
      const pending = view.loadConfig()
      await setImmediate()
      try {
        assert.equal(view.configLoading.value, false)
        assert.equal(view.loadedTargets.value, 1)
      } finally {
        release()
        await pending
      }
    })

    test('Reverse monitoring reveals the first useful chart while a slower chart is pending', async t => {
      const { view, targets, fetchConfig, getPing } = createView(t)
      const local = '127.0.0.1'
      const peer = '10.0.0.1'
      const node = (Addr: string) => ({ Name: Addr, Addr, Ping: [peer], Smartping: true })
      const entry = { Addr: local, Port: 8899, Base: { Refresh: 1 },
        Network: { [local]: node(local), [peer]: node(peer) } }
      fetchConfig.mock.mockImplementation(async url => typeof url !== 'string' ? entry : {
        ...entry, Addr: peer, Network: { [peer]: node(peer), '10.0.0.2': node('10.0.0.2'), '10.0.0.3': node('10.0.0.3') }
      })
      let release!: () => void
      const gate = new Promise<void>(resolve => { release = resolve })
      getPing.mock.mockImplementation(async url => {
        if (String(url).includes('10.0.0.2')) await gate
        return sample
      })
      const pending = view.loadConfig()
      await setImmediate()
      try {
        assert.equal(view.configLoading.value, false)
        assert.equal(view.isRefreshing.value, true)
        assert.equal(view.loadedTargets.value, 1)
        assert.equal(targets.value[0]?.loading, true)
      } finally {
        release()
        await pending
      }
      assert.equal(view.loadedTargets.value, 2)
    })

    test('Manual selection supersedes pending automatic probe selection', async t => {
      const { view, fetchConfig } = createView(t)
      const home = '127.0.0.1'
      const a = '10.0.0.1'
      const b = '10.0.0.2'
      const entry = { Addr: home, Port: 8899, Base: { Refresh: 1 },
        Network: Object.fromEntries([home, a, b].map(Addr => [Addr, { Name: Addr, Addr, Ping: [], Smartping: true }])) }
      let finish!: () => void
      const gate = new Promise<void>(resolve => { finish = resolve })
      fetchConfig.mock.mockImplementation(async url => {
        if (typeof url !== 'string') return entry
        const Addr = new URL(url).hostname
        if (Addr === a) await gate
        return { ...entry, Addr }
      })
      const pending = view.loadConfig()
      await setImmediate()
      await view.switchAgent(view.visibleAgents.value[1]!)
      finish()
      await pending
      assert.equal(view.currentAgent.value, b)
      assert.equal(fetchConfig.mock.callCount(), 3)
    })

    test('Reverse monitoring skips loopback sources and destinations but keeps LAN and dual-stack peers', async t => {
      const { view, targets, getPing, fetchConfig } = createView(t)
      const local = '127.9.8.7'
      const alias = 'fd00::1'
      const loop = '0:0:0:0:0:0:0:1'
      const lan = '10.0.0.2'
      const node = (Addr: string, AlternateAddr?: string) =>
        ({ Name: Addr, Addr, AlternateAddr, Smartping: true, Ping: [local, alias] })
      fetchConfig.mock.mockImplementation(async () => ({
        Addr: local, Port: 8899, Base: { Refresh: 1 }, Network: {
          [local]: node(local, alias), [loop]: node(loop), [lan]: node(lan), '127.0.0.2': node('127.0.0.2')
        }
      }))
      await view.loadConfig()
      assert.deepEqual(Array.from(view.visibleAgents.value, a => a.addr), [local, lan])
      assert.equal(targets.value.length, 1)
      assert.deepEqual(Array.from(getPing.mock.calls[0]!.arguments).slice(0, 2), ['http://10.0.0.2:8899', alias])
      await view.loadConfig(undefined, 'v4')
      assert.equal(targets.value.length, 0)
      assert.deepEqual(Array.from(view.visibleAgents.value, a => a.addr), [lan])
    })
  }

  test(`${name}: remote loopback addresses never replace the entry server's probe list`, async (t) => {
    const { view, targets, getPing, fetchConfig } = createView(t)
    const local = '127.0.0.1'
    const remote = '2001:db8::2'
    const other = '192.0.2.3'
    const node = (Addr: string, Ping: string[]) => ({ Name: Addr, Addr, Ping, Smartping: true })
    const entry = { Addr: local, Port: 8899, Base: { Refresh: 1 }, Network: {
      [local]: node(local, []), [remote]: node(remote, []), [other]: node(other, [])
    } }
    fetchConfig.mock.mockImplementation(async () => entry)
    await view.loadConfig()
    const [home, ipv6, ipv4] = view.agents.value
    fetchConfig.mock.mockImplementationOnce(async () => ({
      ...entry, Network: { [local]: node(local, [other]), [other]: node(other, [local]) }
    }))
    await view.switchAgent(ipv6!)
    assert.equal(fetchConfig.mock.calls.at(-1)?.arguments[0], 'http://[2001:db8::2]:8899')
    assert.equal(view.currentAgent.value, remote)
    assert.equal(view.agents.value[1], ipv6)
    if (name === 'ReverseView') {
      assert.deepEqual(Array.from(view.visibleAgents.value, a => a.addr), [remote, other])
      assert.equal(targets.value.length, 0)
      await view.refreshMonitor()
      assert.equal(getPing.mock.callCount(), 0)
    } else {
      assert.equal(targets.value.length, 1)
      const expected = ['http://[2001:db8::2]:8899', other]
      await view.refreshMonitor()
      assert.equal(getPing.mock.callCount(), 2)
      assert.deepEqual(Array.from(getPing.mock.calls.at(-1)!.arguments).slice(0, 2), expected)
      await view.showDetail(targets.value[0]!)
      assert.equal(getPing.mock.callCount(), 3)
      assert.deepEqual(Array.from(getPing.mock.calls.at(-1)!.arguments).slice(0, 2), expected)
    }
    fetchConfig.mock.mockImplementationOnce(async () => { throw new Error('offline') })
    await view.switchAgent(ipv4!)
    assert.equal(view.currentAgent.value, remote)
    assert.equal(ipv4!.loading, false)
    await view.switchAgent(home!)
    assert.equal(fetchConfig.mock.calls.at(-1)?.arguments.length, 1)
    assert.equal(view.currentAgent.value, local)
  })

  test(`${name}: source callbacks reject loading, replaced and unmounted targets without closing detail`, async (t) => {
    const { view, fetchConfig, unmount } = createView(t)
    await view.loadConfig()
    view.agents.value = [{ name: 'remote', addr: '192.0.2.1', cloudLocal: false, loading: false }]
    const oldAgent = view.agents.value[0]!
    view.detailVisible.value = true
    view.configLoading.value = true
    const calls = fetchConfig.mock.callCount()
    await view.switchAgent(oldAgent)
    assert.equal(fetchConfig.mock.callCount(), calls)
    assert.equal(view.detailVisible.value, true)
    assert.equal(oldAgent.loading, false)
    view.configLoading.value = false
    view.agents.value = [{ ...oldAgent }]
    await view.switchAgent(oldAgent)
    assert.equal(fetchConfig.mock.callCount(), calls)
    assert.equal(view.detailVisible.value, true)
    const currentAgent = view.agents.value[0]!
    await view.switchAgent(currentAgent)
    assert.equal(fetchConfig.mock.callCount(), calls + 1)
    assert.equal(view.detailVisible.value, false)
    view.agents.value = [currentAgent]
    view.detailVisible.value = true
    unmount()
    await view.switchAgent(view.agents.value[0]!)
    await view.refreshMonitor()
    assert.equal(fetchConfig.mock.callCount(), calls + 1)
    assert.equal(view.detailVisible.value, true)
    assert.equal(currentAgent.loading, false)
  })

  test(`${name}: manual refresh retries an initial configuration failure`, async (t) => {
    const { view, fetchConfig } = createView(t)
    fetchConfig.mock.mockImplementationOnce(async () => { throw new Error('offline') })
    await view.loadConfig()
    assert.equal(view.config.value, null)
    assert.equal(view.configLoading.value, false)
    await view.refreshMonitor()
    assert.equal(fetchConfig.mock.callCount(), 2)
    assert.ok(view.config.value)
  })

  for (const fail of [false, true]) {
    test(`${name}: configuration reload cancels detail and rejects stale cards and late ${fail ? 'failure' : 'success'}`, async (t) => {
      const { view, targets, fetchConfig, getPing } = createView(t)
      const oldTarget = targets.value[0]!
      await view.showDetail(oldTarget)
      view.detailAutoRefresh.value = true
      let releaseDetail!: () => void
      let releaseConfig!: () => void
      const detailGate = new Promise<void>((resolve) => { releaseDetail = resolve })
      const configGate = new Promise<void>((resolve) => { releaseConfig = resolve })
      t.after(() => { releaseDetail(); releaseConfig() })
      getPing.mock.mockImplementationOnce(async () => {
        await detailGate
        if (fail) throw new Error('old detail failed')
        return { ...sample, avgdelay: ['99'] }
      })
      const oldRequest = view.loadDetailData()
      const oldSignal = getPing.mock.calls.at(-1)!.arguments.at(-1) as AbortSignal
      fetchConfig.mock.mockImplementation(async () => {
        await configGate
        return { Addr: '10.0.0.2', Port: 9000, Base: { Refresh: 1 }, Network: {
          '10.0.0.2': { Name: 'new local', Addr: '10.0.0.2', Smartping: true, Ping: ['192.0.2.2'] },
          '192.0.2.2': { Name: 'new remote', Addr: '192.0.2.2', Smartping: true, Ping: ['10.0.0.2'] }
        } }
      })
      const reload = view.loadConfig()
      try {
        assert.equal(oldSignal.aborted, true, 'cancel detail synchronously before accepting a new configuration')
        assert.equal(view.detailVisible.value, false)
        assert.equal(view.detailData.value, null)
        assert.equal(view.detailLoading.value, false)
        assert.equal(view.detailAutoRefresh.value, false)
        const calls = getPing.mock.callCount()
        await view.showDetail(oldTarget)
        await view.loadDetailData()
        await view.refreshDetailIfVisible()
        assert.equal(getPing.mock.callCount(), calls)
        assert.equal(view.detailVisible.value, false)
      } finally {
        releaseConfig()
        await reload
        releaseDetail()
        await oldRequest
      }
      assert.equal(view.detailData.value, null)
      assert.equal(view.detailError.value, false)
      const calls = getPing.mock.callCount()
      await view.showDetail(oldTarget)
      assert.equal(getPing.mock.callCount(), calls)
      assert.equal(view.detailVisible.value, false)
      await view.showDetail(targets.value[0]!)
      assert.equal(view.detailVisible.value, true)
      assert.deepEqual(view.detailData.value, sample)
      assert.equal(getPing.mock.callCount(), calls + 1)
      const args = getPing.mock.calls.at(-1)!.arguments
      assert.equal(args[0], name === 'ReverseView' ? 'http://192.0.2.2:9000' : '192.0.2.2')
    })
  }

  test(`${name}: detail export waits for its chart and refresh, retains failed-query data and rejects late callbacks`, async (t) => {
    const { view, targets, getPing, unmount } = createView(t)
    const saveAsImage = t.mock.fn()
    await view.showDetail(targets.value[0]!)
    assert.equal(view.canSaveChartImage.value, false, 'async chart component must be ready')
    view.saveChartImage()
    view.pingChartRef.value = { saveAsImage }
    assert.equal(view.canSaveChartImage.value, true)
    view.saveChartImage()
    assert.equal(saveAsImage.mock.callCount(), 1)
    let release!: () => void
    const gate = new Promise<void>((resolve) => { release = resolve })
    t.after(() => release())
    getPing.mock.mockImplementationOnce(async () => { await gate; throw new Error('offline') })
    const pending = view.loadDetailData()
    try {
      assert.equal(view.canSaveChartImage.value, false)
      view.saveChartImage()
      assert.equal(saveAsImage.mock.callCount(), 1, 'do not export a curve while its refresh is pending')
    } finally {
      release()
      await pending
    }
    assert.equal(view.detailError.value, true)
    assert.equal(view.canSaveChartImage.value, true, 'a retained curve remains exportable after failure')
    view.saveChartImage()
    assert.equal(saveAsImage.mock.callCount(), 2)
    view.configLoading.value = true
    assert.equal(view.canSaveChartImage.value, false)
    view.saveChartImage()
    view.configLoading.value = false
    view.detailVisible.value = false
    assert.equal(view.canSaveChartImage.value, false)
    view.saveChartImage()
    assert.equal(saveAsImage.mock.callCount(), 2, 'closed dialog must not export through an old component ref')
    await vue.nextTick()
    await view.showDetail(targets.value[0]!)
    view.pingChartRef.value = { saveAsImage }
    unmount()
    view.saveChartImage()
    assert.equal(saveAsImage.mock.callCount(), 2)
  })

  test(`${name}: detail export requires data for the dates shown in the picker`, async (t) => {
    const { view, targets, getPing, advanceTime } = createView(t)
    const saveAsImage = t.mock.fn()
    await view.showDetail(targets.value[0]!)
    view.pingChartRef.value = { saveAsImage }
    const loaded = view.detailData.value
    const end = view.endTime.value

    advanceTime(60_000)
    getPing.mock.mockImplementationOnce(async () => { throw new Error('offline') })
    await view.refreshDetailIfVisible()
    assert.notEqual(view.endTime.value, end)
    assert.equal(view.detailData.value, loaded)
    assert.equal(view.canSaveChartImage.value, false)

    await view.refreshDetailIfVisible()
    assert.equal(view.canSaveChartImage.value, true)

    view.useCustomTimeRange()
    view.endTime.value = ''
    await view.loadDetailData()
    assert.equal(view.detailData.value, loaded)
    assert.equal(view.canSaveChartImage.value, false)
    view.endTime.value = '2026-09-20 11:00'
    view.saveChartImage()
    assert.equal(saveAsImage.mock.callCount(), 0)

    await view.loadDetailData()
    assert.equal(view.canSaveChartImage.value, true)
    view.saveChartImage()
    assert.equal(saveAsImage.mock.callCount(), 1)
  })

  for (const state of ['closed', 'reloading', 'unmounted']) {
    test(`${name}: ${state} detail ignores late time-range callbacks without changing its draft`, async (t) => {
      const { view, targets, getPing, advanceTime, unmount } = createView(t)
      await view.showDetail(targets.value[0]!)
      const start = view.startTime.value
      const end = view.endTime.value
      const hours = view.relativeTimeRangeHours.value
      const data = view.detailData.value
      const calls = getPing.mock.callCount()
      if (state === 'closed') view.detailVisible.value = false
      if (state === 'reloading') view.configLoading.value = true
      if (state === 'unmounted') unmount()
      advanceTime(60_000)
      view.useCustomTimeRange()
      assert.equal(view.relativeTimeRangeHours.value, hours)
      view.setTimeRange(3)
      view.setTimeRange(12, false)
      await vue.nextTick()
      assert.equal(view.relativeTimeRangeHours.value, hours)
      assert.equal(view.startTime.value, start)
      assert.equal(view.endTime.value, end)
      assert.equal(view.detailData.value, data)
      assert.equal(getPing.mock.callCount(), calls)
      if (state !== 'unmounted') {
        view.configLoading.value = false
        await view.showDetail(targets.value[1]!)
        assert.equal(view.relativeTimeRangeHours.value, 6)
        assert.notEqual(view.endTime.value, end)
        view.setTimeRange(3, false)
        await view.loadDetailData()
        assert.equal(view.relativeTimeRangeHours.value, 3)
        assert.equal(Date.parse(view.endTime.value) - Date.parse(view.startTime.value), 3 * 3_600_000)
        view.useCustomTimeRange()
        assert.equal(view.relativeTimeRangeHours.value, null)
      }
    })
  }

  test(`${name}: list and detail refresh timers stay within the configured safe range`, async (t) => {
    const { view, setInterval, clearInterval } = createView(t)
    for (const [minutes, expected] of [
      [undefined, 60_000], [null, 60_000], [NaN, 60_000], [Infinity, 60_000],
      [-1, 60_000], [0, 60_000], [0.5, 60_000], ['5', 60_000],
      [1, 60_000], [5, 300_000], [1440, 86_400_000],
      [1441, 86_400_000], [Number.MAX_VALUE, 86_400_000]
    ] as const) {
      view.config.value = { Base: { Refresh: minutes } }
      view.autoRefresh.value = true
      view.detailAutoRefresh.value = true
      await vue.nextTick()
      const calls = setInterval.mock.calls.slice(-2)
      assert.equal(calls.length, 2)
      assert.deepEqual(calls.map((call) => call.arguments[1]), [expected, expected])
      view.autoRefresh.value = false
      view.detailAutoRefresh.value = false
      await vue.nextTick()
    }
    assert.equal(clearInterval.mock.callCount(), setInterval.mock.callCount())
  })

  test(`${name}: incomplete and reversed detail ranges preserve data without sending requests`, async (t) => {
    const { view, targets, getPing, showWarning } = createView(t)
    await view.showDetail(targets.value[0]!)
    const loaded = view.detailData.value
    view.useCustomTimeRange()
    for (const [start, end] of [
      ['', '2026-09-20 12:00'],
      ['2026-09-20 12:00', ''],
      ['2026-09-20 12:00', '2026-09-20 11:00']
    ]) {
      view.startTime.value = start!
      view.endTime.value = end!
      await view.loadDetailData()
      assert.equal(getPing.mock.callCount(), 1)
      assert.equal(view.detailData.value, loaded)
      assert.equal(view.detailLoading.value, false)
    }
    assert.equal(showWarning.mock.callCount(), 3)
    assert.ok(showWarning.mock.calls.every((call) => call.arguments[0] === 'common.invalidTimeRange'))
    view.startTime.value = '2026-09-20 11:00'
    view.endTime.value = '2026-09-20 12:00'
    await view.loadDetailData()
    assert.equal(getPing.mock.callCount(), 2)
  })

  test(`${name}: open detail title follows language changes without another request`, async (t) => {
    const { view, targets, locale, getPing } = createView(t)
    await view.showDetail(targets.value[0]!)
    assert.ok(view.detailTitle.value.includes('本机'))
    locale.value = 'en'
    assert.ok(view.detailTitle.value.includes('Local'))
    assert.ok(!view.detailTitle.value.includes('本机'))
    locale.value = 'zh'
    assert.ok(view.detailTitle.value.includes('本机'))
    assert.equal(getPing.mock.callCount(), 1)
  })

  test(`${name}: relative detail ranges advance on refresh and custom ranges stay fixed`, async (t) => {
    const { view, targets, getPing, document, advanceTime } = createView(t)
    await view.showDetail(targets.value[0]!)
    const initialEnd = Date.parse(view.endTime.value)
    advanceTime(60_000)
    document.visibilityState = 'hidden'
    view.refreshDetailIfVisible()
    assert.equal(getPing.mock.callCount(), 1)
    assert.equal(Date.parse(view.endTime.value), initialEnd)
    document.visibilityState = 'visible'
    await view.refreshDetailIfVisible()
    assert.equal(getPing.mock.callCount(), 2)
    assert.equal(Date.parse(view.endTime.value), initialEnd + 60_000)
    assert.equal(Date.parse(view.endTime.value) - Date.parse(view.startTime.value), 6 * 3_600_000)

    view.startTime.value = '2026-09-01 00:00'
    view.endTime.value = '2026-09-01 03:00'
    view.useCustomTimeRange()
    advanceTime(60_000)
    await view.refreshDetailIfVisible()
    assert.equal(getPing.mock.callCount(), 3)
    const args = getPing.mock.calls[2]!.arguments as unknown as unknown[]
    // Local requests start with the target IP; proxy requests also have the base URL.
    assert.deepEqual([...args.slice(-3, -1)], [view.startTime.value, view.endTime.value])
    assert.equal(view.endTime.value, '2026-09-01 03:00')

    view.setTimeRange(3, false)
    advanceTime(60_000)
    await view.loadDetailData()
    assert.equal(Date.parse(view.endTime.value), initialEnd + 180_000)
    assert.equal(Date.parse(view.endTime.value) - Date.parse(view.startTime.value), 3 * 3_600_000)
  })

  if (name === 'DashboardView') {
    test('DashboardView: detail queries use a valid configured time range or the six-hour default', async (t) => {
      const cases: Array<[string | undefined, number]> = [
        [undefined, 6], ['', 6], ['invalid', 6], ['Infinity', 6], ['-3', 6],
        ['0', 6], ['0.001', 6], ['745', 6], ['1e300', 6],
        ['0.5', 0.5], ['12', 12], ['744', 744]
      ]
      for (const [configured, expectedHours] of cases) {
        const env: Record<string, string> =
          configured === undefined ? {} : { VITE_DEFAULT_TIME_RANGE: configured }
        const { view, targets, getPing } = createView(t, env)
        await view.showDetail(targets.value[0]!)
        assert.equal(getPing.mock.callCount(), 1, `configuration: ${configured}`)
        const args = getPing.mock.calls[0]!.arguments as unknown as unknown[]
        const start = Date.parse(args[1] as string)
        const end = Date.parse(args[2] as string)
        assert.equal(end - start, expectedHours * 3_600_000, `configuration: ${configured}`)
        assert.deepEqual(view.detailData.value, sample)
      }
    })
  }

  test(`${name}: detail respects valid time ranges and falls back for invalid settings`, async (t) => {
    for (const [input, hours] of [
      ['12', 12], ['0.5', 0.5], ['744', 744], ['-1', 6], ['0', 6],
      ['Infinity', 6], ['NaN', 6], ['745', 6], ['0.001', 6], ['', 6]
    ] as const) {
      const { view, targets } = createView(t, { VITE_DEFAULT_TIME_RANGE: input })
      await view.showDetail(targets.value[0]!)
      const duration = Date.parse(view.endTime.value) - Date.parse(view.startTime.value)
      assert.equal(duration, hours * 60 * 60 * 1000, `configured hours: ${input}`)
    }
  })

  test(`${name}: invalid detail dates retain the chart and pause automatic requests`, async (t) => {
    const { view, targets, getPing, warning } = createView(t)
    await view.showDetail(targets.value[0]!)
    view.useCustomTimeRange()
    const chart = view.detailData.value
    const calls = getPing.mock.callCount()
    for (const [start, end] of [
      ['', '2026-09-06 12:00'], ['2026-09-06 12:00', ''],
      ['2026-09-07 12:00', '2026-09-06 12:00'],
      ['2026-08-01 12:00', '2026-09-06 12:00'],
      ['2026-02-30 12:00', '2026-03-01 12:00']
    ]) {
      view.startTime.value = start!
      view.endTime.value = end!
      await view.loadDetailData()
      const notices = warning.mock.callCount()
      view.refreshDetailIfVisible()
      assert.equal(warning.mock.callCount(), notices)
      assert.equal(getPing.mock.callCount(), calls)
      assert.equal(view.detailData.value, chart)
      assert.equal(view.detailLoading.value, false)
    }
    view.startTime.value = '2026-08-06 12:00'
    view.endTime.value = '2026-09-06 12:00'
    await view.loadDetailData()
    assert.equal(getPing.mock.callCount(), calls + 1)
  })

  test(`${name}: queued targets are loading rather than failed`, async (t) => {
    const { view, targets, getPing } = createView(t)
    let finish!: () => void
    const gate = new Promise<void>((resolve) => {
      finish = resolve
    })
    getPing.mock.mockImplementation(async () => {
      await gate
      return sample
    })
    const request = view.loadAllCharts()
    assert.ok(getPing.mock.callCount() < targets.value.length)
    assert.ok(targets.value.every((target) => target.loading))
    assert.equal(view.failedTargets.value, 0)
    assert.equal(view.loadedTargets.value, 0)
    finish()
    await request
    assert.equal(view.loadedTargets.value, 6)
    assert.ok(targets.value.every((target) => !target.loading))
  })

  test(`${name}: automatic refresh skips hidden pages and overlapping requests`, async (t) => {
    const { view, getPing, document } = createView(t)
    view.configLoading.value = false
    document.visibilityState = 'hidden'
    view.refreshChartsIfVisible()
    assert.equal(getPing.mock.callCount(), 0)
    document.visibilityState = 'visible'
    view.configLoading.value = true
    view.refreshChartsIfVisible()
    assert.equal(getPing.mock.callCount(), 0)
    view.configLoading.value = false
    let finish!: () => void
    const gate = new Promise<void>((resolve) => { finish = resolve })
    getPing.mock.mockImplementation(async () => { await gate; return sample })
    const pending = view.loadAllCharts()
    const calls = getPing.mock.callCount()
    assert.ok(calls > 0)
    view.refreshChartsIfVisible()
    assert.equal(getPing.mock.callCount(), calls)
    finish()
    await pending
  })

  test(`${name}: failed refresh retains curves and reports failed targets until recovery`, async (t) => {
    const { view, targets, getPing } = createView(t)
    await view.loadAllCharts()
    const loaded = targets.value.map((target) => target.chartData)
    const updatedAt = view.lastUpdatedAt.value
    getPing.mock.mockImplementation(async () => { throw new Error('offline') })
    await view.loadAllCharts()
    targets.value.forEach((target, index) => {
      assert.equal(target.chartData, loaded[index])
      assert.equal(target.error, true)
      assert.equal(view.getStatusClass(target), 'status-chip--warning')
      assert.equal(view.getStatusText(target), 'common.refreshFailed')
    })
    assert.equal(view.loadedTargets.value, 0)
    assert.equal(view.failedTargets.value, 6)
    assert.equal(view.lastUpdatedAt.value, updatedAt)
    const recovered = { ...sample, avgdelay: ['20'] }
    getPing.mock.mockImplementation(async () => recovered)
    await view.loadAllCharts()
    assert.equal(view.loadedTargets.value, 6)
    assert.equal(view.failedTargets.value, 0)
    assert.ok(targets.value.every((target) => !target.error && target.chartData?.avgdelay[0] === '20'))
  })

  test(`${name}: failed rolling detail refresh retains the chart and recovers on success`, async (t) => {
    const { view, targets, getPing, advanceTime } = createView(t)
    await view.showDetail(targets.value[0]!)
    const loaded = view.detailData.value
    const previousEnd = view.endTime.value
    advanceTime(60_000)
    getPing.mock.mockImplementation(async () => { throw new Error('offline') })
    await view.loadDetailData()
    assert.equal(view.detailData.value, loaded)
    assert.equal(view.detailError.value, true)
    assert.equal(view.detailLoading.value, false)
    assert.notEqual(view.endTime.value, previousEnd)
    const recovered = { ...sample, avgdelay: ['20'] }
    getPing.mock.mockImplementation(async () => recovered)
    await view.loadDetailData()
    assert.deepEqual(view.detailData.value, recovered)
    assert.equal(view.detailError.value, false)
  })

  test(`${name}: invalid wire timeline retains charts and timestamps while valid sources recover`, async (t) => {
    const { view, targets, getPing, advanceTime } = createView(t, {}, true)
    const invalid = { ...sample, lastcheck: ['2026-02-30 12:00'] }
    getPing.mock.mockImplementation(async () => invalid)
    await view.loadAllCharts()
    assert.equal(view.loadedTargets.value, 0)
    assert.equal(view.failedTargets.value, 6)
    assert.equal(view.lastUpdatedAt.value, null)
    assert.ok(targets.value.every((target) => target.chartData === null && target.error))

    getPing.mock.mockImplementation(async () => sample)
    await view.loadAllCharts()
    const loaded = targets.value.map((target) => target.chartData)
    const updatedAt = view.lastUpdatedAt.value
    advanceTime(60_000)
    getPing.mock.mockImplementation(async () => invalid)
    await view.loadAllCharts()
    assert.equal(view.lastUpdatedAt.value, updatedAt)
    targets.value.forEach((target, index) => {
      assert.equal(target.chartData, loaded[index])
      assert.equal(target.error, true)
    })

    const recovered = { ...sample, avgdelay: ['20'] }
    let source = 0
    getPing.mock.mockImplementation(async () => source++ === 0 ? invalid : recovered)
    await view.loadAllCharts()
    assert.equal(view.loadedTargets.value, 5)
    assert.equal(view.failedTargets.value, 1)
    assert.equal(targets.value[0]!.chartData, loaded[0])
    assert.equal(targets.value[0]!.error, true)
    assert.ok(targets.value.slice(1).every((target) => !target.error && target.chartData?.avgdelay[0] === '20'))
    assert.notEqual(view.lastUpdatedAt.value, updatedAt)

    getPing.mock.mockImplementation(async () => sample)
    await view.showDetail(targets.value[0]!)
    const detail = view.detailData.value
    getPing.mock.mockImplementation(async () => invalid)
    await view.loadDetailData()
    assert.equal(view.detailData.value, detail)
    assert.equal(view.detailError.value, true)
    assert.equal(view.detailLoading.value, false)

    const empty: PingLogData = { lastcheck: [], maxdelay: [], mindelay: [], avgdelay: [], losspk: [] }
    getPing.mock.mockImplementation(async () => empty)
    await view.loadDetailData()
    assert.deepEqual(view.detailData.value, empty)
    assert.equal(view.detailError.value, false)
    await view.loadAllCharts()
    assert.equal(view.failedTargets.value, 0)
    assert.ok(targets.value.every((target) => target.chartData?.lastcheck.length === 0))
  })

  test(`${name}: fixed detail query retains its own data on failure and clears it for a different range`, async (t) => {
    const { view, targets, getPing } = createView(t)
    await view.showDetail(targets.value[0]!)
    view.useCustomTimeRange()
    view.startTime.value = '2026-09-06 06:00'
    view.endTime.value = '2026-09-06 12:00'
    await view.loadDetailData()
    const loaded = view.detailData.value
    getPing.mock.mockImplementation(async () => { throw new Error('offline') })
    await view.loadDetailData()
    assert.equal(view.detailData.value, loaded)
    assert.equal(view.detailError.value, true)
    view.startTime.value = '2026-09-06 07:00'
    const pending = view.loadDetailData()
    assert.equal(view.detailData.value, null, 'old data must be cleared before requesting a different range')
    await pending
    assert.equal(view.detailData.value, null)
    assert.equal(view.detailError.value, true)
  })

  test(`${name}: closing detail cancels its request and ignores its late response`, async (t) => {
    const { view, targets, getPing } = createView(t)
    if (view.currentTargetIp) view.currentTargetIp.value = targets.value[0]!.targetIp
    if (view.currentTarget) view.currentTarget.value = targets.value[0]!
    view.detailVisible.value = true
    await vue.nextTick()
    let finish!: () => void
    const gate = new Promise<void>((resolve) => { finish = resolve })
    getPing.mock.mockImplementation(async () => { await gate; return sample })
    const pending = view.loadDetailData()
    assert.equal(view.detailLoading.value, true)
    // Both local and proxy APIs receive the cancellation signal as their final argument.
    const args = getPing.mock.calls[0]!.arguments as unknown as unknown[]
    const signal = args[args.length - 1] as AbortSignal
    view.detailVisible.value = false
    await vue.nextTick()
    assert.equal(signal.aborted, true)
    assert.equal(view.detailLoading.value, false)
    finish()
    await pending
    assert.equal(view.detailData.value, null)
  })

  test(`${name}: late detail queries after closing do not send requests and reopening still works`, async (t) => {
    const { view, targets, getPing, setInterval } = createView(t)
    await view.showDetail(targets.value[0]!)
    const loaded = view.detailData.value
    view.detailAutoRefresh.value = true
    await vue.nextTick()
    const refresh = setInterval.mock.calls.at(-1)!.arguments[0]
    view.detailVisible.value = false
    // A dialog may still emit a query while its closing transition is running.
    await view.loadDetailData()
    assert.equal(getPing.mock.callCount(), 1)
    await vue.nextTick()
    refresh()
    view.setTimeRange(3)
    await view.loadDetailData()
    assert.equal(getPing.mock.callCount(), 1)
    assert.equal(view.detailData.value, loaded)
    assert.equal(view.detailLoading.value, false)
    await view.showDetail(targets.value[1]!)
    assert.equal(getPing.mock.callCount(), 2)
    assert.equal(view.detailVisible.value, true)
    assert.deepEqual(view.detailData.value, sample)
  })

  test(`${name}: unmount cancels active requests and prevents late callbacks from starting new work`, async (t) => {
    const { view, targets, getPing, fetchConfig, setInterval, clearInterval, unmount } = createView(t)
    await view.showDetail(targets.value[0]!)
    const loaded = view.detailData.value
    let finish!: () => void
    const gate = new Promise<void>((resolve) => { finish = resolve })
    getPing.mock.mockImplementation(async () => { await gate; return { ...sample, avgdelay: ['99'] } })
    const listRequest = view.loadAllCharts()
    const detailRequest = view.loadDetailData()
    const lateRequests: Promise<void>[] = []
    t.after(async () => {
      finish()
      await Promise.allSettled([listRequest, detailRequest, ...lateRequests])
    })
    const calls = getPing.mock.callCount()
    const signals = getPing.mock.calls.slice(1).map((call) =>
      (call.arguments as unknown as unknown[]).at(-1) as AbortSignal)
    view.configLoading.value = false
    view.autoRefresh.value = true
    view.detailAutoRefresh.value = true
    await vue.nextTick()
    const timers = setInterval.mock.calls.map((call) => call.arguments[0])
    assert.equal(timers.length, 2)
    unmount()
    assert.ok(signals.every((signal) => signal.aborted))
    assert.equal(clearInterval.mock.callCount(), 2)
    // Exercise callbacks already dispatched before the timers/listeners were cleared.
    timers.forEach((refresh) => refresh())
    view.refreshChartsIfVisible()
    await view.refreshDetailIfVisible()
    lateRequests.push(view.loadConfig(), view.loadAllCharts(), view.loadDetailData(), view.showDetail(targets.value[1]!))
    assert.equal(fetchConfig.mock.callCount(), 0)
    assert.equal(getPing.mock.callCount(), calls)
    assert.equal(view.detailData.value, loaded)
    finish()
    await Promise.all([listRequest, detailRequest])
    assert.equal(getPing.mock.callCount(), calls, 'unmount must also stop queued list requests')
    assert.equal(view.detailData.value, loaded, 'late detail responses must not replace the last chart')
    assert.ok(targets.value.every((target) => target.chartData === null))
  })

  test(`${name}: a changed relative range or target cannot retain the previous query's chart`, async (t) => {
    const { view, targets, getPing } = createView(t)
    await view.showDetail(targets.value[0]!)
    getPing.mock.mockImplementation(async () => { throw new Error('offline') })
    view.setTimeRange(3, false)
    const pending = view.loadDetailData()
    assert.equal(view.detailData.value, null)
    await pending
    assert.equal(view.detailError.value, true)
    getPing.mock.mockImplementation(async () => sample)
    await view.loadDetailData()
    assert.deepEqual(view.detailData.value, sample)
    getPing.mock.mockImplementation(async () => { throw new Error('offline') })
    await view.showDetail(targets.value[1]!)
    assert.equal(view.detailData.value, null)
    assert.equal(view.detailError.value, true)
  })

  test(`${name}: superseded detail failure cannot mark the newest chart as stale`, async (t) => {
    const { view, targets, getPing } = createView(t)
    await view.showDetail(targets.value[0]!)
    let rejectOld!: (error: Error) => void
    getPing.mock.mockImplementation(() => new Promise<PingLogData>((_resolve, reject) => { rejectOld = reject }))
    const pending = view.loadDetailData()
    const args = getPing.mock.calls.at(-1)!.arguments as unknown as unknown[]
    const signal = args.at(-1) as AbortSignal
    const newest = { ...sample, avgdelay: ['25'] }
    getPing.mock.mockImplementation(async () => newest)
    await view.loadDetailData()
    assert.equal(signal.aborted, true)
    rejectOld(new Error('offline'))
    await pending
    assert.deepEqual(view.detailData.value, newest)
    assert.equal(view.detailError.value, false)
    assert.equal(view.detailLoading.value, false)
  })

  test(`${name}: empty and failed requests do not claim successful updates`, async (t) => {
    const { view, targets, getPing } = createView(t)
    getPing.mock.mockImplementation(async () => {
      throw new Error('offline')
    })
    await view.loadAllCharts()
    assert.equal(view.lastUpdatedAt.value, null)
    assert.equal(view.failedTargets.value, 6)
    assert.ok(targets.value.every((target) => target.error && !target.chartData))
    assert.ok(targets.value.every((target) => view.getStatusText(target) === 'common.loadFailed'))
    getPing.mock.mockImplementation(async () => sample)
    await view.loadAllCharts()
    const updatedAt = view.lastUpdatedAt.value
    assert.ok(updatedAt)
    getPing.mock.mockImplementation(async () => {
      throw new Error('offline')
    })
    await view.loadAllCharts()
    assert.equal(view.lastUpdatedAt.value, updatedAt)
    targets.value = []
    await view.loadAllCharts()
    assert.equal(view.lastUpdatedAt.value, updatedAt)
    await view.loadConfig()
    assert.equal(view.lastUpdatedAt.value, null)
  })

  test(`${name}: superseded responses cannot replace the current refresh`, async (t) => {
    const { view, targets, getPing } = createView(t)
    let finishOld!: () => void
    const gate = new Promise<void>((resolve) => {
      finishOld = resolve
    })
    getPing.mock.mockImplementation(async () => {
      await gate
      return sample
    })
    const oldRequest = view.loadAllCharts()
    const oldCalls = getPing.mock.callCount()
    getPing.mock.mockImplementation(async () => {
      throw new Error('offline')
    })
    await view.loadAllCharts()
    finishOld()
    await oldRequest
    assert.equal(view.lastUpdatedAt.value, null)
    assert.ok(targets.value.every((target) => !target.loading && !target.chartData))
    assert.equal(getPing.mock.callCount(), oldCalls + 6)
    assert.equal(view.isRefreshing.value, false)
  })
}

test('switching page size keeps the first visible node in view and search resets the page', () => {
  const targets = vue.ref(Array.from({ length: 100 }, (_, i) => String(i)))
  const identity = (value: string) => value
  const list = useMonitorTargetList(targets, identity, identity, identity)
  list.currentPage.value = 4
  assert.equal(list.visibleTargets.value[0], '36')
  list.pageSize.value = 24
  assert.equal(list.currentPage.value, 2)
  assert.ok(list.visibleTargets.value.includes('36'))
  list.pageSize.value = 96
  assert.equal(list.visibleTargets.value.length, 96)
  list.currentPage.value = 2
  list.targetQuery.value = '8'
  assert.equal(list.currentPage.value, 1)
  assert.equal(list.visibleTargets.value.length, 19)
})

test('all targets includes entries beyond 999 and follows search and page changes', () => {
  const targets = vue.ref(Array.from({ length: 1024 }, (_, i) => String(i)))
  const identity = (value: string) => value
  const list = useMonitorTargetList(targets, identity, identity, identity)
  list.pageSize.value = 16
  list.currentPage.value = 3
  assert.equal(list.visibleTargets.value[0], '32')
  list.pageSize.value = -1
  assert.equal(list.currentPage.value, 1)
  assert.equal(list.visibleTargets.value.length, 1024)
  list.targetQuery.value = '1023'
  assert.deepEqual(list.visibleTargets.value, ['1023'])
  list.targetQuery.value = ''
  list.pageSize.value = 16
  assert.equal(list.visibleTargets.value.length, 16)
  assert.equal(list.currentPage.value, 1)
})

test('auto pagination fits complete rows with gaps and keeps one row on short screens', () => {
  assert.equal(fitMonitorPage(4, 1070, 198.5, 16), 20)
  assert.equal(fitMonitorPage(4, 1070, 168.5, 8), 24)
  assert.equal(fitMonitorPage(5, 1070, 168.5, 8), 30)
  assert.equal(fitMonitorPage(1, 345, 168.5, 8), 2)
  assert.equal(fitMonitorPage(1, 344, 168.5, 8), 1)
  assert.equal(fitMonitorPage(1, -15, 168.5, 8), 1)
})

test('manual sizes and auto mode preserve pagination and filtered matches', () => {
  const targets = vue.ref(Array.from({ length: 110 }, (_, i) => String(i)))
  const identity = (value: string) => value
  const list = useMonitorTargetList(targets, identity, identity, identity)
  for (const size of [10, 20, 30, 40, 50]) {
    assert.ok(monitorSizes.includes(size))
    list.pageSize.value = size
    assert.equal(list.visibleTargets.value.length, size)
  }
  list.currentPage.value = 2
  list.pageSize.value = autoSize
  assert.ok(list.effectiveSize.value > 0)
  assert.ok(list.visibleTargets.value.includes('50'))
  list.targetQuery.value = '109'
  assert.equal(list.currentPage.value, 1)
  assert.deepEqual(list.visibleTargets.value, ['109'])
})

test('monitor pagination defaults to Auto and preserves saved manual sizes including 12', () => {
  const previous = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')
  const identity = (value: string) => value
  let stored: string | null = null
  const storage = {
    getItem: (key: string) => key === 'smartping.monitor.pageSize' ? stored : null,
    setItem: (_key: string, value: string) => { stored = value }
  }
  Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: storage })
  const open = () => useMonitorTargetList(vue.ref(['a']), identity, identity, identity)
  try {
    const list = open()
    assert.equal(list.pageSize.value, autoSize)
    for (const size of [12, 24, -1, autoSize]) {
      list.pageSize.value = size
      assert.equal(open().pageSize.value, size)
    }
    stored = 'bad'
    assert.equal(open().pageSize.value, autoSize)
  } finally {
    if (previous) Object.defineProperty(globalThis, 'localStorage', previous)
    else Reflect.deleteProperty(globalThis, 'localStorage')
  }
})
