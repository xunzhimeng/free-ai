import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import KeyFastAndModelFilter from '../KeyFastAndModelFilter.vue'

const { getGroupModels } = vi.hoisted(() => ({
  getGroupModels: vi.fn()
}))

vi.mock('@/api/keys', () => ({
  getGroupModels
}))

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string, params?: Record<string, unknown>) =>
      params ? `${key}:${JSON.stringify(params)}` : key
  })
}))

enableAutoUnmount(afterEach)

describe('KeyFastAndModelFilter', () => {
  beforeEach(() => {
    getGroupModels.mockReset()
    getGroupModels.mockResolvedValue({
      models: ['gpt-5.4', 'gpt-6.2-sol', 'gpt-6.2-astra', 'gpt-6.3-astra'],
      by_group: { '1': ['gpt-5.4', 'gpt-6.2-sol', 'gpt-6.2-astra', 'gpt-6.3-astra'] }
    })
  })

  it('toggles OpenAI Fast and UltraFast switches and filters models by selected group', async () => {
    const wrapper = mount(KeyFastAndModelFilter, {
      props: {
        groupIds: [1],
        platforms: ['openai'],
        forceOpenaiFast: false,
        forceOpenaiUltrafast: false,
        deniedModels: []
      }
    })
    await flushPromises()

    expect(getGroupModels).toHaveBeenCalledWith([1])
    expect(wrapper.find('[data-test="key-fast-tier-section"]').exists()).toBe(true)

    await wrapper.get('[data-test="key-force-openai-fast"]').trigger('click')
    expect(wrapper.emitted('update:forceOpenaiFast')).toEqual([[true]])

    await wrapper.get('[data-test="key-force-openai-ultrafast"]').trigger('click')
    expect(wrapper.emitted('update:forceOpenaiUltrafast')).toEqual([[true]])

    // Click a single group model chip to disable it
    await wrapper.get('[data-test="key-group-model-chip-gpt-6.2-astra"]').trigger('click')
    expect(wrapper.emitted('update:deniedModels')?.[0]).toEqual([['gpt-6.2-astra']])

    // Type "astra" and click wildcard block "*astra*"
    await wrapper.get('[data-test="key-model-filter-search"]').setValue('astra')
    await wrapper.get('[data-test="key-model-wildcard-deny"]').trigger('click')
    expect(wrapper.emitted('update:deniedModels')?.[1]).toEqual([['*astra*']])

    // When deniedModels has *astra*, both astra chips show as blocked
    await wrapper.setProps({ deniedModels: ['*astra*'] })
    expect(wrapper.get('[data-test="key-group-model-chip-gpt-6.2-astra"]').text()).toContain('✕')
    expect(wrapper.get('[data-test="key-group-model-chip-gpt-6.3-astra"]').text()).toContain('✕')
    expect(wrapper.get('[data-test="key-group-model-chip-gpt-6.2-sol"]').text()).toContain('✓')
  })

  it('hides OpenAI Fast controls on non-OpenAI groups unless already enabled', async () => {
    const wrapper = mount(KeyFastAndModelFilter, {
      props: {
        groupIds: [2],
        platforms: ['anthropic'],
        forceOpenaiFast: false,
        forceOpenaiUltrafast: false,
        deniedModels: []
      }
    })
    await flushPromises()
    expect(wrapper.find('[data-test="key-fast-tier-section"]').exists()).toBe(false)
  })
})
