import type {
  MonitorV3CacheWindowKey,
  MonitorV3CategoryStatus,
  MonitorV3CellStatus,
  MonitorV3ComponentStatus,
  MonitorV3Status,
} from '@/api/channelMonitorV3'

/** Cell and dot colors sampled to match the status-page reference. */
export const MONITOR_V3_COLORS: Record<MonitorV3Status | MonitorV3CellStatus, string> = {
  operational: 'bg-[#22c39b]',
  degraded: 'bg-[#f6b928]',
  down: 'bg-[#f2715a]',
  unknown: 'bg-gray-300 dark:bg-dark-500',
  insufficient: 'bg-gray-300 dark:bg-dark-500',
}

export const MONITOR_V3_EMPTY_CELL = 'bg-gray-200 dark:bg-dark-600'

export function componentModels(component: { models?: string[]; model?: string }): string[] {
  return component.models ?? (component.model ? [component.model] : [])
}

/** 97.4612 → "97.46%", 88.597 → "88.6%", null → "—". */
export function formatMonitorV3Availability(value: number | null | undefined): string {
  if (value == null || !Number.isFinite(value)) return '—'
  const clamped = Math.min(100, Math.max(0, value))
  let rounded = Math.round(clamped * 100) / 100
  // One failed check must never read as 100%.
  if (rounded >= 100 && clamped < 100) rounded = 99.99
  return `${Number(rounded.toFixed(2))}%`
}

/** 0.2 → "×0.2", 1.25 → "×1.25"; undefined/null hides the badge. */
export function formatMonitorV3Multiplier(value: number | null | undefined): string {
  if (value == null || !Number.isFinite(value)) return ''
  return `×${Number(value.toFixed(4))}`
}

function pad(value: number) {
  return String(value).padStart(2, '0')
}

/** "10/4 11:53" in the viewer's local time. */
export function formatMonitorV3Short(value: string | number | Date): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '—'
  return `${date.getMonth() + 1}/${date.getDate()} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

/** "2026/9/24 15:31:55" in the viewer's local time. */
export function formatMonitorV3Full(value: string | number | Date): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '—'
  return `${date.getFullYear()}/${date.getMonth() + 1}/${date.getDate()} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
}

/**
 * Names the viewer's time zone the way the page states it: "北京时间" style
 * names for UTC+8, otherwise a plain UTC offset such as "UTC-7".
 */
export function monitorV3TimezoneOffsetHours(date = new Date()): number {
  return -date.getTimezoneOffset() / 60
}

export function formatMonitorV3Offset(hours: number): string {
  if (hours === 0) return 'UTC'
  const sign = hours > 0 ? '+' : '-'
  const abs = Math.abs(hours)
  const whole = Math.floor(abs)
  const minutes = Math.round((abs - whole) * 60)
  return `UTC${sign}${whole}${minutes ? ':' + pad(minutes) : ''}`
}

/** The window label shows the slot range actually covered, ending no later than now. */
export function monitorV3WindowRange(start: string, end: string, generatedAt: string): { from: string; to: string } {
  const endTime = Math.min(new Date(end).getTime(), new Date(generatedAt).getTime())
  return { from: formatMonitorV3Short(start), to: formatMonitorV3Short(endTime) }
}

/** Two columns; a category left alone on the last row spans both. */
export function monitorV3CategoryLayout(categories: MonitorV3CategoryStatus[]) {
  return categories.map((category, index) => ({
    category,
    fullWidth: index === categories.length - 1 && categories.length % 2 === 1,
  }))
}

/** Sorts channel groups by their configured-range availability, keeping unknown values last and ties stable. */
export function sortMonitorV3ComponentsByAvailability(components: MonitorV3ComponentStatus[]): MonitorV3ComponentStatus[] {
  return components
    .map((component, index) => ({ component, index }))
    .sort((a, b) => {
      const aValue = a.component.availability
      const bValue = b.component.availability
      const aUnknown = aValue == null || !Number.isFinite(aValue)
      const bUnknown = bValue == null || !Number.isFinite(bValue)
      if (aUnknown !== bUnknown) return aUnknown ? 1 : -1
      if (!aUnknown && !bUnknown && aValue !== bValue) return Number(bValue) - Number(aValue)
      return a.index - b.index
    })
    .map(({ component }) => component)
}

/** 0.98234 → "98.23%". */
export function formatMonitorV3Rate(rate: number | null | undefined): string {
  if (rate == null || !Number.isFinite(rate)) return '—'
  return formatMonitorV3Availability(rate * 100)
}

/** A first-token P50 is a histogram bucket: 2000 → "≤ 2s", 500 → "≤ 0.5s". */
export function formatMonitorV3Bucket(ms: number | null | undefined): string {
  if (ms == null || !Number.isFinite(ms)) return '—'
  if (ms >= 2147483647) return '> 600s'
  return `≤ ${Number((ms / 1000).toFixed(2))}s`
}

/** A probe time in seconds: 1834 → "1.8", 12000 → "12", 40 → "<0.1". */
export function formatMonitorV3Seconds(ms: number): string {
  if (ms < 100) return '<0.1'
  return String(Number((ms / 1000).toFixed(ms < 10_000 ? 1 : 0)))
}

/** "10/4 15:35 - 15:40", or both dates when the slot crosses midnight. */
export function formatMonitorV3Slot(start: string, intervalMinutes: number): string {
  const from = new Date(start)
  if (Number.isNaN(from.getTime())) return '—'
  const to = new Date(from.getTime() + intervalMinutes * 60_000)
  const sameDay = from.getDate() === to.getDate() && from.getMonth() === to.getMonth()
  const end = sameDay ? `${pad(to.getHours())}:${pad(to.getMinutes())}` : formatMonitorV3Short(to)
  return `${formatMonitorV3Short(from)} - ${end}`
}

export interface MonitorV3FlatCard {
  component: MonitorV3ComponentStatus
  categoryId: number
  categoryName: string
  categoryDescription?: string
}

export type MonitorV3SortMode = 'default' | 'availability' | 'ttft' | 'status'

export function flattenMonitorV3Components(categories: MonitorV3CategoryStatus[]): MonitorV3FlatCard[] {
  const out: MonitorV3FlatCard[] = []
  for (const category of categories) {
    for (const component of category.components) {
      out.push({
        component,
        categoryId: category.id,
        categoryName: category.name,
        categoryDescription: category.description,
      })
    }
  }
  return out
}

const STATUS_SEVERITY_ORDER: Record<MonitorV3Status, number> = {
  down: 0,
  degraded: 1,
  operational: 2,
  unknown: 3,
}

export function sortMonitorV3Cards(cards: MonitorV3FlatCard[], mode: MonitorV3SortMode): MonitorV3FlatCard[] {
  if (mode === 'default') return cards
  return cards
    .map((card, index) => ({ card, index }))
    .sort((a, b) => {
      if (mode === 'availability') {
        const av = a.card.component.availability
        const bv = b.card.component.availability
        const aMissing = av == null || !Number.isFinite(av)
        const bMissing = bv == null || !Number.isFinite(bv)
        if (aMissing !== bMissing) return aMissing ? 1 : -1
        if (!aMissing && !bMissing && av !== bv) return Number(bv) - Number(av)
        return a.index - b.index
      }
      if (mode === 'ttft') {
        const av = a.card.component.latest_ttft_ms
        const bv = b.card.component.latest_ttft_ms
        const aMissing = av == null || !Number.isFinite(av) || av <= 0
        const bMissing = bv == null || !Number.isFinite(bv) || bv <= 0
        if (aMissing !== bMissing) return aMissing ? 1 : -1
        if (!aMissing && !bMissing && av !== bv) return Number(av) - Number(bv)
        return a.index - b.index
      }
      const sa = STATUS_SEVERITY_ORDER[a.card.component.status] ?? 9
      const sb = STATUS_SEVERITY_ORDER[b.card.component.status] ?? 9
      if (sa !== sb) return sa - sb
      return a.index - b.index
    })
    .map(({ card }) => card)
}

/** 2846 → "2846", null → "—". */
export function formatMonitorV3Ms(ms: number | null | undefined): string {
  if (ms == null || !Number.isFinite(ms) || ms <= 0) return '—'
  return String(Math.round(ms))
}

/** 2846 → "2.85s", 7343 → "7.34s", null → "—". */
export function formatMonitorV3TTFTSeconds(ms: number | null | undefined): string {
  if (ms == null || !Number.isFinite(ms) || ms <= 0) return '—'
  return `${(ms / 1000).toFixed(2)}s`
}

/** 89.42 → "89.4", null → "—". */
export function formatMonitorV3TPS(tps: number | null | undefined): string {
  if (tps == null || !Number.isFinite(tps) || tps <= 0) return '—'
  return tps >= 100 ? String(Math.round(tps)) : tps.toFixed(1)
}

/** 99.34 → "99.3%", null → "—". */
export function formatMonitorV3CacheRate(rate: number | null | undefined): string {
  if (rate == null || !Number.isFinite(rate)) return '—'
  const clamped = Math.min(100, Math.max(0, rate))
  return `${clamped.toFixed(1)}%`
}

export const MONITOR_V3_CACHE_LOW_SAMPLE_THRESHOLD = 10

/** True when a cache hit rate exists but has too few samples to be statistically reliable. */
export function isMonitorV3CacheLowSample(hitRate: number | null | undefined, sampleCount: number): boolean {
  return hitRate != null && Number.isFinite(hitRate) && sampleCount < MONITOR_V3_CACHE_LOW_SAMPLE_THRESHOLD
}

/** Reads the requested cache window (30m/1h/2h/6h/24h), falling back to legacy single-window fields. */
export function resolveMonitorV3CacheWindow(
  component: Pick<MonitorV3ComponentStatus, 'cache_hit_rate' | 'cache_sample_count' | 'cache_windows'>,
  windowKey: MonitorV3CacheWindowKey,
): { hitRate: number | null; sampleCount: number } {
  if (component.cache_windows && Object.prototype.hasOwnProperty.call(component.cache_windows, windowKey)) {
    const entry = component.cache_windows[windowKey]
    const rate = entry?.hit_rate
    return {
      hitRate: rate != null && Number.isFinite(rate) ? rate : null,
      sampleCount: entry?.sample_count ?? 0,
    }
  }
  const rate = component.cache_hit_rate
  return {
    hitRate: rate != null && Number.isFinite(rate) ? rate : null,
    sampleCount: component.cache_sample_count ?? 0,
  }
}
