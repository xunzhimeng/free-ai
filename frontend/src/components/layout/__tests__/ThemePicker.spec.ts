import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { beforeEach, describe, expect, it } from 'vitest'
import ThemePicker from '../ThemePicker.vue'
import { applySiteTheme, DEFAULT_SITE_THEME, resetPersonalPreferences } from '@/composables/useSiteTheme'

describe('ThemePicker', () => {
  beforeEach(() => {
    localStorage.clear()
    resetPersonalPreferences()
    applySiteTheme(DEFAULT_SITE_THEME, { colorMode: true })
  })
  it('opens by keyboard, saves selections, restores defaults and returns Escape focus', async () => {
    const wrapper = mount(ThemePicker, { attachTo: document.body, global: { plugins: [createI18n({ legacy: false, locale: 'zh' })] } })
    const trigger = wrapper.get('button')
    await trigger.trigger('click')
    await wrapper.get('input[value="orange"]').setValue(true)
    expect(localStorage.getItem('site-theme-preset')).toBe('orange')
    const modes = wrapper.findAll('input[name="customer-mode"]')
    await modes[2].setValue(true)
    expect(localStorage.getItem('theme')).toBe('dark')
    await modes[0].setValue(true)
    expect(localStorage.getItem('theme')).toBeNull()
    await wrapper.get('input[name="customer-preset"]').setValue(true)
    expect(localStorage.getItem('site-theme-preset')).toBeNull()

    await wrapper.get('input[name="customer-glass"][value="subtle"]').setValue(true)
    expect(localStorage.getItem('site-theme-glass')).toBe('subtle')
    expect(document.documentElement.dataset.glass).toBe('subtle')

    await wrapper.get('input[name="customer-density"][value="compact"]').setValue(true)
    expect(localStorage.getItem('site-theme-density')).toBe('compact')
    expect(document.documentElement.dataset.density).toBe('compact')

    await wrapper.get('input[name="customer-radius"][value="0.5"]').setValue(true)
    expect(localStorage.getItem('site-theme-radius')).toBe('0.5')

    await wrapper.get('[data-testid="theme-reset-btn"]').trigger('click')
    expect(localStorage.getItem('site-theme-glass')).toBeNull()
    expect(localStorage.getItem('site-theme-density')).toBeNull()
    expect(localStorage.getItem('site-theme-radius')).toBeNull()

    await wrapper.trigger('keydown', { key: 'Escape' })
    expect(trigger.attributes('aria-expanded')).toBe('false')
    expect(document.activeElement).toBe(trigger.element)
    wrapper.unmount()
  })
})
