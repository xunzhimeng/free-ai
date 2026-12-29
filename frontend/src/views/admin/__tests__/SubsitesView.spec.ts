import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, shallowMount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import SubsitesView from '../SubsitesView.vue'
import { useAppStore } from '@/stores/app'
import { clearAdminSiteScope } from '@/utils/adminSiteScope'

const { getSettings, listSubsites, getAllGroups } = vi.hoisted(() => ({
  getSettings: vi.fn(),
  listSubsites: vi.fn(),
  getAllGroups: vi.fn(),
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
      create: vi.fn(),
      update: vi.fn(),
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
    domains: [],
    group_count: 1,
    customer_count: 2,
  },
  {
    id: 2,
    site_name: 'Beta Site',
    site_subtitle: 'Beta',
    status: 'active',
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
})
