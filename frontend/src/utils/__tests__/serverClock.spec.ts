import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  getServerClockOffsetMs,
  getServerNowMs,
  recordServerTime,
  resetServerClock,
  syncServerClockFromPayload,
} from '../serverClock'

describe('serverClock', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-12-29T10:00:00.000Z'))
    resetServerClock()
  })

  afterEach(() => {
    resetServerClock()
    vi.useRealTimers()
  })

  it('records offset once at arrival time and advances monotonically without rewinding', () => {
    // Server clock is 30 seconds ahead of local clock at arrival time.
    const offset = recordServerTime('2026-12-29T10:00:30.000Z', Date.now())
    expect(offset).toBe(30_000)
    expect(getServerClockOffsetMs()).toBe(30_000)
    expect(getServerNowMs()).toBe(Date.parse('2026-12-29T10:00:30.000Z'))

    // Two hours later, calibrated server clock advances by 2 hours (never frozen or rewound).
    vi.advanceTimersByTime(2 * 3600_000)
    expect(getServerNowMs()).toBe(Date.parse('2026-12-29T12:00:30.000Z'))
  })

  it('ignores invalid or empty server_time values without clobbering existing offset', () => {
    recordServerTime('2026-12-29T10:00:10.000Z', Date.now())
    expect(recordServerTime('', Date.now())).toBeNull()
    expect(recordServerTime(null, Date.now())).toBeNull()
    expect(recordServerTime('invalid-date', Date.now())).toBeNull()
    expect(getServerClockOffsetMs()).toBe(10_000)
  })

  it('extracts server_time from auth, payment, plaza, available-channels, keys, and admin-groups payloads', () => {
    const now = Date.now()

    expect(
      syncServerClockFromPayload(
        { first_recharge_promo: { server_time: '2026-12-29T10:00:05.000Z' } },
        now,
      ),
    ).toBe(true)
    expect(getServerClockOffsetMs()).toBe(5000)

    expect(
      syncServerClockFromPayload(
        { first_recharge_bonus: { server_time: '2026-12-29T10:00:12.000Z' } },
        now,
      ),
    ).toBe(true)
    expect(getServerClockOffsetMs()).toBe(12_000)

    expect(
      syncServerClockFromPayload(
        { groups: [{ id: 1, server_time: '2026-12-29T10:00:15.000Z' }] },
        now,
      ),
    ).toBe(true)
    expect(getServerClockOffsetMs()).toBe(15_000)

    expect(
      syncServerClockFromPayload(
        {
          channels: [
            {
              platforms: [
                { groups: [] },
                { groups: [{ id: 2, server_time: '2026-12-29T10:00:20.000Z' }] },
              ],
            },
          ],
        },
        now,
      ),
    ).toBe(true)
    expect(getServerClockOffsetMs()).toBe(20_000)

    expect(
      syncServerClockFromPayload(
        { items: [{ id: 1, group: { server_time: '2026-12-29T10:00:25.000Z' } }] },
        now,
      ),
    ).toBe(true)
    expect(getServerClockOffsetMs()).toBe(25_000)

    expect(
      syncServerClockFromPayload({ unrelated: 'value' }, now),
    ).toBe(false)
    expect(getServerClockOffsetMs()).toBe(25_000)
  })
})
