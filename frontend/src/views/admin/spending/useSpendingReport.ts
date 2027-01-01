import { ref, shallowRef, watch, type Ref } from 'vue'
import { adminAPI } from '@/api/admin'
import type { TrendParams } from '@/api/admin/dashboard'
import type { TrendDataPoint } from '@/types'
import { summarizeSpending, type SpendingReport } from './spending'

export function useSpendingReport(dates: Ref<string[]>, filters: Ref<TrendParams>, userIds: Ref<number[]>) {
  const report = shallowRef<SpendingReport>()
  const failed = ref(false)
  const version = ref(0)
  const refresh = () => version.value++
  // Keep only the current selection's requests, so checking another user doesn't
  // rescan everyone else. Date, platform, group and refresh invalidate the set.
  const requests = new Map<number | undefined, Promise<TrendDataPoint[]>>()
  let snapshotStarted = 0
  watch([dates, filters, userIds, version], async ([days, params, ids, revision], previous, onCleanup) => {
    if (params !== previous[1] || revision !== previous[3] || Date.now() - snapshotStarted > 15_000) {
      requests.clear()
      snapshotStarted = Date.now()
    }
    let stale = false
    onCleanup(() => { stale = true })
    failed.value = false
    report.value = undefined
    if (!days.length) return
    const scope = ids.length ? ids : [undefined]
    for (const id of requests.keys()) {
      if (!ids.some(selected => selected === id)) requests.delete(id)
    }
    const series: TrendDataPoint[][] = []
    let next = 0
    async function worker() {
      while (!stale && next < scope.length) {
        const index = next++
        const id = scope[index]
        let request = requests.get(id)
        if (!request) {
          request = adminAPI.dashboard.getUsageTrend({ ...params, user_id: id, granularity: 'day' })
            .then(result => result.trend ?? [])
          requests.set(id, request)
        }
        series[index] = await request
      }
    }
    try {
      await Promise.all(Array.from({ length: Math.min(3, scope.length) }, worker))
      if (!stale) report.value = summarizeSpending(days, series)
    } catch {
      if (stale) return
      // Never turn one user's failed request into a plausible partial total.
      stale = true
      requests.clear()
      failed.value = true
    }
  }, { immediate: true })
  return { report, failed, refresh }
}
