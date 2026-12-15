import { ref } from 'vue'
import type { Config, NetworkMember } from '../types/index.js'
import { nodeEndpoint } from '../utils/nodeEndpoint.js'

export interface MonitorAgent {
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
    cloudLocal,
    loading: false
  }
}

export function useMonitorAgents() {
  const agents = ref<MonitorAgent[]>([])
  const currentAgent = ref('')
  let localAddress = ''
  let localPort = 0

  function proxyFor(agent?: MonitorAgent) {
    return agent && agent.addr !== localAddress
      ? `http://${nodeEndpoint(agent.addr, localPort)}`
      : ''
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

  return { agents, currentAgent, proxyFor, acceptConfig }
}
