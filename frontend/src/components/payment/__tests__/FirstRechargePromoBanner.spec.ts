import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import FirstRechargePromoBanner from '../FirstRechargePromoBanner.vue'
import { recordServerTime, resetServerClock } from '@/utils/serverClock'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, unknown>) =>
        params ? `${key}:${JSON.stringify(params)}` : key,
      locale: { value: 'zh' },
    }),
  }
})

describe('FirstRechargePromoBanner', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-12-29T10:00:00.000Z'))
    resetServerClock()
  })

  afterEach(() => {
    resetServerClock()
    vi.useRealTimers()
  })

  it('does not rewind countdown or resurrect expired banner on remount with stale serverTime', () => {
    const staleCachedServerTime = '2026-12-29T06:00:00.000Z'
    const expiredAt = '2026-12-29T09:00:00.000Z' // expired 1 hour ago

    const wrapper = mount(FirstRechargePromoBanner, {
      props: {
        eligible: true,
        expiresAt: expiredAt,
        serverTime: staleCachedServerTime,
        maxPercent: 10,
        validityDays: 30,
        compact: true,
      },
      global: {
        stubs: {
          Icon: true,
          RouterLink: { template: '<a><slot /></a>' },
        },
      },
    })

    expect(wrapper.find('[data-testid="first-recharge-promo-banner"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('uses calibrated server clock offset and hides automatically when expiresAt passes', async () => {
    // Server clock is 10s ahead of local clock at API arrival.
    recordServerTime('2026-12-29T10:00:10.000Z', Date.now())

    const wrapper = mount(FirstRechargePromoBanner, {
      props: {
        eligible: true,
        expiresAt: '2026-12-29T10:00:13.000Z', // 3s remaining on server clock
        serverTime: '2026-12-29T10:00:10.000Z',
        maxPercent: 10,
        validityDays: 30,
        compact: true,
      },
      global: {
        stubs: {
          Icon: true,
          RouterLink: { template: '<a><slot /></a>' },
        },
      },
    })

    expect(wrapper.find('[data-testid="first-recharge-promo-banner"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="first-recharge-countdown"]').text()).toContain('00:00:03')

    vi.advanceTimersByTime(3000)
    await nextTick()

    expect(wrapper.find('[data-testid="first-recharge-promo-banner"]').exists()).toBe(false)
    wrapper.unmount()
  })
})
