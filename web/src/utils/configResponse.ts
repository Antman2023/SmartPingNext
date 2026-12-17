import type { Config } from '../types/index.js'

// Display order is independent of the address used as the node identity.
export function orderedAddresses(primary: string, alternate?: string) {
  if (!alternate) return [primary]
  return primary.includes(':') ? [alternate, primary] : [primary, alternate]
}

export function orderedNodes(network: Config['Network']) {
  return Object.entries(network).sort(([, a], [, b]) =>
    (a.Order || Number.MAX_SAFE_INTEGER) - (b.Order || Number.MAX_SAFE_INTEGER)
  )
}

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)
const isString = (value: unknown): value is string => typeof value === 'string'
const isNumber = (value: unknown): value is number =>
  typeof value === 'number' && Number.isFinite(value)
const isStringMap = (value: unknown): value is Record<string, string> =>
  isRecord(value) && Object.values(value).every(isString)
const stringList = (value: unknown): string[] | null =>
  value == null ? [] : Array.isArray(value) && value.every(isString) ? value : null

// Validate structure before publishing remote data into shared stores or views.
// Nil Go slices/maps represent empty collections, not malformed responses.
export const normalizeConfigResponse = (value: unknown): Config | null => {
  if (!isRecord(value) ||
    !['Ver', 'Name', 'Addr', 'Authiplist'].every((key) => isString(value[key])) ||
    !isNumber(value.Port) || !isNumber(value.Toollimit) ||
    !isRecord(value.Base) || !Object.values(value.Base).every(isNumber) ||
    !['Timeout', 'Refresh', 'Archive'].every((key) => isNumber((value.Base as Record<string, unknown>)[key])) ||
    !isStringMap(value.Topology) ||
    !['Tline', 'Tsymbolsize'].every((key) => isString((value.Topology as Record<string, unknown>)[key])) ||
    (value.Mode != null && !isStringMap(value.Mode)) ||
    !isRecord(value.Network) || (value.Chinamap != null && !isRecord(value.Chinamap))) {
    return null
  }

  if (value.ProbeTemplates !== undefined && (!Array.isArray(value.ProbeTemplates) ||
    !value.ProbeTemplates.every(item => isRecord(item) && isString(item.Name) &&
      Array.isArray(item.Ping) && item.Ping.every(isString)))) return null

  const network: Config['Network'] = Object.create(null)
  for (const [key, member] of Object.entries(value.Network)) {
    if (!isRecord(member) || !isString(member.Name) || !isString(member.Addr) ||
      (member.AlternateAddr !== undefined && !isString(member.AlternateAddr)) || typeof member.Smartping !== 'boolean') return null
    if (member.Order !== undefined && (!isNumber(member.Order) || !Number.isInteger(member.Order) ||
      member.Order < 0 || member.Order > 1024)) return null
    const ping = stringList(member.Ping)
    const topology = member.Topology ?? []
    if (!ping || !Array.isArray(topology) || !topology.every((rule) =>
      isStringMap(rule) && ['Name', 'Addr', 'Thdchecksec', 'Thdoccnum', 'Thdavgdelay', 'Thdloss']
        .every((field) => isString(rule[field])))) return null
    network[key] = { ...member, Name: member.Name, Addr: member.Addr,
      Smartping: member.Smartping, Ping: ping, Topology: topology }
  }

  const chinamap: Config['Chinamap'] = Object.create(null)
  for (const [province, providers] of Object.entries(value.Chinamap ?? {})) {
    if (providers != null && !isRecord(providers)) return null
    for (const [line, ips] of Object.entries(providers ?? {})) {
      if (line.startsWith('line:') && (!Array.isArray(ips) || !ips.every(isString))) return null
    }
    const ctcc = stringList(providers?.ctcc)
    const cucc = stringList(providers?.cucc)
    const cmcc = stringList(providers?.cmcc)
    if (!ctcc || !cucc || !cmcc) return null
    chinamap[province] = { ...providers, ctcc, cucc, cmcc }
  }

  const ordered = Object.assign(Object.create(null), Object.fromEntries(orderedNodes(network)))
  return { ...value, Mode: value.Mode ?? {},
    Topology: { Tsound: '', ...value.Topology }, Network: ordered, Chinamap: chinamap } as Config
}
