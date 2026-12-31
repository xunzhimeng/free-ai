import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, shallowMount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import SubsitesView from '../SubsitesView.vue'
import { useAppStore } from '@/stores/app'
import { clearAdminSiteScope } from '@/utils/adminSiteScope'

const { getSettings, listSubsites, getAllGroups, createSubsite, updateSubsiteBrand } = vi.hoisted(() => ({
  getSettings: vi.fn(),
  listSubsites: vi.fn(),
  getAllGroups: vi.fn(),
  createSubsite: vi.fn(),
  updateSubsiteBrand: vi.fn(),
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

vi.mock('@/api/admin', () => ({
  adminAPI: {
    subsites: {
      getSettings,
      list: listSubsites,
      saveSettings: vi.fn(),
      create: createSubsite,
      updateBrand: updateSubsiteBrand,
      listDomains: vi.fn(),
      addDomain: vi.fn(),
      removeDomain: vi.fn(),
      listGroups: vi.fn(),
      addGroup: vi.fn(),
      removeGroup: vi.fn(),
      listCustomers: vi.fn(),
    },
    groups: {
      getAll: getAllGroups,
    },
  },
}))

const sampleSubsites = [
  {
    id: 1,
    site_name: 'Alpha Site',
    site_subtitle: 'Alpha',
    status: 'active',
    payment_enabled: true,
    custom_menus_enabled: true,
    domains: [],
    group_count: 1,
    customer_count: 2,
  },
  {
    id: 2,
    site_name: 'Beta Site',
    site_subtitle: 'Beta',
    status: 'active',
    payment_enabled: false,
    custom_menus_enabled: false,
    domains: [],
    group_count: 0,
    customer_count: 0,
  },
]

describe('SubsitesView adminSiteScope filtering', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    sessionStorage.clear()
    clearAdminSiteScope()
    vi.clearAllMocks()
    getSettings.mockResolvedValue({ teams_enabled: true, subsites_enabled: true })
    listSubsites.mockResolvedValue(sampleSubsites)
    getAllGroups.mockResolvedValue([])
  })

  it('returns empty list instead of falling back to all subsites when numeric adminSiteScope has no match', async () => {
    const appStore = useAppStore()
    appStore.setAdminSiteScope(999)

    const wrapper = shallowMount(SubsitesView, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          Toggle: true,
          Icon: true,
        },
      },
    })
    await flushPromises()

    expect(wrapper.text()).toContain('admin.subsites.scopedNotice')
    expect(wrapper.text()).toContain('admin.subsites.empty')
    expect(wrapper.text()).not.toContain('Alpha Site')
    expect(wrapper.text()).not.toContain('Beta Site')

    // Switching to an existing subsite shows only that subsite
    appStore.setAdminSiteScope(2)
    await flushPromises()
    expect(wrapper.text()).not.toContain('Alpha Site')
    expect(wrapper.text()).toContain('Beta Site')

    // Switching back to all shows both
    appStore.setAdminSiteScope('all')
    await flushPromises()
    expect(wrapper.text()).toContain('Alpha Site')
    expect(wrapper.text()).toContain('Beta Site')

    wrapper.unmount()
  })

  it('displays disabled badges and saves payment_enabled and custom_menus_enabled toggles', async () => {
    updateSubsiteBrand.mockResolvedValue(undefined)
    const wrapper = shallowMount(SubsitesView, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          BaseDialog: {
            props: ['show'],
            template: '<div v-if="show"><slot /><slot name="footer" /></div>',
          },
          Toggle: {
            props: ['modelValue'],
            emits: ['update:modelValue'],
            template: '<input type="checkbox" :checked="modelValue" @change="$emit(\'update:modelValue\', !modelValue)" />',
          },
          ImageUpload: true,
          Icon: true,
        },
      },
    })
    await flushPromises()

    // Beta Site has both switches disabled, Alpha Site has both enabled.
    expect(wrapper.findAll('[data-testid="subsite-payment-disabled-badge"]')).toHaveLength(1)
    expect(wrapper.findAll('[data-testid="subsite-custom-menus-disabled-badge"]')).toHaveLength(1)

    // Open Edit Brand dialog on Alpha Site and turn off payment_enabled while keeping custom_menus_enabled on.
    const editButtons = wrapper.findAll('button').filter(btn => btn.text() === 'admin.subsites.editBrand')
    expect(editButtons.length).toBeGreaterThanOrEqual(2)
    await editButtons[0].trigger('click')
    await flushPromises()

    const payToggle = wrapper.get('[data-testid="subsite-payment-toggle"]')
    const menuToggle = wrapper.get('[data-testid="subsite-custom-menus-toggle"]')
    expect((payToggle.element as HTMLInputElement).checked).toBe(true)
    expect((menuToggle.element as HTMLInputElement).checked).toBe(true)

    await payToggle.trigger('change')
    const saveBtn = wrapper.findAll('button').find(btn => btn.text() === 'common.save')
    expect(saveBtn).toBeTruthy()
    await saveBtn!.trigger('click')
    await flushPromises()

    expect(updateSubsiteBrand).toHaveBeenCalledWith(1, expect.objectContaining({
      site_name: 'Alpha Site',
      payment_enabled: false,
      custom_menus_enabled: true,
    }))

    wrapper.unmount()
  })
})
