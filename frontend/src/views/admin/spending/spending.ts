import type { AdminUser, TrendDataPoint } from '@/types'

export const MAX_SPENDING_USERS = 12
export type SpendingUser = Pick<AdminUser, 'id' | 'username' | 'email'>
type Point = Pick<TrendDataPoint, 'date' | 'actual_cost' | 'requests' | 'total_tokens'>

export function spendingDays(start: string, end: string) {
  const first = Date.parse(start)
  const last = Date.parse(end)
  // UTC is only used to enumerate calendar labels, independent of DST.
  const dates: string[] = []
  if (![start, end].every(day => /^\d{4}-\d{2}-\d{2}$/.test(day) && Number.isFinite(Date.parse(day)) && new Date(day).toISOString().slice(0, 10) === day)) return dates
  if (last - first >= 366 * 86400000) return dates
  for (let day = first; day <= last; day += 86400000) {
    dates.push(new Date(day).toISOString().slice(0, 10))
  }
  return dates
}

// The overall scope is one unfiltered series, never a sum of the visible users.
export function summarizeSpending(dates: string[], series: Point[][]) {
  const rows = dates.map(date => ({ date, cost: 0, requests: 0, tokens: 0, amounts: series.map(() => 0) }))
  const byDate = new Map(rows.map(row => [row.date, row]))
  const totals = series.map((points, index) => {
    let total = 0
    for (const point of points) {
      const row = byDate.get(point.date)
      if (!row) continue
      row.amounts[index] += point.actual_cost
      row.cost += point.actual_cost
      total += point.actual_cost
      row.requests += point.requests
      row.tokens += point.total_tokens
    }
    return total
  })
  const cost = totals.reduce((sum, value) => sum + value, 0)
  const requests = rows.reduce((sum, day) => sum + day.requests, 0)
  const peak = rows.reduce((best, day) => day.cost > best.cost ? day : best, rows[0])
  return { rows, totals, cost, requests, peak, average: cost / (dates.length || 1) }
}

export type SpendingReport = ReturnType<typeof summarizeSpending>

export function dollars(amount: number) {
  return '$' + amount.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: Math.abs(amount) < 0.01 ? 8 : 4 })
}
