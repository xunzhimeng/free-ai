import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import AffiliateBatchTable from '../AffiliateBatchTable.vue'
import dashboardZh from '@/i18n/locales/zh/dashboard'
import { recordServerTime, resetServerClock } from '@/utils/serverClock'

const i18n = createI18n({
  legacy: false,
  locale: 'zh',
  messages: {
    zh: {
      affiliate: dashboardZh.affiliate,
    },
  },
})

describe('AffiliateBatchTable server clock alignment', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-12-29T10:00:00.000Z'))
    resetServerClock()
  })

  afterEach(() => {
    resetServerClock()
    vi.useRealTimers()
  })

  it('uses getServerNowMs for frozen status and expiry countdown, ticks reactively, and cleans up timer on unmount', async () => {
    // Server clock is 2 hours ahead of client local clock (12:00Z vs 10:00Z)
    recordServerTime('2026-12-29T12:00:00.000Z', Date.now())

    const clearIntervalSpy = vi.spyOn(globalThis, 'clearInterval')
    const wrapper = mount(AffiliateBatchTable, {
      props: {
        validityDays: 30,
        batches: [
          {
            id: 1,
            source_type: 'recharge',
            invitee_label: 'u***@x.com',
            base_amount: 100,
            rate_percent: 5,
            initial_amount: 5,
            remaining_amount: 5,
            used_amount: 0,
            reversed_amount: 0,
            expired_amount: 0,
            created_at: '2026-12-29T08:00:00.000Z',
            // Frozen until 11:00Z: already unfrozen on server (12:00Z), would falsely show frozen under raw local Date.now() (10:00Z)
            frozen_until: '2026-12-29T11:00:00.000Z',
            // Expires at 14:00Z: 2 hours left on server (12:00Z), vs 4 hours under raw local Date.now()
            expires_at: '2026-12-29T14:00:00.000Z',
            status: 'active',
          },
          {
            id: 2,
            source_type: 'recharge',
            invitee_label: 'f***@x.com',
            base_amount: 100,
            rate_percent: 5,
            initial_amount: 5,
            remaining_amount: 5,
            used_amount: 0,
            reversed_amount: 0,
            expired_amount: 0,
            created_at: '2026-12-29T08:00:00.000Z',
            // Frozen until 12:01Z: frozen on server (12:00Z), unfreezes after 1 minute tick
            frozen_until: '2026-12-29T12:01:00.000Z',
            expires_at: '2026-12-30T12:00:00.000Z',
            status: 'active',
          },
        ],
      },
      global: {
        plugins: [i18n],
      },
    })

    const rows = wrapper.findAll('tbody tr')
    // Batch 1 is NOT frozen under server time (12:00Z > 11:00Z) and shows 2 hours remaining
    expect(rows[0].text()).not.toContain('冻结至')
    expect(rows[0].text()).toContain('2')

    // Batch 2 IS frozen initially (12:00Z < 12:01Z)
    expect(rows[1].text()).toContain('冻结至')

    // Advance 90 seconds so server time becomes 12:01:30Z -> Batch 2 unfreezes reactively
    await vi.advanceTimersByTimeAsync(90_000)
    expect(rows[1].text()).not.toContain('冻结至')

    wrapper.unmount()
    expect(clearIntervalSpy).toHaveBeenCalled()
    clearIntervalSpy.mockRestore()
  })
})
