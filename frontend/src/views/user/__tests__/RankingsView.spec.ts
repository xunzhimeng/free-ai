import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { createPinia, setActivePinia } from 'pinia'
import RankingsView from '../RankingsView.vue'
import rankingsZh from '@/i18n/locales/zh/rankings'
import { getSiteRankings } from '@/api/rankings'
import { useAppStore } from '@/stores/app'

vi.mock('@/api/rankings', () => ({
  getSiteRankings: vi.fn(),
}))

const i18n = createI18n({
  legacy: false,
  locale: 'zh',
  messages: {
    zh: {
      rankings: rankingsZh,
      common: { refresh: '刷新', tryAgain: '重试' },
    },
  },
})

function mountView() {
  return mount(RankingsView, {
    global: {
      plugins: [i18n],
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        Icon: true,
      },
    },
  })
}

describe('RankingsView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
    const appStore = useAppStore()
    appStore.cachedPublicSettings = { rankings_enabled: true } as any
  })

  it('renders admin overall summary, user identity, limit selector, and pins admin row when outside top list', async () => {
    vi.mocked(getSiteRankings).mockResolvedValue({
      period: 'month',
      available_periods: ['today', 'yesterday', 'week', 'month'],
      timezone: 'Asia/Shanghai',
      start_date: '2026-12-01',
      end_date: '2026-12-29',
      updated_at: '2026-12-29T10:00:00Z',
      metric: 'actual_cost',
      show_amount: true,
      total_participants: 120,
      me: { rank: 42, value: 12.5, requests: 300, tokens: 120000, percentile: 65, gap_to_prev: 0.8 },
      items: [{ rank: 1, user_id: 7, username: 'alice', email: 'alice@example.com', display_name: 'alice', value: 220, requests: 5000, tokens: 3000000, is_me: false }],
    })

    const wrapper = mountView()
    await flushPromises()

    expect(getSiteRankings).toHaveBeenCalledWith({ period: 'month', limit: 20 }, expect.any(Object))
    expect(wrapper.get('[data-testid="rankings-total-participants"]').text()).toContain('120')
    expect(wrapper.get('[data-testid="rankings-my-rank"]').text()).toContain('#42')
    expect(wrapper.find('[data-testid="ranking-pinned-me"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('alice')
    expect(wrapper.text()).toContain('alice@example.com')

    await wrapper.get('[data-testid="rankings-limit-50"]').trigger('click')
    await flushPromises()
    expect(getSiteRankings).toHaveBeenLastCalledWith({ period: 'month', limit: 50 }, expect.any(Object))
  })

  it('hides personal rank block cleanly when admin has no personal usage while showing overall leaderboard', async () => {
    vi.mocked(getSiteRankings).mockResolvedValue({
      period: 'month',
      available_periods: ['today', 'month'],
      timezone: 'Asia/Shanghai',
      start_date: '2026-12-01',
      end_date: '2026-12-29',
      updated_at: '2026-12-29T10:00:00Z',
      metric: 'actual_cost',
      show_amount: true,
      total_participants: 8,
      me: { rank: null, value: 0, requests: 0, tokens: 0, percentile: null, gap_to_prev: null },
      items: [{ rank: 1, user_id: 2, username: 'bob', email: 'bob@example.com', display_name: 'bob', value: 50, requests: 100, tokens: 80000, is_me: false }],
    })

    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.get('[data-testid="rankings-total-participants"]').text()).toContain('8')
    expect(wrapper.find('[data-testid="rankings-my-rank"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="ranking-pinned-me"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('bob')
  })

  it('hides peer amounts when show_amount is false', async () => {
    vi.mocked(getSiteRankings).mockResolvedValue({
      period: 'today',
      available_periods: ['today', 'month'],
      timezone: 'Asia/Shanghai',
      start_date: '2026-12-29',
      end_date: '2026-12-29',
      updated_at: '2026-12-29T10:00:00Z',
      metric: 'actual_cost',
      show_amount: false,
      total_participants: 10,
      me: { rank: 1, value: 5, requests: 10, tokens: 5000, percentile: 100, gap_to_prev: null },
      items: [{ rank: 1, display_name: 'm***e', value: 5, requests: 10, tokens: 5000, is_me: true }],
    })

    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.find('[data-testid="ranking-pinned-me"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="ranking-row-me"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="ranking-table"]').findAll('th').length).toBe(4)
  })

  it('loads rankings automatically when rankings_enabled flips from false to true', async () => {
    const appStore = useAppStore()
    appStore.cachedPublicSettings = { rankings_enabled: false } as any
    vi.mocked(getSiteRankings).mockResolvedValue({
      period: 'month',
      available_periods: ['today', 'month'],
      timezone: 'Asia/Shanghai',
      start_date: '2026-12-01',
      end_date: '2026-12-29',
      updated_at: '2026-12-29T10:00:00Z',
      metric: 'actual_cost',
      show_amount: true,
      total_participants: 5,
      me: { rank: 2, value: 10, requests: 20, tokens: 5000, percentile: 80, gap_to_prev: 1 },
      items: [{ rank: 2, display_name: 'm***e', value: 10, requests: 20, tokens: 5000, is_me: true }],
    })

    const wrapper = mountView()
    await flushPromises()
    expect(getSiteRankings).not.toHaveBeenCalled()

    appStore.cachedPublicSettings = { rankings_enabled: true } as any
    await flushPromises()

    expect(getSiteRankings).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[data-testid="rankings-my-rank"]').text()).toContain('#2')
    wrapper.unmount()
  })
})
