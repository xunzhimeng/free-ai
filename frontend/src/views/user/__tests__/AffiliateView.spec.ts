import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { createPinia, setActivePinia } from 'pinia'
import AffiliateView from '../AffiliateView.vue'
import dashboardZh from '@/i18n/locales/zh/dashboard'
import commonZh from '@/i18n/locales/zh/common'
import userAPI from '@/api/user'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'

vi.mock('@/api/user', () => ({
  default: {
    getAffiliateDetail: vi.fn(),
    getMyAgentGroupRates: vi.fn(),
    getMyAgentSettlements: vi.fn(),
    getMyAgentTotals: vi.fn(),
    updateMyAgentSellMultiplier: vi.fn(),
  },
}))

const i18n = createI18n({
  legacy: false,
  locale: 'zh',
  messages: {
    zh: {
      affiliate: dashboardZh.affiliate,
      agentReseller: dashboardZh.agentReseller,
      common: {
        ...commonZh.common,
        save: '保存',
        saving: '保存中',
      },
    },
  },
})

describe('AffiliateView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
    const appStore = useAppStore()
    appStore.cachedPublicSettings = { affiliate_enabled: true } as any
    const authStore = useAuthStore()
    authStore.user = { id: 1, balance: 25.5 } as any
  })

  it('shows separate cash balance, rebate balance, expiry, tiers, and omits transfer button', async () => {
    vi.mocked(userAPI.getAffiliateDetail).mockResolvedValue({
      user_id: 1,
      aff_code: 'INV123',
      balance: 25.5,
      rebate_balance: 12.25,
      rebate_frozen_balance: 0,
      rebate_debt_amount: 1.5,
      rebate_used_total: 4.0,
      rebate_expired_total: 2.0,
      rebate_history_total: 18.25,
      rebate_next_expire_amount: 3.5,
      rebate_next_expire_at: '2027-01-20T08:00:00Z',
      rebate_validity_days: 30,
      rebate_withdrawable: false,
      rebate_refundable: false,
      rebate_unlimited: true,
      aff_count: 8,
      qualified_invite_count: 6,
      tier_qualification: 'paid',
      aff_quota: 12.25,
      aff_frozen_quota: 0,
      aff_history_quota: 18.25,
      effective_rebate_rate_percent: 5,
      tiers: [
        { min_invites: 1, max_invites: 5, rate_percent: 3 },
        { min_invites: 6, max_invites: 20, rate_percent: 5 },
        { min_invites: 21, max_invites: null, rate_percent: 7 },
      ],
      next_tier: { min_invites: 21, rate_percent: 7, remaining_invites: 15 },
      batches: [
        {
          id: 101,
          source_type: 'recharge',
          invitee_label: 'a***@x.com',
          base_amount: 100,
          rate_percent: 5,
          initial_amount: 5,
          remaining_amount: 3.5,
          used_amount: 1.5,
          reversed_amount: 0,
          expired_amount: 0,
          created_at: '2026-12-21T08:00:00Z',
          expires_at: '2027-01-20T08:00:00Z',
          status: 'active',
        },
      ],
      invitees: [
        { user_id: 2, email: 'a***@x.com', username: 'alice', total_rebate: 5, qualified: true, created_at: '2026-12-20T08:00:00Z' },
      ],
    })

    const wrapper = mount(AffiliateView, {
      global: {
        plugins: [i18n],
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          Icon: true,
        },
      },
    })
    await flushPromises()

    expect(wrapper.get('[data-testid="affiliate-cash-balance-card"]').text()).toContain('$25.5000')
    expect(wrapper.get('[data-testid="affiliate-rebate-balance-card"]').text()).toContain('$12.2500')
    expect(wrapper.find('[data-testid="affiliate-next-expire"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="affiliate-debt-banner"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="affiliate-tier-progress"]').text()).toContain('15')
    expect(wrapper.find('[data-testid="affiliate-batch-table"]').text()).toContain('a***@x.com')
    expect(wrapper.text()).not.toContain('转入余额')
  })

  it('keeps rebate/bonus wallet, breakdown, and batch table visible when affiliate_enabled is false but user has first-recharge bonus', async () => {
    const appStore = useAppStore()
    appStore.cachedPublicSettings = { affiliate_enabled: false } as any
    vi.mocked(userAPI.getAffiliateDetail).mockResolvedValue({
      user_id: 1,
      aff_code: 'INV123',
      balance: 10,
      rebate_balance: 8,
      rebate_frozen_balance: 0,
      rebate_balance_breakdown: { affiliate: 3, first_recharge: 5 },
      rebate_next_expire_amount: 5,
      rebate_next_expire_at: '2027-01-28T08:00:00Z',
      rebate_validity_days: 60,
      aff_count: 0,
      aff_quota: 3,
      aff_frozen_quota: 0,
      aff_history_quota: 3,
      effective_rebate_rate_percent: 3,
      batches: [
        {
          id: 202,
          source_type: 'first_recharge_bonus',
          invitee_label: '',
          base_amount: 50,
          rate_percent: 10,
          initial_amount: 5,
          remaining_amount: 5,
          used_amount: 0,
          reversed_amount: 0,
          expired_amount: 0,
          created_at: '2026-12-29T08:00:00Z',
          expires_at: '2027-01-28T08:00:00Z',
          status: 'active',
        },
      ],
      invitees: [],
    })

    const wrapper = mount(AffiliateView, {
      global: {
        plugins: [i18n],
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          Icon: true,
        },
      },
    })
    await flushPromises()

    expect(wrapper.find('[data-testid="affiliate-rebate-balance-card"]').text()).toContain('$8.0000')
    expect(wrapper.find('[data-testid="affiliate-rebate-breakdown"]').text()).toContain('首充赠金')
    expect(wrapper.find('[data-testid="affiliate-batch-table"]').text()).toContain('新人首充赠金')
    expect(wrapper.find('[data-testid="affiliate-tier-progress"]').exists()).toBe(false)
  })

  it('keeps rebate wallet, clawback debt banner, and batch table visible when affiliate_enabled is false and user has rebate debt', async () => {
    const appStore = useAppStore()
    appStore.cachedPublicSettings = { affiliate_enabled: false } as any
    vi.mocked(userAPI.getAffiliateDetail).mockResolvedValue({
      user_id: 1,
      aff_code: 'INV123',
      balance: 10,
      rebate_balance: 0,
      rebate_frozen_balance: 0,
      rebate_debt_amount: 2.5,
      rebate_validity_days: 60,
      aff_count: 0,
      aff_quota: 0,
      aff_frozen_quota: 0,
      aff_history_quota: 0,
      effective_rebate_rate_percent: 3,
      batches: [],
      invitees: [],
    })

    const wrapper = mount(AffiliateView, {
      global: {
        plugins: [i18n],
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          Icon: true,
        },
      },
    })
    await flushPromises()

    expect(wrapper.find('[data-testid="affiliate-rebate-balance-card"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="affiliate-debt-banner"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="affiliate-batch-table"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="affiliate-tier-progress"]').exists()).toBe(false)
  })

  it('suppresses misleading global current-tier badge when user has a custom rebate rate', async () => {
    vi.mocked(userAPI.getAffiliateDetail).mockResolvedValue({
      user_id: 1,
      aff_code: 'INV123',
      balance: 25.5,
      rebate_balance: 12.25,
      rebate_frozen_balance: 0,
      rebate_debt_amount: 0,
      rebate_validity_days: 60,
      rebate_unlimited: true,
      rebate_rate_custom: true,
      aff_count: 8,
      qualified_invite_count: 6,
      tier_qualification: 'paid',
      aff_quota: 12.25,
      aff_frozen_quota: 0,
      aff_history_quota: 12.25,
      effective_rebate_rate_percent: 12,
      tiers: [
        { min_invites: 1, max_invites: 5, rate_percent: 3 },
        { min_invites: 6, max_invites: 20, rate_percent: 5 },
        { min_invites: 21, max_invites: null, rate_percent: 7 },
      ],
      next_tier: null,
      batches: [],
      invitees: [],
    })

    const wrapper = mount(AffiliateView, {
      global: {
        plugins: [i18n],
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          Icon: true,
        },
      },
    })
    await flushPromises()

    const tierProgress = wrapper.get('[data-testid="affiliate-tier-progress"]')
    expect(tierProgress.text()).toContain('12%')
    expect(tierProgress.text()).not.toContain('当前档位')
  })
})
