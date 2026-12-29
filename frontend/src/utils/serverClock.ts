import { ref } from 'vue'

/**
 * Shared reactive offset (`serverTimeMs - localReceivedAtMs`) calibrated ONLY
 * when fresh API responses arrive. Components must read `getServerNowMs()`
 * instead of subtracting `Date.now()` from a cached snapshot's `server_time`
 * during render or remount (which freezes or rewinds countdown clocks).
 */
export const serverClockOffsetMs = ref(0)

const PAYLOAD_CLOCK_KEYS = [
  'first_recharge_promo',
  'first_recharge_bonus',
  'items',
  'groups',
  'group',
  'channels',
  'platforms',
  'data',
  'user',
] as const

export function recordServerTime(
  serverTime?: string | null,
  receivedAtMs = Date.now(),
): number | null {
  if (typeof serverTime !== 'string' || !serverTime.trim()) return null
  const parsed = Date.parse(serverTime)
  if (!Number.isFinite(parsed) || !Number.isFinite(receivedAtMs)) return null
  const offset = parsed - receivedAtMs
  serverClockOffsetMs.value = offset
  return offset
}

export function getServerClockOffsetMs(): number {
  return serverClockOffsetMs.value
}

export function getServerNowMs(localNowMs = Date.now()): number {
  return localNowMs + serverClockOffsetMs.value
}

export function resetServerClock(): void {
  serverClockOffsetMs.value = 0
}

function findServerTimeInPayload(
  value: unknown,
  depth: number,
  budget: { remaining: number },
): string | null {
  if (!value || typeof value !== 'object' || depth > 6 || budget.remaining <= 0) {
    return null
  }
  budget.remaining -= 1

  if (Array.isArray(value)) {
    for (let i = 0; i < value.length && budget.remaining > 0; i++) {
      const found = findServerTimeInPayload(value[i], depth + 1, budget)
      if (found) return found
    }
    return null
  }

  const record = value as Record<string, unknown>
  if (typeof record.server_time === 'string' && record.server_time.trim()) {
    return record.server_time
  }

  for (const key of PAYLOAD_CLOCK_KEYS) {
    if (key in record && record[key] && typeof record[key] === 'object') {
      const found = findServerTimeInPayload(record[key], depth + 1, budget)
      if (found) return found
    }
  }
  return null
}

/**
 * Calibrates the shared server clock offset from a fresh API response payload
 * at arrival time. Safe on arbitrary JSON shapes with bounded traversal.
 */
export function syncServerClockFromPayload(
  payload: unknown,
  receivedAtMs = Date.now(),
): boolean {
  const serverTime = findServerTimeInPayload(payload, 0, { remaining: 64 })
  if (!serverTime) return false
  return recordServerTime(serverTime, receivedAtMs) !== null
}
