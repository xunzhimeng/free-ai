import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { defineComponent, ref } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import SpendingUsers from '../SpendingUsers.vue'

const list = vi.hoisted(() => vi.fn())
vi.mock('@/api/admin', () => ({ adminAPI: { users: { list } } }))
vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string, params?: { name?: string; count?: number }) =>
      params ? `${key}:${params.name ?? params.count}` : key
  })
}))

enableAutoUnmount(afterEach)
afterEach(() => {
  vi.useRealTimers()
  list.mockReset()
})

const user = (id: number) => ({ id, username: `user${id}`, email: `${id}@example.org` })
const results = (...ids: number[]) => ({
  items: ids.map(id => ({ ...user(id), notes: 'private', balance: 9876 })),
  pages: 2
})

function render(initial: ReturnType<typeof user>[] = []) {
  const selected = ref(initial)
  const wrapper = mount(defineComponent({
    components: { SpendingUsers },
    setup: () => ({ selected }),
    template: '<SpendingUsers v-model="selected" />'
  }))
  return { wrapper, selected }
}

describe('SpendingUsers', () => {
  it('跨页增减勾选，点击用户名切到单人，全部用户清空选择', async () => {
    list.mockResolvedValueOnce(results(1)).mockResolvedValueOnce(results(2)).mockResolvedValueOnce(results(1))
    const { wrapper, selected } = render()
    await flushPromises()
    expect(wrapper.get('button[aria-pressed]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.text()).not.toContain('9876')
    await wrapper.get('[aria-label="admin.spending.compare:user1"]').setValue(true)
    await wrapper.get('[aria-label="pagination.next"]').trigger('click')
    await flushPromises()
    expect(list.mock.calls[1][0]).toBe(2)
    await wrapper.get('input[type="checkbox"]').setValue(true)
    expect(selected.value).toEqual([user(1), user(2)])
    await wrapper.get('[aria-label="pagination.previous"]').trigger('click')
    await flushPromises()
    expect(wrapper.get<HTMLInputElement>('input[type="checkbox"]').element.checked).toBe(true)
    await wrapper.get('input[type="checkbox"]').setValue(false)
    expect(selected.value).toEqual([user(2)])
    await wrapper.get('li button').trigger('click')
    expect(selected.value).toEqual([user(1)])
    await wrapper.get('button[aria-pressed]').trigger('click')
    expect(selected.value).toEqual([])
  })

  it('达到 12 人仅禁用未选勾选框，取消后恢复，也可直接切换单人', async () => {
    list.mockResolvedValue(results(12, 13))
    const { wrapper, selected } = render(Array.from({ length: 11 }, (_, i) => user(i + 1)))
    await flushPromises()
    const [last, extra] = wrapper.findAll<HTMLInputElement>('input[type="checkbox"]')
    await last.setValue(true)
    expect(selected.value).toHaveLength(12)
    expect(wrapper.text()).toContain('admin.spending.limit:12')
    expect(last.element.disabled).toBe(false)
    expect(extra.element.disabled).toBe(true)
    await last.setValue(false)
    expect(extra.element.disabled).toBe(false)
    await last.setValue(true)
    await wrapper.findAll('li button')[1].trigger('click')
    expect(selected.value).toEqual([user(13)])
  })

  it('搜索立即中止旧请求，防抖后从第一页查询，忽略迟到结果并保留选择', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    let finish!: (value: ReturnType<typeof results>) => void
    list.mockResolvedValueOnce(results(1))
      .mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
      .mockResolvedValueOnce(results(3))
    const { wrapper, selected } = render([user(1)])
    await flushPromises()
    await wrapper.get('[aria-label="pagination.next"]').trigger('click')
    const input = wrapper.get('input[type="text"]')
    await input.setValue('us')
    expect(list.mock.calls[1][3].signal.aborted).toBe(true)
    await vi.advanceTimersByTimeAsync(200)
    await input.setValue(' user3 ')
    await vi.advanceTimersByTimeAsync(299)
    expect(list).toHaveBeenCalledTimes(2)
    await vi.advanceTimersByTimeAsync(1)
    expect(list).toHaveBeenLastCalledWith(1, 20, expect.objectContaining({ search: 'user3' }), expect.anything())
    finish(results(2))
    await flushPromises()
    expect(wrapper.get('li').text()).toContain('user3')
    expect(selected.value).toEqual([user(1)])
  })

  it('失败重试当前页，空列表显示空态，卸载时取消请求', async () => {
    list.mockResolvedValueOnce(results(1)).mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce(results()).mockReturnValueOnce(new Promise(() => {}))
    const { wrapper } = render()
    await flushPromises()
    await wrapper.get('[aria-label="pagination.next"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toBe('admin.spending.loadUsersFailed')
    await wrapper.get('[role="alert"] + button').trigger('click')
    await flushPromises()
    expect(list.mock.calls[2][0]).toBe(2)
    expect(wrapper.text()).toContain('common.noData')
    await wrapper.get('[aria-label="pagination.previous"]').trigger('click')
    wrapper.unmount()
    expect(list.mock.calls[3][3].signal.aborted).toBe(true)
  })
})
