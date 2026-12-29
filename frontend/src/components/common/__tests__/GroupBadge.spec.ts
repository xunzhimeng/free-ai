import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import GroupBadge from '../GroupBadge.vue'
import { recordServerTime, resetServerClock } from '@/utils/serverClock'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
      locale: { value: 'zh' },
    }),
  }
})

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ cachedPublicSettings: null }),
}))

describe('GroupBadge timed discount & VIP precedence', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-12-29T10:00:00.000Z'))
    resetServerClock()
  })

  afterEach(() => {
    resetServerClock()
    vi.useRealTimers()
  })

  it('does not rewind countdown on remount with a stale cached serverTime prop', async () => {
    const staleServerTime = '2026-12-29T08:00:00.000Z'
    const expiresAt = '2026-12-29T09:00:00.000Z' // already expired 1 hour ago

    // Calibrated server clock agrees with current time (10:00Z).
    recordServerTime('2026-12-29T10:00:00.000Z', Date.now())

    const wrapper = mount(GroupBadge, {
      props: {
        name: 'VIP Group',
        platform: 'openai',
        rateMultiplier: 1,
        discountEnabled: true,
        discountRateMultiplier: 0.6,
        discountExpiresAt: expiresAt,
        serverTime: staleServerTime,
      },
      global: { stubs: { PlatformIcon: true } },
    })

    // Must NOT resurrect the expired discount using staleServerTime - Date.now().
    expect(wrapper.find('[data-testid="group-discount-badge"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('1x')
    wrapper.unmount()
  })

  it('reverts active discount immediately when discountExpiresAt elapses', async () => {
    const expiresAt = '2026-12-29T10:00:03.000Z'
    const wrapper = mount(GroupBadge, {
      props: {
        name: 'Flash',
        platform: 'openai',
        rateMultiplier: 1,
        discountEnabled: true,
        discountRateMultiplier: 0.6,
        discountExpiresAt: expiresAt,
      },
      global: { stubs: { PlatformIcon: true } },
    })

    expect(wrapper.find('[data-testid="group-discount-badge"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('0.6x')

    vi.advanceTimersByTime(4000)
    await nextTick()

    expect(wrapper.find('[data-testid="group-discount-badge"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('1x')
    expect(wrapper.text()).not.toContain('0.6x')
    wrapper.unmount()
  })

  it('falls back to permanent custom rate display when VIP userRateMultiplier <= discountRateMultiplier', () => {
    const expiresAt = '2026-12-29T12:00:00.000Z'

    // Strictly lower VIP rate (0.5 <= 0.8)
    const lowerVip = mount(GroupBadge, {
      props: {
        name: 'Pro',
        platform: 'openai',
        rateMultiplier: 1,
        userRateMultiplier: 0.5,
        discountEnabled: true,
        discountRateMultiplier: 0.8,
        discountExpiresAt: expiresAt,
      },
      global: { stubs: { PlatformIcon: true } },
    })
    expect(lowerVip.find('[data-testid="group-discount-badge"]').exists()).toBe(false)
    expect(lowerVip.text()).toContain('1x')
    expect(lowerVip.text()).toContain('0.5x')
    lowerVip.unmount()

    // Equal VIP rate (0.8 <= 0.8)
    const equalVip = mount(GroupBadge, {
      props: {
        name: 'Pro',
        platform: 'openai',
        rateMultiplier: 1,
        userRateMultiplier: 0.8,
        discountEnabled: true,
        discountRateMultiplier: 0.8,
        discountExpiresAt: expiresAt,
      },
      global: { stubs: { PlatformIcon: true } },
    })
    expect(equalVip.find('[data-testid="group-discount-badge"]').exists()).toBe(false)
    expect(equalVip.text()).toContain('1x')
    expect(equalVip.text()).toContain('0.8x')
    equalVip.unmount()

    // Worse custom rate (0.9 > 0.8) DOES show timed discount badge
    const worseCustom = mount(GroupBadge, {
      props: {
        name: 'Pro',
        platform: 'openai',
        rateMultiplier: 1,
        userRateMultiplier: 0.9,
        discountEnabled: true,
        discountRateMultiplier: 0.8,
        discountExpiresAt: expiresAt,
      },
      global: { stubs: { PlatformIcon: true } },
    })
    expect(worseCustom.find('[data-testid="group-discount-badge"]').exists()).toBe(true)
    expect(worseCustom.text()).toContain('0.9x')
    expect(worseCustom.text()).toContain('0.8x')
    worseCustom.unmount()
  })

  it('wraps name and discount meta chips onto clean horizontal rows when truncate=false', () => {
    const expiresAt = '2026-12-29T12:14:23.000Z'
    const wrapper = mount(GroupBadge, {
      props: {
        name: '⭐⭐⭐gpt-009-自研-高缓fast-不降智',
        platform: 'openai',
        rateMultiplier: 0.09,
        discountEnabled: true,
        discountRateMultiplier: 0.07,
        discountExpiresAt: expiresAt,
        truncate: false,
      },
      global: { stubs: { PlatformIcon: true } },
    })

    expect(wrapper.classes()).toContain('flex-wrap')
    const meta = wrapper.get('[data-testid="group-badge-meta"]')
    expect(meta.classes()).toContain('flex-wrap')
    expect(meta.find('[data-testid="group-discount-badge"]').classes()).toContain('whitespace-nowrap')
    wrapper.unmount()
  })
})
