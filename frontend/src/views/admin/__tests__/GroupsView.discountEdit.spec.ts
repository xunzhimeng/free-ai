import { createPinia, setActivePinia } from 'pinia'
import { defineComponent } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import type { AdminGroup } from '@/types'
import GroupsView from '@/views/admin/GroupsView.vue'
import { resetServerClock } from '@/utils/serverClock'

const mocks = vi.hoisted(() => ({
  listGroups: vi.fn(),
  getAntiDistillation: vi.fn(),
  saveAntiDistillation: vi.fn(),
  createGroup: vi.fn(),
  updateGroup: vi.fn(),
  clearDiscount: vi.fn(),
  getModelAllowlistCandidates: vi.fn(),
  getUsageSummary: vi.fn(),
  getCapacitySummary: vi.fn(),
  getLiveCapability: vi.fn(),
  showSuccess: vi.fn(),
  showError: vi.fn(),
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    groups: {
      list: mocks.listGroups,
      getAntiDistillation: mocks.getAntiDistillation,
      saveAntiDistillation: mocks.saveAntiDistillation,
      create: mocks.createGroup,
      update: mocks.updateGroup,
      clearDiscount: mocks.clearDiscount,
      getModelAllowlistCandidates: mocks.getModelAllowlistCandidates,
      getUsageSummary: mocks.getUsageSummary,
      getCapacitySummary: mocks.getCapacitySummary,
      getLiveCapability: mocks.getLiveCapability,
      getAll: vi.fn().mockResolvedValue([]),
      duplicate: vi.fn(),
      delete: vi.fn(),
      updateSortOrder: vi.fn(),
    },
    accounts: { list: vi.fn(), getById: vi.fn() },
  },
}))
vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showSuccess: mocks.showSuccess, showError: mocks.showError }),
}))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ isSimpleMode: false }) }))
vi.mock('@/stores/onboarding', () => ({
  useOnboardingStore: () => ({ isCurrentStep: vi.fn(() => false), nextStep: vi.fn() }),
}))
vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key, locale: { value: 'zh' } }) }
})

const expiredDiscountGroup = {
  id: 99,
  name: 'Expired Flash Group',
  description: 'old desc',
  platform: 'openai',
  rate_multiplier: 1,
  rpm_limit: 0,
  is_exclusive: false,
  status: 'active',
  subscription_type: 'standard',
  daily_limit_usd: null,
  weekly_limit_usd: null,
  monthly_limit_usd: null,
  allow_image_generation: false,
  allow_batch_image_generation: false,
  peak_rate_enabled: false,
  peak_start: '',
  peak_end: '',
  peak_rate_multiplier: 1,
  discount_enabled: true,
  discount_rate_multiplier: 0.6,
  discount_starts_at: '2026-12-28T00:00:00Z',
  discount_expires_at: '2026-12-29T09:00:00Z',
  server_time: '2026-12-29T10:00:00Z',
  claude_code_only: false,
  fallback_group_id: null,
  fallback_group_id_on_invalid_request: null,
  allow_messages_dispatch: false,
  require_oauth_only: false,
  require_privacy_set: false,
  force_openai_fast: false,
  free_openai_fast: false,
  free_openai_ultrafast: false,
  stream_only: false,
  model_routing: null,
  model_routing_enabled: false,
  mcp_xml_inject: true,
  supported_model_scopes: [],
  account_count: 1,
  active_account_count: 1,
  rate_limited_account_count: 0,
  sort_order: 10,
  created_at: '2026-09-24T00:00:00Z',
  updated_at: '2026-09-24T00:00:00Z',
} as unknown as AdminGroup

const DataTableStub = defineComponent({
  props: { data: { type: Array, default: () => [] } },
  template: `<div><div v-for="row in data" :key="row.id" :data-testid="'group-row-' + row.id">
    <slot name="cell-name" :value="row.name" :row="row" /><slot name="cell-actions" :row="row" />
  </div></div>`,
})

function mountView() {
  return mount(GroupsView, {
    global: {
      stubs: {
        AppLayout: defineComponent({ template: '<main><slot /></main>' }),
        TablePageLayout: defineComponent({
          template: '<section><slot name="filters" /><slot name="table" /><slot name="pagination" /></section>',
        }),
        DataTable: DataTableStub,
        BaseDialog: defineComponent({
          props: { show: Boolean },
          template: '<div v-if="show"><slot /><slot name="footer" /></div>',
        }),
        Pagination: true,
        ConfirmDialog: true,
        EmptyState: true,
        Select: true,
        PlatformIcon: true,
        Icon: true,
        GroupCapacityBadge: true,
        GroupRateMultipliersModal: true,
        GroupRPMOverridesModal: true,
        VueDraggable: true,
      },
    },
  })
}

const buttonByText = (wrapper: ReturnType<typeof mountView>, text: string) =>
  wrapper.findAll('button').find((button) => button.text() === text)

describe('GroupsView timed-discount edit & validation behavior', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-12-29T10:00:00.000Z'))
    resetServerClock()
    setActivePinia(createPinia())
    localStorage.clear()
    vi.spyOn(console, 'error').mockImplementation(() => {})
    vi.clearAllMocks()
    mocks.listGroups.mockResolvedValue({
      items: [expiredDiscountGroup],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    mocks.getAntiDistillation.mockResolvedValue({ enabled: false, pause_minutes: 5 })
    mocks.saveAntiDistillation.mockImplementation((_id, config) => Promise.resolve(config))
    mocks.createGroup.mockResolvedValue(expiredDiscountGroup)
    mocks.updateGroup.mockResolvedValue(expiredDiscountGroup)
    mocks.clearDiscount.mockResolvedValue({ ...expiredDiscountGroup, discount_enabled: false })
    mocks.getModelAllowlistCandidates.mockResolvedValue([])
    mocks.getUsageSummary.mockResolvedValue([])
    mocks.getCapacitySummary.mockResolvedValue([])
    mocks.getLiveCapability.mockResolvedValue({ supported: false })
  })

  afterEach(() => {
    resetServerClock()
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('omits discount_* fields when editing unrelated fields on an expired-discount group', async () => {
    const wrapper = mountView()
    await flushPromises()

    await wrapper
      .get('[data-testid="group-row-99"]')
      .findAll('button')
      .find((b) => b.text() === 'common.edit')!
      .trigger('click')
    await flushPromises()

    // Expired discount is normalized to disabled in edit form so no stale error blocks save.
    const checkbox = wrapper.get('#edit-group-form [data-testid="group-discount-enabled"]')
    expect((checkbox.element as HTMLInputElement).checked).toBe(false)

    await wrapper.get('#edit-group-form input[type="text"]').setValue('Renamed Group')
    await wrapper.get('#edit-group-form').trigger('submit')
    await flushPromises()

    expect(mocks.updateGroup).toHaveBeenCalledTimes(1)
    const sentPayload = mocks.updateGroup.mock.calls[0][1] as Record<string, unknown>
    expect(sentPayload.name).toBe('Renamed Group')
    expect('discount_enabled' in sentPayload).toBe(false)
    expect('discount_rate_multiplier' in sentPayload).toBe(false)
    expect('discount_starts_at' in sentPayload).toBe(false)
    expect('discount_expires_at' in sentPayload).toBe(false)
    wrapper.unmount()
  })

  it('blocks create submit when discount is enabled with invalid or missing expiry', async () => {
    const wrapper = mountView()
    await flushPromises()

    await buttonByText(wrapper, 'admin.groups.createGroup')!.trigger('click')
    await flushPromises()

    await wrapper.get('#create-group-form input[type="text"]').setValue('New Flash Group')
    await wrapper.get('#create-group-form [data-testid="group-discount-enabled"]').setValue(true)
    await wrapper.get('#create-group-form [data-testid="group-discount-rate"]').setValue('0.7')
    // Leave expires_at empty and submit
    await wrapper.get('#create-group-form').trigger('submit')
    await flushPromises()

    expect(mocks.createGroup).not.toHaveBeenCalled()
    expect(mocks.showError).toHaveBeenCalledWith('groupDiscount.admin.expiresRequired')
    wrapper.unmount()
  })

  it('validates and sends discount_* fields when admin explicitly modifies discount on edit', async () => {
    const wrapper = mountView()
    await flushPromises()

    await wrapper
      .get('[data-testid="group-row-99"]')
      .findAll('button')
      .find((b) => b.text() === 'common.edit')!
      .trigger('click')
    await flushPromises()

    await wrapper.get('#edit-group-form [data-testid="group-discount-enabled"]').setValue(true)
    // Old expired timestamp is still in the past -> must block submit
    await wrapper.get('#edit-group-form').trigger('submit')
    await flushPromises()

    expect(mocks.updateGroup).not.toHaveBeenCalled()
    expect(mocks.showError).toHaveBeenCalledWith('groupDiscount.admin.expiresMustBeFuture')

    // Set a valid future expiry and clear past start -> submits discount_* fields
    await wrapper.get('#edit-group-form [data-testid="group-discount-starts-at"]').setValue('')
    await wrapper.get('#edit-group-form [data-testid="group-discount-expires-at"]').setValue('2026-12-30T10:00')
    await wrapper.get('#edit-group-form').trigger('submit')
    await flushPromises()

    expect(mocks.updateGroup).toHaveBeenCalledTimes(1)
    const sentPayload = mocks.updateGroup.mock.calls[0][1] as Record<string, unknown>
    expect(sentPayload.discount_enabled).toBe(true)
    expect(sentPayload.discount_rate_multiplier).toBe(0.6)
    expect(typeof sentPayload.discount_expires_at).toBe('string')
    wrapper.unmount()
  })
})
