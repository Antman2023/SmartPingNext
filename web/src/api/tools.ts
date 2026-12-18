import request, { proxyRequestConfig, type ApiRequestConfig } from './index'
import type { ToolsResult, MtrResponse } from '@/types'

export type ToolFamily = 'auto' | 'v4' | 'v6'

export const runTools = (
  baseUrl: string,
  target: string,
  signal?: AbortSignal,
  mode: 'ping' | 'mtr' = 'ping',
  family: ToolFamily = 'auto'
): Promise<ToolsResult | MtrResponse> => {
  const timeout = mode === 'mtr' ? 60 : 10
  const path = mode === 'mtr' ? '/mtr.json' : '/tools.json'
  const query = new URLSearchParams({ t: target })
  if (family !== 'auto') query.set('family', family)
  // The tools view validates both success statistics and node rejection bodies.
  // HTTP errors and cancellation still use the shared response interceptor.
  const options: ApiRequestConfig = { ...proxyRequestConfig(signal, timeout), validateBusinessStatus: false }
  if (!baseUrl) return request.get(`${path}?${query}`, options)

  const remote = new URL(`http://${baseUrl}/api${path}`)
  remote.search = query.toString()
  const params = new URLSearchParams({ t: String(timeout), g: remote.toString() })
  return request.get(`/proxy.json?${params.toString()}`, options)
}
