import request, { proxyRequestConfig, type ApiRequestConfig } from './index'
import type { ToolsResult, MtrResponse } from '@/types'

export const runTools = (
  baseUrl: string,
  target: string,
  signal?: AbortSignal,
  mode: 'ping' | 'mtr' = 'ping'
): Promise<ToolsResult | MtrResponse> => {
  const timeout = mode === 'mtr' ? 60 : 10
  const remote = new URL(`http://${baseUrl}/api/${mode === 'mtr' ? 'mtr' : 'tools'}.json`)
  remote.searchParams.set('t', target)
  const params = new URLSearchParams({ t: String(timeout), g: remote.toString() })
  // The tools view validates both success statistics and node rejection bodies.
  // HTTP errors and cancellation still use the shared response interceptor.
  const options: ApiRequestConfig = { ...proxyRequestConfig(signal, timeout), validateBusinessStatus: false }
  return request.get(`/proxy.json?${params.toString()}`, options)
}
