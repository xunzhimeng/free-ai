import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createRouter, createMemoryHistory, RouterView, type LocationQueryRaw } from 'vue-router'
import { createI18n } from 'vue-i18n'
import { Bar } from 'vue-chartjs'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import Select from '@/components/common/Select.vue'
import zh from '@/i18n/locales/zh'
import { serverDayBounds, serverDayLabel } from '@/utils/usageRate'
import SpendingView from '../SpendingView.vue'
import { spendingDays, dollars } from '../spending'

const api = vi.hoisted(() => ({ logs: vi.fn(), trend: vi.fn(), users: vi.fn(), groups: vi.fn(), getById: vi.fn() }))
vi.mock('@/api/admin', () => ({ adminAPI: {
  dashboard: { getUsageTrend: api.trend }, usage: { list: api.logs },
  users: { list: api.users, getById: api.getById },
  groups: { getAllIncludingInactive: api.groups }
} }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ cachedPublicSettings: {} }) }))
vi.mock('vue-chartjs', () => ({ Bar: { props: ['data', 'options'], template: '<canvas />' } }))
vi.mock('@/composables/useThemeChartColors', async () => {
  const { ref } = await import('vue')
  return { useThemeChartColors: () => ref({ series: ['red', 'blue'] }) }
})

enableAutoUnmount(afterEach)
const people = [{ id: 1, username: 'Alice', email: 'a@example.org' }, { id: 2, username: 'Bob', email: 'b@example.org' }]
const range = { start_date: '2026-12-30', end_date: '2027-01-01' }
const point = (date: string, cost: number) => ({ date, cost: 100, actual_cost: cost, requests: 2, total_tokens: 12 })
const result = (id?: number) => ({ trend: id === 1 ? [point(range.start_date, 2)] : id === 2
  ? [point(range.end_date, 4), point(range.start_date, 1)] : [point(range.start_date, 18)] })
async function render(query: LocationQueryRaw = range) {
  const router = createRouter({ history: createMemoryHistory(), routes: [
    { path: '/admin/spending', component: SpendingView }, { path: '/admin/usage', component: { template: '<main />' } }
  ] })
  await router.push({ path: '/admin/spending', query })
  const wrapper = mount(RouterView, { global: {
    plugins: [router, createI18n({ legacy: false, locale: 'zh', messages: { zh } })],
    stubs: { AppLayout: { template: '<main><slot /></main>' }, Teleport: true }
  } })
  await flushPromises()
  return { wrapper, router }
}

beforeEach(() => {
  vi.resetAllMocks()
  api.logs.mockResolvedValue({ items: [{ created_at: '2025-05-01T00:00:00Z' }] })
  api.users.mockResolvedValue({ items: people, pages: 1 })
  api.groups.mockResolvedValue([{ id: 8, name: 'Team A' }])
  api.getById.mockImplementation(async id => people[id - 1])
  api.trend.mockImplementation(async ({ user_id }) => result(user_id))
})

describe('SpendingView', () => {
  it('uses a full-scope query, switches users and adds only the missing series, keeping zero days', async () => {
    const { wrapper } = await render()
    const chart = () => wrapper.getComponent(Bar).props('data')
    expect(api.trend).toHaveBeenCalledTimes(1)
    expect(api.trend).toHaveBeenCalledWith(expect.objectContaining({ ...range, user_id: undefined, granularity: 'day' }))
    expect(chart().labels).toEqual(['2026-12-30', '2026-12-31', '2027-01-01'])
    expect(chart().datasets[0].data).toEqual([18, 0, 0])
    expect(wrapper.text()).toContain('$6.00')
    expect(wrapper.getComponent(DateRangePicker).props('showLast24Hours')).toBe(false)
    await wrapper.get('aside li button').trigger('click')
    await flushPromises()
    expect(chart().datasets[0].data).toEqual([2, 0, 0])
    await wrapper.findAll('aside input[type=checkbox]')[1].setValue(true)
    await flushPromises()
    expect(api.trend).toHaveBeenCalledTimes(3)
    expect(chart().datasets.map((s: { data: number[] }) => s.data)).toEqual([[2, 0, 0], [1, 0, 4]])
    expect(wrapper.text()).toContain('$7.00')
    expect(wrapper.text()).toContain('$2.3333')
    expect(wrapper.get('tbody tr').text()).toContain('2027-01-01')
    await wrapper.get('aside button[aria-pressed]').trigger('click')
    await flushPromises()
    expect(chart().datasets[0].data).toEqual([18, 0, 0])
  })

  it('intersects all filters, deduplicates routed IDs and preserves the comparison on return from records', async () => {
    const { wrapper, router } = await render({ ...range, user_id: [1, 2, 1] })
    expect(api.getById).toHaveBeenCalledTimes(2)
    expect(api.trend).toHaveBeenCalledTimes(2)
    const [platform, group] = wrapper.findAllComponents(Select)
    expect(platform.props('options')).toContainEqual({ label: 'OpenAI', value: 'openai' })
    expect(group.props('options')).toContainEqual({ label: 'Team A', value: 8 })
    platform.vm.$emit('update:modelValue', 'openai')
    await flushPromises()
    group.vm.$emit('update:modelValue', 8)
    await flushPromises()
    wrapper.getComponent(DateRangePicker).vm.$emit('change', { startDate: range.end_date, endDate: range.end_date })
    await flushPromises()
    const expected = { start_date: range.end_date, end_date: range.end_date, platform: 'openai', group_id: 8, granularity: 'day' }
    expect(api.trend.mock.calls.slice(-2).map(([params]) => params)).toEqual([1, 2].map(user_id => ({ ...expected, user_id })))
    expect(wrapper.findAll('tbody tr')).toHaveLength(1)
    await wrapper.findAll('tbody button')[1].trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/admin/usage')
    expect(router.currentRoute.value.query).toEqual({ from: 'spending', day: range.end_date, user_id: '2', group_id: '8', platform: 'openai', start_date: range.end_date, end_date: range.end_date })
    router.back()
    await flushPromises()
    expect(wrapper.getComponent(Bar).props('data').datasets).toHaveLength(2)
  })

  it('ignores a stale response and refuses to show a partial sum on failure; retry reloads all', async () => {
    let finish!: (response: ReturnType<typeof result>) => void
    api.trend.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    const { wrapper } = await render()
    await wrapper.get('aside li button').trigger('click')
    await flushPromises()
    finish(result())
    await flushPromises()
    expect(wrapper.text()).not.toContain('$18.00')
    api.trend.mockRejectedValueOnce(new Error('offline'))
    await wrapper.findAll('aside input[type=checkbox]')[1].setValue(true)
    await flushPromises()
    expect(wrapper.find('table').exists()).toBe(false)
    expect(wrapper.text()).toContain('消费数据加载失败')
    await wrapper.get('[role=status] button').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('$7.00')
  })

  it('rejects reversed or excessive ranges and shows empty results separately from errors', async () => {
    expect(spendingDays('2026-02-29', '2026-03-01')).toEqual([])
    expect(spendingDays('2026-01-01', '2027-01-02')).toEqual([])
    expect(spendingDays('2024-01-01', '2024-12-31')).toHaveLength(366)
    const { wrapper, router } = await render({ start_date: range.end_date, end_date: range.start_date })
    expect(api.trend).not.toHaveBeenCalled()
    api.trend.mockResolvedValueOnce({ trend: [] })
    await router.replace({ query: range })
    await flushPromises()
    expect(wrapper.text()).toContain('暂无使用记录')
    expect(dollars(0.000012)).toEqual('$0.000012')
  })

  it('does not count purged days as zero for a user or change the unfiltered aggregate range', async () => {
    api.logs.mockResolvedValue({ items: [{ created_at: '2026-12-31T12:00:00' }] })
    const { wrapper } = await render()
    expect(wrapper.text()).toContain('最早可查明细为 2026-12-31')
    expect(wrapper.getComponent(Bar).props('data').labels).toHaveLength(3)
    await wrapper.findAll('aside li button')[1].trigger('click')
    await flushPromises()
    expect(api.trend.mock.lastCall?.[0].start_date).toBe('2026-12-31')
    expect(wrapper.getComponent(Bar).props('data').labels).toHaveLength(2)
    expect(wrapper.text()).toContain('日均消费$2.00')
  })

  it('requeries the earlier selection when its comparison snapshot expires', async () => {
    const clock = vi.spyOn(Date, 'now')
    try {
      const { wrapper } = await render({ ...range, user_id: '1' })
      clock.mockReturnValue(Date.now() + 16_000)
      await wrapper.findAll('aside input[type=checkbox]')[1].setValue(true)
      await flushPromises()
      expect(api.trend.mock.calls.map(([params]) => params.user_id)).toEqual([1, 1, 2])
    } finally {
      clock.mockRestore()
    }
  })

  it('does not show zero spend for a user without retained history', async () => {
    api.logs.mockResolvedValueOnce({ items: [] })
    const { wrapper } = await render({ ...range, user_id: '1' })
    expect(wrapper.text()).toContain('当前站点没有可查的使用明细')
    expect(wrapper.text()).not.toContain('$0.00')
    expect(api.trend).not.toHaveBeenCalled()
  })

  it('keeps the last confirmed log cutoff if refreshing coverage fails', async () => {
    api.logs.mockResolvedValueOnce({ items: [{ created_at: '2026-12-31T12:00:00' }] }).mockRejectedValueOnce(new Error('offline'))
    const { wrapper } = await render({ ...range, user_id: 2 })
    await wrapper.get('button.btn-primary').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('无法确认明细保留范围')
    expect(wrapper.getComponent(Bar).props('data').labels).toEqual(['2026-12-31', '2027-01-01'])
  })

  it('keeps explicitly applied calendar dates even when the picker detects a preset', async () => {
    const { wrapper } = await render()
    wrapper.getComponent(DateRangePicker).vm.$emit('change', { startDate: range.end_date, endDate: range.end_date, preset: 'yesterday' })
    await flushPromises()
    expect(api.trend.mock.lastCall?.[0]).toMatchObject({ start_date: range.end_date, end_date: range.end_date })
  })

  it('recognizes the server day on either side of midnight', () => {
    const instant = new Date('2026-12-31T21:00:00Z')
    const today = serverDayLabel(instant, 'Asia/Shanghai')
    expect(today).toBe('2027-01-01')
    expect(serverDayLabel(instant, 'Local', '-05:00')).toBe('2026-12-31')
  })

  it('uses complete server days for cross-zone queries, including a DST transition', () => {
    const browserZone = Intl.DateTimeFormat().resolvedOptions().timeZone
    const zone = browserZone === 'America/New_York' ? 'America/Toronto' : 'America/New_York'
    expect(serverDayBounds('2026-03-08', '2026-03-08', zone)).toEqual({
      start_date: '2026-03-08T05:00:00.000Z', end_date: '2026-03-09T04:00:00.000Z'
    })
  })

  it('toggles exclude_admin filter, respects log cutoff, and forwards it to usage records', async () => {
    api.logs.mockResolvedValue({ items: [{ created_at: '2026-12-31T12:00:00Z' }] })
    api.trend.mockImplementation(async ({ exclude_admin }) => ({
      trend: exclude_admin ? [point(range.end_date, 5)] : [point(range.start_date, 18)]
    }))
    const { wrapper, router } = await render()
    expect(api.trend.mock.lastCall?.[0]).not.toHaveProperty('exclude_admin')
    await wrapper.get('[data-test="spending-exclude-admin"]').setValue(true)
    await flushPromises()
    expect(router.currentRoute.value.query.exclude_admin).toBe('true')
    expect(api.trend.mock.lastCall?.[0]).toMatchObject({
      start_date: '2026-12-31',
      end_date: range.end_date,
      exclude_admin: true,
      granularity: 'day'
    })
    expect(wrapper.text()).toContain('全部用户（不含管理员）')
    await wrapper.get('tbody button').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/admin/usage')
    expect(router.currentRoute.value.query.exclude_admin).toBe('true')
  })
})
