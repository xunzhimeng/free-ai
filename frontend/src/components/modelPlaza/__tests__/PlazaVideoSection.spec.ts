import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import { createPinia } from 'pinia'
import ModelPlazaContent from '../ModelPlazaContent.vue'
import PlazaVideoSection from '../PlazaVideoSection.vue'
import type { ModelPlazaResponse, VideoPlazaCatalog } from '@/api/modelPlaza'
import { defaultPlazaCurrencySettings } from '@/utils/plazaCurrency'
import zh from '@/i18n/locales/zh/dashboard'
import en from '@/i18n/locales/en/dashboard'

vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ isAuthenticated: false }) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ cachedPublicSettings: { api_base_url: 'https://ai.example.com' } }) }))

const catalog: VideoPlazaCatalog = {
  group_id: 30,
  group_name: 'Video Group',
  is_exclusive: false,
  models: [
    {
      id: 'alpha-sec',
      name: 'Alpha Second',
      family: 'Alpha',
      capabilities: ['text-to-video'],
      billing_unit: 'second',
      resolutions: ['720p'],
      prices: [{ mode: 'text-to-video', resolution: '720p', amount: '0.50', unit: 'second' }],
      charge_reference_duration: false
    },
    {
      id: 'beta-gen',
      name: 'Beta Generation',
      family: 'Beta',
      capabilities: ['image-to-video'],
      billing_unit: 'generation',
      resolutions: ['1080p'],
      prices: [{ mode: 'image-to-video', resolution: '1080p', amount: '2.00', unit: 'generation' }],
      charge_reference_duration: false
    }
  ]
}

describe('PlazaVideoSection & ModelPlazaContent modality switcher', () => {
  it('hides modality switcher when video_catalog is missing or empty', () => {
    const resp: ModelPlazaResponse = { description: '', groups: [] }
    const wrapper = mount(ModelPlazaContent, {
      props: { response: resp, loading: false },
      global: {
        plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh, en } })],
        stubs: { PlazaGroupSection: true, PlazaFilterBar: true, Icon: true }
      }
    })
    expect(wrapper.find('[data-testid="plaza-modality-switcher"]').exists()).toBe(false)
  })

  it('honors ?tab=video and filters video models by billing unit and search', async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/model-plaza', component: { template: '<div />' } }]
    })
    await router.push('/model-plaza?tab=video')
    await router.isReady()

    const resp: ModelPlazaResponse = {
      description: '',
      usd_to_cny_rate: 7,
      currency: { ...defaultPlazaCurrencySettings(), customer_currency: 'CNY', wallet_currency: 'CNY' },
      groups: [],
      video_catalog: catalog
    }

    const wrapper = mount(ModelPlazaContent, {
      props: { response: resp, loading: false },
      global: {
        plugins: [createPinia(), router, createI18n({ legacy: false, locale: 'zh', messages: { zh, en } })],
        stubs: { PlazaGroupSection: true, PlazaFilterBar: true, Icon: true }
      }
    })

    expect(wrapper.find('[data-testid="plaza-modality-switcher"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="video-model-card-alpha-sec"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="video-model-card-beta-gen"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="video-model-card-alpha-sec"]').text()).toContain('¥0.50')

    await wrapper.get('[data-testid="video-billing-generation"]').trigger('click')
    expect(wrapper.find('[data-testid="video-model-card-alpha-sec"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="video-model-card-beta-gen"]').exists()).toBe(true)
  })

  it('emits select when clicking a video card', async () => {
    const wrapper = mount(PlazaVideoSection, {
      props: { catalog },
      global: {
        plugins: [createI18n({ legacy: false, locale: 'en', messages: { en, zh } })],
        stubs: { Icon: true }
      }
    })
    await wrapper.get('[data-testid="video-model-card-alpha-sec"]').trigger('click')
    expect(wrapper.emitted('select')?.[0]).toEqual([catalog.models[0]])
  })
})
