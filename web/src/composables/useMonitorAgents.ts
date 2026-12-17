import { computed, ref } from 'vue'
import type { Config, NetworkMember } from '../types/index.js'
import { isValidNodeIP, nodeIPKey } from '../utils/configValidation.js'
import { nodeEndpoint } from '../utils/nodeEndpoint.js'

export interface MonitorAgent {
  alternate?: string
  addr: string
  name: string
  cloudLocal: boolean
  loading: boolean
}

export function createMonitorAgent(cfg: Config, node: NetworkMember): MonitorAgent {
  const cloudLocal = cfg.Mode?.Type === 'cloud' && node.Addr === cfg.Addr
  return {
    name: cloudLocal && cfg.Name?.trim() ? cfg.Name : node.Name,
    addr: node.Addr,
    alternate: node.AlternateAddr,
    cloudLocal,
    loading: false
  }
}

export function ipFamily(ip: string) {
  return ip.includes(':') ? 'v6' : 'v4'
}

function isLoopback(ip: string) {
  return ip.startsWith('127.') || (ip.includes(':') && isValidNodeIP(ip) && nodeIPKey(ip) === '[::1]')
}

export function addressFor(addr: string, alternate: string | undefined, family: string) {
  if (!family) return addr
  return [addr, alternate].find(ip => ip && ipFamily(ip) === family &&
    !isLoopback(ip))
}

function reverseAddress(addr: string, alternate: string | undefined, family: string) {
  return [addr, alternate].find(ip => ip && !isLoopback(ip) && (!family || ipFamily(ip) === family))
}

export function useMonitorAgents(reverse = false) {
  const resolveAddress = reverse ? reverseAddress : addressFor
  const agents = ref<MonitorAgent[]>([])
  const currentAgent = ref('')
  let localAddress = ''
  let localPort = 0

  const family = ref('')
  const activeAddress = (agent: MonitorAgent) => resolveAddress(agent.addr, agent.alternate, family.value)
  const visibleAgents = computed(() => agents.value.filter(agent =>
    (!reverse && agent.addr === localAddress) || activeAddress(agent)))
  function selectedFor(next: string) {
    return agents.value.find(agent => agent.addr === currentAgent.value &&
      resolveAddress(agent.addr, agent.alternate, next))
  }

  function proxyFor(agent?: MonitorAgent, next = family.value) {
    return agent && agent.addr !== localAddress
      ? `http://${nodeEndpoint(resolveAddress(agent.addr, agent.alternate, next) || agent.addr, localPort)}`
      : ''
  }

  // A legacy split pair may route both IPs to the same server. Its
  // configured local record is authoritative for the tasks actually run.
  function splitIdentity(cfg: Config, agent: MonitorAgent, next: string) {
    const ip = resolveAddress(agent.addr, agent.alternate, next)
    return ip && !isLoopback(cfg.Addr) && ipFamily(ip) !== ipFamily(cfg.Addr) &&
      cfg.Network[ip]?.Smartping && cfg.Network[cfg.Addr]?.AlternateAddr !== ip
  }

  // Only the entry server knows which endpoints its proxy can reach. A remote
  // config may describe itself as 127.0.0.1 and have a different node list.
  function acceptConfig(cfg: Config, agent?: MonitorAgent) {
    if (!agent || agent.addr === localAddress) {
      localAddress = cfg.Addr
      localPort = cfg.Port
      agents.value = Object.values(cfg.Network)
        .filter(node => node.Smartping || node.Addr === localAddress)
        .map(node => createMonitorAgent(cfg, node))
      currentAgent.value = localAddress
    } else {
      currentAgent.value = agent.addr
    }
    if (agent) agent.loading = false
  }

  return { agents, currentAgent, proxyFor, acceptConfig, family, visibleAgents,
    activeAddress, selectedFor, splitIdentity, ipFamily, addressFor: resolveAddress }
}
