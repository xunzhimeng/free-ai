import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { validateAffiliateRebateTiers } from '../affiliateTierValidation'
import AffiliateTierConfigSection from '../AffiliateTierConfigSection.vue'
import settingsZh from '@/i18n/locales/zh/admin/settings'

const i18n = createI18n({
  legacy: false,
  locale: 'zh',
  messages: {
    zh: {
      admin: { settings: settingsZh },
      common: { delete: '删除' },
    },
  },
})

describe('validateAffiliateRebateTiers', () => {
  it('accepts default contiguous tiers ending with null max', () => {
    expect(
      validateAffiliateRebateTiers([
        { min_invites: 1, max_invites: 5, rate_percent: 3 },
        { min_invites: 6, max_invites: 20, rate_percent: 5 },
        { min_invites: 21, max_invites: null, rate_percent: 7 },
      ])
    ).toBe('')
    expect(
      validateAffiliateRebateTiers([
        { min_invites: 0, max_invites: 5, rate_percent: 3 },
        { min_invites: 6, max_invites: null, rate_percent: 5 },
      ])
    ).toBe('')
  })

  it('rejects gaps, invalid start, capped final tier, non-final null, bad rate, and >20 tiers', () => {
    expect(validateAffiliateRebateTiers([])).toContain('tierValidationCount')
    expect(
      validateAffiliateRebateTiers(
        Array.from({ length: 21 }, (_, idx) => ({
          min_invites: idx + 1,
          max_invites: idx === 20 ? null : idx + 1,
          rate_percent: 3,
        }))
      )
    ).toContain('tierValidationCount')
    expect(
      validateAffiliateRebateTiers([{ min_invites: 2, max_invites: null, rate_percent: 3 }])
    ).toContain('tierValidationFirstMin')
    expect(
      validateAffiliateRebateTiers([
        { min_invites: 1, max_invites: 5, rate_percent: 3 },
        { min_invites: 7, max_invites: null, rate_percent: 5 },
      ])
    ).toContain('tierValidationContiguous')
    expect(
      validateAffiliateRebateTiers([
        { min_invites: 1, max_invites: null, rate_percent: 3 },
        { min_invites: 6, max_invites: null, rate_percent: 5 },
      ])
    ).toContain('tierValidationNonFinalMax')
    expect(
      validateAffiliateRebateTiers([{ min_invites: 1, max_invites: 10, rate_percent: 3 }])
    ).toContain('tierValidationFinalUnlimited')
    expect(
      validateAffiliateRebateTiers([
        { min_invites: 1, max_invites: 5, rate_percent: 101 },
        { min_invites: 6, max_invites: null, rate_percent: 5 },
      ])
    ).toContain('tierValidationRate')
  })
})

describe('AffiliateTierConfigSection addTier / removeTier', () => {
  it('closes previous unlimited tier when adding a new tier so result stays valid', async () => {
    const wrapper = mount(AffiliateTierConfigSection, {
      props: {
        tiers: [
          { min_invites: 1, max_invites: 5, rate_percent: 3 },
          { min_invites: 6, max_invites: null, rate_percent: 5 },
        ],
        validityDays: 30,
        tierQualification: 'paid',
      },
      global: { plugins: [i18n], stubs: { Icon: true, Toggle: true } },
    })

    await wrapper.find('button').trigger('click')
    const emitted = wrapper.emitted('update:tiers')
    expect(emitted).toBeTruthy()
    const next = emitted![0][0] as any[]
    expect(next).toEqual([
      { min_invites: 1, max_invites: 5, rate_percent: 3 },
      { min_invites: 6, max_invites: 10, rate_percent: 5 },
      { min_invites: 11, max_invites: null, rate_percent: 5 },
    ])
    expect(validateAffiliateRebateTiers(next)).toBe('')
  })
})
