import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

import RedeemView from '../RedeemView.vue'

const {
  listRedeemCodes,
  generateRedeemCodes,
  getRedeemCodeUsages,
  batchUpdateRedeemCodes,
  getAllGroups,
  showSuccess,
  showError,
  showInfo
} = vi.hoisted(() => ({
  listRedeemCodes: vi.fn(),
  generateRedeemCodes: vi.fn(),
  getRedeemCodeUsages: vi.fn(),
  batchUpdateRedeemCodes: vi.fn(),
  getAllGroups: vi.fn(),
  showSuccess: vi.fn(),
  showError: vi.fn(),
  showInfo: vi.fn()
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    redeem: {
      list: listRedeemCodes,
      generate: generateRedeemCodes,
      getUsages: getRedeemCodeUsages,
      delete: vi.fn(),
      batchDelete: vi.fn(),
      batchUpdate: batchUpdateRedeemCodes,
      exportCodes: vi.fn()
    },
    groups: {
      getAll: getAllGroups
    }
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showSuccess,
    showError,
    showInfo
  })
}))

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({
    copyToClipboard: vi.fn()
  })
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key
    })
  }
})

const DataTableStub = {
  props: ['columns', 'data'],
  template: `
    <table>
      <thead>
        <tr>
          <th v-for="column in columns" :key="column.key">
            <slot :name="'header-' + column.key" :column="column">{{ column.label }}</slot>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="row in data" :key="row.id">
          <td v-for="column in columns" :key="column.key">
            <slot :name="'cell-' + column.key" :row="row" :value="row[column.key]">
              {{ row[column.key] }}
            </slot>
          </td>
        </tr>
      </tbody>
    </table>
  `
}

const SelectStub = {
  props: ['modelValue', 'options'],
  emits: ['update:modelValue', 'change'],
  setup(props: { options: Array<{ value: unknown; label: string }> }, { emit }: { emit: (event: string, ...args: unknown[]) => void }) {
    const onChange = (event: Event) => {
      const raw = (event.target as HTMLSelectElement).value
      const option = props.options.find((item) => String(item.value ?? '') === raw)
      const value = option ? option.value : raw
      emit('update:modelValue', value)
      emit('change', value, option ?? null)
    }
    return { onChange }
  },
  template: `
    <select v-bind="$attrs" :value="modelValue ?? ''" @change="onChange">
      <option v-for="option in options" :key="String(option.value ?? '')" :value="option.value ?? ''">
        {{ option.label }}
      </option>
    </select>
  `
}

describe('admin RedeemView batch update', () => {
  beforeEach(() => {
    localStorage.clear()
    document.body.innerHTML = ''

    listRedeemCodes.mockReset()
    generateRedeemCodes.mockReset()
    getRedeemCodeUsages.mockReset()
    batchUpdateRedeemCodes.mockReset()
    getAllGroups.mockReset()
    showSuccess.mockReset()
    showError.mockReset()
    showInfo.mockReset()

    listRedeemCodes.mockResolvedValue({
      items: [
        {
          id: 1,
          code: 'CODE-1',
          type: 'balance',
          value: 10,
          status: 'unused',
          used_by: null,
          used_at: null,
          created_at: '2026-01-01T00:00:00Z',
          expires_at: null
        },
        {
          id: 2,
          code: 'CODE-2',
          type: 'balance',
          value: 20,
          status: 'unused',
          used_by: null,
          used_at: null,
          created_at: '2026-01-01T00:00:00Z',
          expires_at: null
        }
      ],
      total: 2,
      page: 1,
      page_size: 20,
      pages: 1
    })
    batchUpdateRedeemCodes.mockResolvedValue({ updated: 1, message: 'ok' })
    getAllGroups.mockResolvedValue([])
  })

  it('submits only checked fields for selected redeem codes', async () => {
    const wrapper = mount(RedeemView, {
      attachTo: document.body,
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          TablePageLayout: {
            template: '<div><slot name="filters" /><slot name="table" /><slot name="pagination" /></div>'
          },
          DataTable: DataTableStub,
          Pagination: true,
          ConfirmDialog: true,
          Select: SelectStub,
          GroupBadge: true,
          GroupOptionItem: true,
          Icon: true,
          Teleport: true
        }
      }
    })

    await flushPromises()
    await wrapper.findAll('[data-test="select-code"]')[0].setValue(true)
    await wrapper.get('[data-test="batch-update-open"]').trigger('click')
    await flushPromises()

    await wrapper.get('[data-test="batch-field-status"]').setValue(true)
    await wrapper.get('[data-test="batch-status-select"]').setValue('disabled')
    await wrapper.get('[data-test="batch-field-notes"]').setValue(true)
    await wrapper.get('[data-test="batch-notes-input"]').setValue('maintenance')
    await wrapper.get('[data-test="batch-update-form"]').trigger('submit')
    await flushPromises()

    expect(batchUpdateRedeemCodes).toHaveBeenCalledWith([1], {
      status: 'disabled',
      notes: 'maintenance'
    })
    expect(showSuccess).toHaveBeenCalledWith('admin.redeem.batchUpdateSuccess')
  })

  it('generates batch once-per-user codes (Scenario A) and shared multi-use codes (Scenario B)', async () => {
    generateRedeemCodes.mockResolvedValue([
      {
        id: 10,
        code: 'BATCH-1',
        type: 'balance',
        value: 10,
        status: 'unused',
        used_by: null,
        used_at: null,
        created_at: '2026-12-31T00:00:00Z',
        max_uses: 1,
        used_count: 0,
        per_user_limit: 1,
        batch_key: 'spring-2026'
      }
    ])

    const wrapper = mount(RedeemView, {
      attachTo: document.body,
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          TablePageLayout: {
            template: '<div><slot name="filters" /><slot name="table" /><slot name="pagination" /></div>'
          },
          DataTable: DataTableStub,
          Pagination: true,
          ConfirmDialog: true,
          Select: SelectStub,
          GroupBadge: true,
          GroupOptionItem: true,
          Icon: true,
          Teleport: true
        }
      }
    })
    await flushPromises()

    // Open generate dialog -> Scenario A: single-use batch once-per-user
    const openBtn = wrapper.findAll('button').find((b) => b.text().includes('admin.redeem.generateCodes'))
    expect(openBtn).toBeTruthy()
    await openBtn!.trigger('click')
    await flushPromises()

    await wrapper.get('[data-test="generate-count"]').setValue(5)
    await wrapper.get('[data-test="generate-once-per-user"]').setValue(true)
    await wrapper.get('[data-test="generate-batch-key"]').setValue('spring-2026')
    await wrapper.findAll('form')[0].trigger('submit')
    await flushPromises()

    expect(generateRedeemCodes).toHaveBeenLastCalledWith(
      5,
      'balance',
      10,
      undefined,
      undefined,
      undefined,
      {
        customCode: undefined,
        maxUses: undefined,
        perUserLimit: 1,
        batchKey: 'spring-2026'
      }
    )

    // Reopen generate dialog -> Scenario B: shared multi-use code
    await openBtn!.trigger('click')
    await flushPromises()

    await wrapper.get('[data-test="generate-mode-shared"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-test="generate-custom-code"]').setValue('WELCOME2026')
    await wrapper.get('[data-test="generate-max-uses"]').setValue(50)
    await wrapper.findAll('form')[0].trigger('submit')
    await flushPromises()

    expect(generateRedeemCodes).toHaveBeenLastCalledWith(
      1,
      'balance',
      10,
      undefined,
      undefined,
      undefined,
      {
        customCode: 'WELCOME2026',
        maxUses: 50,
        perUserLimit: 1,
        batchKey: undefined
      }
    )

    wrapper.unmount()
  })

  it('opens usage records dialog for shared multi-use redeem codes', async () => {
    listRedeemCodes.mockResolvedValue({
      items: [
        {
          id: 99,
          code: 'WELCOME2026',
          type: 'balance',
          value: 10,
          status: 'unused',
          used_by: null,
          used_at: '2026-12-31T01:00:00Z',
          created_at: '2026-12-31T00:00:00Z',
          expires_at: null,
          max_uses: 50,
          used_count: 2,
          per_user_limit: 1,
          batch_key: ''
        }
      ],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1
    })
    getRedeemCodeUsages.mockResolvedValue({
      items: [
        {
          id: 1,
          redeem_code_id: 99,
          user_id: 12,
          used_at: '2026-12-31T01:00:00Z',
          user: { id: 12, email: 'alice@example.com' }
        }
      ],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1
    })

    const wrapper = mount(RedeemView, {
      attachTo: document.body,
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          TablePageLayout: {
            template: '<div><slot name="filters" /><slot name="table" /><slot name="pagination" /></div>'
          },
          DataTable: DataTableStub,
          Pagination: true,
          ConfirmDialog: true,
          Select: SelectStub,
          GroupBadge: true,
          GroupOptionItem: true,
          Icon: true,
          Teleport: true
        }
      }
    })
    await flushPromises()

    await wrapper.get('[data-test="view-code-usages"]').trigger('click')
    await flushPromises()

    expect(getRedeemCodeUsages).toHaveBeenCalledWith(99, 1, 20)
    expect(wrapper.text()).toContain('alice@example.com')

    wrapper.unmount()
  })
})
