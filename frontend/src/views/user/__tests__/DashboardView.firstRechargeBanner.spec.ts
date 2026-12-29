import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, shallowMount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { reactive } from 'vue'
import DashboardView from '../DashboardView.vue'
import { useAppStore } from '@/stores/app'

const authState = reactive({
  token: 'tok',
  isAuthenticated: true,
  isSimpleMode: false,
  user: null as any,
  refreshUser: vi.fn().mockResolvedValue(null),
})

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => authState,
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key, locale: { value: 'zh' } }),
  }
})

vi.mock('@/api/usage', () => ({
  usageAPI: {
    getDashboardTrend: vi.fn().mockResolvedValue({ trend: [] }),
    getDashboardModels: vi.fn().mockResolvedValue({ models: [] }),
    query: vi.fn().mockResolvedValue({ items: [] }),
  },
}))

vi.mock('@/api/user', () => ({
  getMyPlatformQuotas: vi.fn().mockResolvedValue({ platform_quotas: [] }),
}))

vi.mock('@/composables/useCustomerSummary', () => ({
  useCustomerSummary: () => ({
    stats: { value: null },
    loading: { value: false },
    error: { value: null },
    refresh: vi.fn(),
  }),
}))

function mountDashboard() {
  return shallowMount(DashboardView, {
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        FirstRechargePromoBanner: {
          name: 'FirstRechargePromoBanner',
          template: '<div data-testid="first-recharge-banner-stub" />',
        },
      },
    },
  })
}

const eligiblePromo = {
  eligible: true,
  expires_at: new Date(Date.now() + 3600_000).toISOString(),
  server_time: new Date().toISOString(),
  max_percent: 10,
  validity_days: 30,
}

describe('DashboardView first-recharge banner gating', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
    authState.token = 'tok'
    authState.isAuthenticated = true
    authState.isSimpleMode = false
    authState.user = {
      id: 1,
      email: 'new@example.com',
      username: 'newuser',
      role: 'user',
      balance: 0,
      subsite_id: null,
      first_recharge_promo: eligiblePromo,
    } as any
    const appStore = useAppStore()
    appStore.cachedPublicSettings = {
      payment_enabled: true,
      payment_balance_disabled: false,
      subsite_id: null,
    } as any
  })

  it('shows first-recharge banner for eligible main-site user when payment and balance recharge are enabled', async () => {
    const wrapper = mountDashboard()
    await flushPromises()
    expect(wrapper.find('[data-testid="first-recharge-banner-stub"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('hides first-recharge banner when payment_enabled is false', async () => {
    const appStore = useAppStore()
    appStore.cachedPublicSettings = {
      payment_enabled: false,
      payment_balance_disabled: false,
    } as any
    const wrapper = mountDashboard()
    await flushPromises()
    expect(wrapper.find('[data-testid="first-recharge-banner-stub"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('hides first-recharge banner when payment_balance_disabled is true', async () => {
    const appStore = useAppStore()
    appStore.cachedPublicSettings = {
      payment_enabled: true,
      payment_balance_disabled: true,
    } as any
    const wrapper = mountDashboard()
    await flushPromises()
    expect(wrapper.find('[data-testid="first-recharge-banner-stub"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('shows first-recharge banner for eligible subsite users when inherited online recharge is enabled', async () => {
    authState.user = { ...authState.user!, subsite_id: 7 } as any
    const appStore = useAppStore()
    appStore.cachedPublicSettings = {
      payment_enabled: true,
      payment_balance_disabled: false,
      subsite_id: 7,
    } as any
    const wrapper = mountDashboard()
    await flushPromises()
    expect(wrapper.find('[data-testid="first-recharge-banner-stub"]').exists()).toBe(true)
    wrapper.unmount()

    // Disabling balance recharge hides the banner on subsites too.
    appStore.cachedPublicSettings = {
      payment_enabled: true,
      payment_balance_disabled: true,
      subsite_id: 7,
    } as any
    const wrapper2 = mountDashboard()
    await flushPromises()
    expect(wrapper2.find('[data-testid="first-recharge-banner-stub"]').exists()).toBe(false)
    wrapper2.unmount()

    // Disabling payment hides the banner on subsites too.
    appStore.cachedPublicSettings = {
      payment_enabled: false,
      payment_balance_disabled: false,
      subsite_id: 7,
    } as any
    const wrapper3 = mountDashboard()
    await flushPromises()
    expect(wrapper3.find('[data-testid="first-recharge-banner-stub"]').exists()).toBe(false)
    wrapper3.unmount()
  })

  it('hides first-recharge banner in simple mode', async () => {
    authState.isSimpleMode = true
    const wrapper = mountDashboard()
    await flushPromises()
    expect(wrapper.find('[data-testid="first-recharge-banner-stub"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('waits for public settings before showing banner so payment-disabled sites never flash', async () => {
    const appStore = useAppStore()
    appStore.cachedPublicSettings = null
    appStore.publicSettingsLoaded = false

    const wrapper = mountDashboard()
    await flushPromises()
    expect(wrapper.find('[data-testid="first-recharge-banner-stub"]').exists()).toBe(false)

    // Arriving with payment_balance_disabled keeps banner hidden
    appStore.cachedPublicSettings = {
      payment_enabled: true,
      payment_balance_disabled: true,
    } as any
    await flushPromises()
    expect(wrapper.find('[data-testid="first-recharge-banner-stub"]').exists()).toBe(false)

    // Arriving with payment enabled & balance enabled reveals banner
    appStore.cachedPublicSettings = {
      payment_enabled: true,
      payment_balance_disabled: false,
    } as any
    await flushPromises()
    expect(wrapper.find('[data-testid="first-recharge-banner-stub"]').exists()).toBe(true)
    wrapper.unmount()
  })
})
