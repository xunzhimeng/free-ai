import { defaultPlazaCurrencySettings } from '@/utils/plazaCurrency'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import PlazaGroupSection from '../PlazaGroupSection.vue'
import PlazaModelPricingTable from '../PlazaModelPricingTable.vue'
import type { ModelPlazaGroup, PlazaModel } from '@/api/modelPlaza'
import { resetServerClock } from '@/utils/serverClock'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
      locale: { value: 'zh' }
    })
  }
})

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ cachedPublicSettings: null })
}))

function ladderModel(tiers: number): PlazaModel {
  const intervals = Array.from({ length: tiers }, (_, i) => ({
    min_tokens: i * 272000,
    max_tokens: i === tiers - 1 ? null : (i + 1) * 272000,
    tier_label: '',
    input_price: 5e-6,
    output_price: 3e-5,
    cache_write_price: null,
    cache_read_price: null,
    per_request_price: null
  }))
  return {
    name: 'gpt-5.6-sol',
    platform: 'openai',
    pricing: {
      billing_mode: 'token',
      input_price: 5e-6,
      output_price: 3e-5,
      cache_write_price: null,
      cache_read_price: null,
      image_input_price: null,
      image_output_price: null,
      per_request_price: null,
      intervals: []
    },
    official_pricing: {
      input_price: 5e-6,
      output_price: 3e-5,
      cache_write_price: null,
      cache_read_price: null,
      intervals
    }
  }
}

function group(overrides: Partial<ModelPlazaGroup> = {}): ModelPlazaGroup {
  return {
    id: 1,
    name: 'g',
    description: '',
    platform: 'openai',
    subscription_type: 'standard',
    rate_multiplier: 1,
    peak_rate_enabled: false,
    peak_start: '',
    peak_end: '',
    peak_rate_multiplier: 1,
    is_exclusive: false,
    image_rate_independent: false,
    image_rate_multiplier: 1,
    video_rate_independent: false,
    video_rate_multiplier: 1,
    long_context_pricing_enabled: true,
    models: [ladderModel(2)],
    ...overrides
  }
}

function mountSection(g: ModelPlazaGroup) {
  return mount(PlazaGroupSection, {
    props: { group: g },
    global: {
      stubs: {
        GroupBadge: true,
        Icon: true,
        PlazaModelPricingTable: true
      }
    }
  })
}

const NOTE = 'modelPlaza.detail.longContextDisabledNote'

describe('PlazaGroupSection 长上下文说明', () => {
  it('passes display currency to the table without changing group rates', async () => {
    const wrapper = mountSection(group({ rate_multiplier: 0.5 }))
    const priceDisplay = { usdToCny: 7, settings: defaultPlazaCurrencySettings() }
    await wrapper.setProps({ priceDisplay })
    expect(wrapper.findComponent(PlazaModelPricingTable).props()).toMatchObject({ priceDisplay, rateMultiplier: 0.5 })
    wrapper.unmount()
  })

  it('passes video-specific rates to the pricing table', () => {
    const wrapper = mountSection(group({ video_rate_independent: true, video_rate_multiplier: 0 }))
    expect(wrapper.findComponent(PlazaModelPricingTable).props()).toMatchObject({
      videoRateIndependent: true,
      videoRateMultiplier: 0
    })
    wrapper.unmount()
  })
  it('分组关闭阶梯且组内有官方阶梯模型时显示说明', () => {
    const wrapper = mountSection(group({ long_context_pricing_enabled: false }))
    expect(wrapper.text()).toContain(NOTE)
  })

  it('分组开启阶梯时不显示', () => {
    const wrapper = mountSection(group({ long_context_pricing_enabled: true }))
    expect(wrapper.text()).not.toContain(NOTE)
  })

  it('分组关闭但没有官方阶梯模型时不显示', () => {
    const wrapper = mountSection(
      group({ long_context_pricing_enabled: false, models: [ladderModel(1)] })
    )
    expect(wrapper.text()).not.toContain(NOTE)
  })

  it('旧后端缺少开关字段时不显示', () => {
    const g = group()
    delete (g as Partial<ModelPlazaGroup>).long_context_pricing_enabled
    const wrapper = mountSection(g)
    expect(wrapper.text()).not.toContain(NOTE)
  })
})

describe('PlazaGroupSection 高峰配置传递', () => {
  it('分组启用高峰时把窗口描述与倍率传给价格表', () => {
    const wrapper = mountSection(
      group({
        subscription_type: 'subscription',
        peak_rate_enabled: true,
        peak_start: '14:00',
        peak_end: '18:00',
        peak_rate_multiplier: 1.5
      })
    )
    const table = wrapper.findComponent(PlazaModelPricingTable)
    // appStore mock 无 server_utc_offset,窗口描述不带时区标注
    expect(table.props('peakWindow')).toBe('14:00-18:00 ×1.5')
    expect(table.props('peakRateMultiplier')).toBe(1.5)
  })

  it('分组未启用高峰时窗口描述为空串', () => {
    const wrapper = mountSection(group())
    expect(wrapper.findComponent(PlazaModelPricingTable).props('peakWindow')).toBe('')
  })
})

describe('PlazaGroupSection 限时打折传递与表格单价', () => {
  it('applies active timed discount rate (min with user_rate) to pricing table props and note', () => {
    const future = new Date(Date.now() + 3600_000).toISOString()
    const wrapper = mountSection(
      group({
        rate_multiplier: 1,
        user_rate_multiplier: 0.8,
        discount_enabled: true,
        discount_rate_multiplier: 0.6,
        discount_expires_at: future,
        discount_active: true,
      })
    )
    const table = wrapper.findComponent(PlazaModelPricingTable)
    expect(table.props('rateMultiplier')).toBe(0.8)
    expect(table.props('userRateMultiplier')).toBe(0.6)
    expect(table.props('discountActive')).toBe(true)
    expect(wrapper.find('[data-testid="plaza-discount-note"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('renders discounted per-model price and strikethrough rate in PlazaModelPricingTable', () => {
    const model = ladderModel(1)
    const wrapper = mount(PlazaModelPricingTable, {
      props: {
        models: [model],
        platform: 'openai',
        rateMultiplier: 1,
        userRateMultiplier: 0.6,
        discountActive: true,
        priceDisplay: { usdToCny: 7, settings: defaultPlazaCurrencySettings() },
      },
      global: { stubs: { Icon: true } },
    })
    // input_price 5e-6 * 1e6 = $5.00; at 0.6x = $3.00
    expect(wrapper.text()).toContain('3.00')
    expect(wrapper.get('[data-testid="plaza-row-discount-rate"]').text()).toBe('0.6x')
    expect(wrapper.text()).toContain('1x')
    wrapper.unmount()
  })

  it('reverts expired timed discount reactively while page stays open without relying on stale server_time', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-12-29T10:00:00.000Z'))
    resetServerClock()

    const wrapper = mountSection(
      group({
        rate_multiplier: 1,
        discount_enabled: true,
        discount_rate_multiplier: 0.6,
        discount_expires_at: '2026-12-29T10:00:03.000Z',
        server_time: '2026-12-29T10:00:00.000Z',
        discount_active: true,
      })
    )

    const table = wrapper.findComponent(PlazaModelPricingTable)
    expect(table.props('discountActive')).toBe(true)
    expect(table.props('userRateMultiplier')).toBe(0.6)
    expect(wrapper.find('[data-testid="plaza-discount-note"]').exists()).toBe(true)

    vi.advanceTimersByTime(4000)
    await nextTick()

    expect(table.props('discountActive')).toBe(false)
    expect(table.props('rateMultiplier')).toBe(1)
    expect(table.props('userRateMultiplier')).toBeNull()
    expect(wrapper.find('[data-testid="plaza-discount-note"]').exists()).toBe(false)

    wrapper.unmount()
    resetServerClock()
    vi.useRealTimers()
  })

  it('falls back to permanent VIP custom rate when user_rate_multiplier <= discount_rate_multiplier', () => {
    const future = new Date(Date.now() + 3600_000).toISOString()

    for (const vipRate of [0.5, 0.8]) {
      const wrapper = mountSection(
        group({
          rate_multiplier: 1,
          user_rate_multiplier: vipRate,
          discount_enabled: true,
          discount_rate_multiplier: 0.8,
          discount_expires_at: future,
          discount_active: true,
        })
      )
      const table = wrapper.findComponent(PlazaModelPricingTable)
      expect(table.props('discountActive')).toBe(false)
      expect(table.props('rateMultiplier')).toBe(1)
      expect(table.props('userRateMultiplier')).toBe(vipRate)
      expect(wrapper.find('[data-testid="plaza-discount-note"]').exists()).toBe(false)
      wrapper.unmount()
    }
  })
})

afterEach(() => {
  resetServerClock()
  vi.useRealTimers()
})
