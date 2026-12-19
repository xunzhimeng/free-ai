import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'

import HomeView from '../HomeView.vue'

const { appStore, authStore, getModelPlaza } = vi.hoisted(() => ({
  appStore: {
    cachedPublicSettings: {} as Record<string, unknown>,
    siteName: 'Fallback site',
    siteLogo: '',
    docUrl: '',
    publicSettingsLoaded: true,
    fetchPublicSettings: vi.fn(),
  },
  authStore: {
    isAuthenticated: false,
    isAdmin: false,
    user: null as { email?: string } | null,
    checkAuth: vi.fn(),
  },
  getModelPlaza: vi.fn(),
}))

vi.mock('@/api/modelPlaza', () => ({
  getModelPlaza,
}))

vi.mock('@/stores', () => ({
  useAppStore: () => appStore,
  useAuthStore: () => authStore,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => appStore,
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

function mountHome(settings: Record<string, unknown> = {}) {
  appStore.cachedPublicSettings = {
    site_name: 'Test site',
    site_subtitle: 'Test subtitle',
    ...settings,
  }

  return mount(HomeView, {
    global: {
      stubs: {
        RouterLink: RouterLinkStub,
        LocaleSwitcher: { template: '<div data-testid="locale-switcher" />' },
        Icon: { template: '<span data-testid="icon" />' },
      },
    },
  })
}

function compactDestination(wrapper: ReturnType<typeof mountHome>) {
  return wrapper.get('[data-testid="compact-home"]').findComponent(RouterLinkStub).props('to')
}

function modelPlazaDestination(wrapper: ReturnType<typeof mountHome>) {
  return wrapper
    .findAllComponents(RouterLinkStub)
    .find((link) => link.props('to') === '/model-plaza')
    ?.props('to')
}

describe('HomeView compact mode', () => {
  beforeEach(() => {
    authStore.isAuthenticated = false
    authStore.isAdmin = false
    authStore.user = null
    authStore.checkAuth.mockClear()
    appStore.fetchPublicSettings.mockClear()
    getModelPlaza.mockReset().mockResolvedValue({ description: '', groups: [] })
    localStorage.clear()
    vi.spyOn(window, 'matchMedia').mockReturnValue({ matches: false } as MediaQueryList)
  })

  it('renders custom HTML ahead of compact mode', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      home_content: '<section id="custom-home">Custom home</section>',
    })

    expect(wrapper.get('#custom-home').text()).toBe('Custom home')
    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
  })

  it('renders custom URL content ahead of compact mode', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      home_content: ' https://example.com/home ',
    })

    expect(wrapper.get('iframe').attributes('src')).toBe('https://example.com/home')
    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
  })

  it('treats whitespace-only custom content as empty and selects compact mode', () => {
    const wrapper = mountHome({ compact_home_enabled: true, home_content: ' \n\t ' })

    expect(wrapper.get('[data-testid="compact-home"]').text()).toContain('Test site')
  })

  it.each([undefined, false])('selects the default home when compact mode is %s', (enabled) => {
    const settings = enabled === undefined ? {} : { compact_home_enabled: enabled }
    const wrapper = mountHome(settings)

    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="hero-protocol-card"]').exists()).toBe(true)
  })

  it('toggles hero dual-protocol preview between LLM and Video without hardcoding stale families', async () => {
    const wrapper = mountHome({
      model_plaza_enabled: false,
      model_plaza_require_auth: false,
    })
    await flushPromises()

    expect(getModelPlaza).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="hero-protocol-card"]').text()).toContain('/v1/messages')
    expect(wrapper.text()).toContain('home.ecosystem.capText')

    await wrapper.get('[data-testid="hero-protocol-video"]').trigger('click')
    expect(wrapper.get('[data-testid="hero-protocol-card"]').text()).toContain('/v1/videos')
    expect(wrapper.get('[data-testid="hero-protocol-card"]').text()).toContain('<video-model-id>')
  })

  it('skips getModelPlaza when sign-in is required for anonymous visitors', async () => {
    mountHome({
      model_plaza_enabled: true,
      model_plaza_require_auth: true,
    })
    await flushPromises()
    expect(getModelPlaza).not.toHaveBeenCalled()
  })

  it('renders live video families and sample model ID from getModelPlaza when public', async () => {
    getModelPlaza.mockResolvedValue({
      description: '',
      groups: [{ id: 1, name: 'Default', description: '', platform: 'openai', subscription_type: 'standard', rate_multiplier: 1, peak_rate_enabled: false, peak_start: '', peak_end: '', peak_rate_multiplier: 1, is_exclusive: false, image_rate_independent: false, image_rate_multiplier: 1, video_rate_independent: false, video_rate_multiplier: 1, long_context_pricing_enabled: false, models: [] }],
      video_catalog: {
        group_id: 30,
        group_name: 'Video Group',
        is_exclusive: false,
        models: [
          { id: 'live-gen-v9', name: 'Live Gen V9', family: 'LiveFamily', capabilities: ['text-to-video'], billing_unit: 'second', resolutions: ['1080p'], prices: [], charge_reference_duration: false }
        ]
      }
    })
    const wrapper = mountHome({
      model_plaza_enabled: true,
      model_plaza_require_auth: false,
    })
    await flushPromises()

    expect(getModelPlaza).toHaveBeenCalledOnce()
    expect(wrapper.get('[data-testid="home-live-stats"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('LiveFamily')
    await wrapper.get('[data-testid="hero-protocol-video"]').trigger('click')
    expect(wrapper.get('[data-testid="hero-protocol-card"]').text()).toContain('live-gen-v9')
    expect(wrapper.get('[data-testid="home-video-plaza-link"]').props('to')).toBe('/model-plaza?tab=video')
  })

  it('shows live stat skeleton pills while getModelPlaza is pending and hides them after resolve', async () => {
    let resolvePlaza: (value: unknown) => void = () => {}
    getModelPlaza.mockImplementation(
      () =>
        new Promise((resolve) => {
          resolvePlaza = resolve
        }),
    )
    const wrapper = mountHome({
      model_plaza_enabled: true,
      model_plaza_require_auth: false,
    })
    await flushPromises()

    expect(wrapper.find('[data-testid="home-live-stats-skeleton"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="home-live-stats"]').exists()).toBe(false)

    resolvePlaza({ description: '', groups: [] })
    await flushPromises()

    expect(wrapper.find('[data-testid="home-live-stats-skeleton"]').exists()).toBe(false)
  })

  it('links unauthenticated visitors to login', () => {
    expect(compactDestination(mountHome({ compact_home_enabled: true }))).toBe('/login')
  })

  it('links authenticated users to their dashboard', () => {
    authStore.isAuthenticated = true

    expect(compactDestination(mountHome({ compact_home_enabled: true }))).toBe('/dashboard')
  })

  it('links administrators to the admin dashboard', () => {
    authStore.isAuthenticated = true
    authStore.isAdmin = true

    const wrapper = mountHome({ compact_home_enabled: true })
    expect(compactDestination(wrapper)).toBe('/admin/dashboard')
    expect(authStore.checkAuth).toHaveBeenCalledOnce()
    expect(appStore.fetchPublicSettings).not.toHaveBeenCalled()
  })

  it('shows the model plaza link to anonymous visitors when public access is enabled', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: false,
    })

    expect(modelPlazaDestination(wrapper)).toBe('/model-plaza')
  })

  it('hides the model plaza link from anonymous visitors when sign-in is required', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: true,
    })

    expect(modelPlazaDestination(wrapper)).toBeUndefined()
  })

  it('shows the model plaza link to authenticated visitors when sign-in is required', () => {
    authStore.isAuthenticated = true

    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: true,
    })

    expect(modelPlazaDestination(wrapper)).toBe('/model-plaza')
  })

  it('shows the model plaza link in the default home header', () => {
    const wrapper = mountHome({
      model_plaza_enabled: true,
      model_plaza_require_auth: false,
    })

    expect(modelPlazaDestination(wrapper)).toBe('/model-plaza')
  })

  it('hides the model plaza link when the feature is disabled', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: false,
      model_plaza_require_auth: false,
    })

    expect(modelPlazaDestination(wrapper)).toBeUndefined()
  })
})
