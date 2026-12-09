import { mapWithConcurrency } from './concurrency.js'

export async function loadMonitorCharts<T extends object>(
  targets: readonly T[],
  concurrency: number,
  getVisibleTargets: () => readonly T[],
  loadChart: (target: T) => Promise<void>,
  signal: AbortSignal
): Promise<void> {
  const pending = new Set(targets)
  const inConfiguredOrder = pending.values()

  await mapWithConcurrency(targets, concurrency, async () => {
    // Read the current page as each worker becomes available so a page change
    // only reorders pending work. The iterator skips work already dispatched.
    const next = getVisibleTargets().find((target) => pending.has(target)) ??
      inConfiguredOrder.next().value
    if (next === undefined) return
    pending.delete(next)
    await loadChart(next)
  }, signal)
}
