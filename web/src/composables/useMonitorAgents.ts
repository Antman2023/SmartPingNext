import { ref } from 'vue'
import type { Config } from '../types/index.js'
import { nodeEndpoint } from '../utils/nodeEndpoint.js'

export interface MonitorAgent {
  addr: string
  name: string
  loading: boolean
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
        .map(node => ({ name: node.Name, addr: node.Addr, loading: false }))
      currentAgent.value = localAddress
    } else {
      currentAgent.value = agent.addr
    }
    if (agent) agent.loading = false
  }

  return { agents, currentAgent, proxyFor, acceptConfig }
}
