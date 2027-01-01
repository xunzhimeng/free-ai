import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import { RouterView } from 'vue-router'
import router from '@/router'

const state = vi.hoisted(() => ({ auth: {} as Record<string, unknown>, refresh: vi.fn() }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => state.auth }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ siteName: 'Test', publicSettingsLoaded: true, cachedPublicSettings: {} }) }))
vi.mock('@/stores/adminSettings', () => ({ useAdminSettingsStore: () => ({ customMenuItems: [] }) }))
vi.mock('@/stores/adminCompliance', () => ({ useAdminComplianceStore: () => ({ initialized: true }) }))
vi.mock('@/composables/useNavigationLoading', () => ({ useNavigationLoadingState: () => ({ startNavigation: vi.fn(), endNavigation: vi.fn() }) }))
vi.mock('@/composables/useRoutePrefetch', () => ({ useRoutePrefetch: () => ({ triggerPrefetch: vi.fn() }) }))
vi.mock('@/views/admin/spending/SpendingView.vue', () => ({ default: { template: '<main>Spending</main>' } }))
vi.mock('@/views/auth/LoginView.vue', () => ({ default: { template: '<main>Login</main>' } }))
vi.mock('@/views/user/DashboardView.vue', () => ({ default: { template: '<main>Home</main>' } }))

const target = '/admin/spending?user_id=7&platform=openai'
beforeEach(async () => {
  vi.stubGlobal('scrollTo', vi.fn())
  state.refresh.mockReset().mockResolvedValue({ role: 'admin' })
  state.auth = reactive({ checkAuth: vi.fn(), refreshUser: state.refresh, isAuthenticated: true, isAdmin: false, isObserver: false, user: { id: 1 } })
  await router.push('/dashboard')
})
afterEach(() => vi.unstubAllGlobals())

describe('spending dashboard access', () => {
  it.each(['anonymous', 'user', 'observer'])('blocks %s on a direct link', async role => {
    state.auth.isAuthenticated = role !== 'anonymous'
    state.auth.isObserver = role === 'observer'
    state.auth.canManageAccounts = role === 'observer'
    await router.push(target)
    expect(router.currentRoute.value.path).toBe(role === 'anonymous' ? '/login' : '/dashboard')
    expect(state.refresh).not.toHaveBeenCalled()
  })
  it('rejects a cached admin after downgrade or failed verification', async () => {
    state.auth.isAdmin = true
    state.refresh.mockResolvedValueOnce({ role: 'user' }).mockRejectedValueOnce(new Error('offline'))
    for (let i = 0; i < 2; i++) {
      await router.push(target)
      expect(router.currentRoute.value.path).toBe('/dashboard')
    }
  })
  it('checks the administrator once per entry and unmounts on loss of role', async () => {
    state.auth.isAdmin = true
    await router.push(target)
    const wrapper = mount(RouterView, { global: { plugins: [router] } })
    try {
      expect(wrapper.text()).toBe('Spending')
      await router.replace('/admin/spending?user_id=9')
      expect(state.refresh).toHaveBeenCalledTimes(1)
      state.auth.isAdmin = false
      await flushPromises()
      expect(router.currentRoute.value.path).toBe('/dashboard')
      expect(wrapper.text()).not.toContain('Spending')
    } finally { wrapper.unmount() }
  })
})
