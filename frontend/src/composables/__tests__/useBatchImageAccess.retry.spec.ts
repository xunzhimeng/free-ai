import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const getBatchImageAccess = vi.hoisted(() => vi.fn())
const authState = vi.hoisted(() => ({ isAuthenticated: true, user: { id: 1 } as { id: number } | null }))
vi.mock('@/api/keys', () => ({ keysAPI: { getBatchImageAccess } }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => authState }))

beforeEach(() => {
  vi.useFakeTimers()
  vi.resetModules()
  getBatchImageAccess.mockReset()
  authState.isAuthenticated = true
  authState.user = { id: 1 }
})

afterEach(() => {
  vi.useRealTimers()
})

describe('batch image access lookup', () => {
  it('backs off a failed lookup for 60s before retrying and honors force refresh', async () => {
    getBatchImageAccess.mockRejectedValueOnce(new Error('offline')).mockResolvedValue({ has_access: true })
    const { useBatchImageAccess } = await import('../useBatchImageAccess')
    const access = useBatchImageAccess()
    expect(await access.refreshBatchImageAccess()).toBe(false)
    expect(access.batchImageAccessLoaded.value).toBe(false)
    expect(await useBatchImageAccess().refreshBatchImageAccess()).toBe(false)
    expect(getBatchImageAccess).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(60_000)
    expect(await useBatchImageAccess().refreshBatchImageAccess()).toBe(true)
    expect(getBatchImageAccess).toHaveBeenCalledTimes(2)
    expect(access.canUseBatchImage.value).toBe(true)
    expect(await access.refreshBatchImageAccess(true)).toBe(true)
    expect(getBatchImageAccess).toHaveBeenCalledTimes(3)
  })

  it('deduplicates concurrent lookups and isolates cache per user with TTL', async () => {
    let finish!: (value: { has_access: boolean }) => void
    getBatchImageAccess.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    const { useBatchImageAccess } = await import('../useBatchImageAccess')
    const access = useBatchImageAccess()
    const first = access.refreshBatchImageAccess()
    const second = useBatchImageAccess().refreshBatchImageAccess()
    expect(getBatchImageAccess).toHaveBeenCalledTimes(1)
    finish({ has_access: false })
    expect(await Promise.all([first, second])).toEqual([false, false])
    expect(access.batchImageAccessLoaded.value).toBe(true)
    expect(await access.refreshBatchImageAccess()).toBe(false)
    expect(getBatchImageAccess).toHaveBeenCalledTimes(1)

    getBatchImageAccess.mockResolvedValue({ has_access: true })
    authState.user = { id: 2 }
    expect(await access.refreshBatchImageAccess()).toBe(true)
    expect(getBatchImageAccess).toHaveBeenCalledTimes(2)

    await vi.advanceTimersByTimeAsync(5 * 60_000)
    expect(await access.refreshBatchImageAccess()).toBe(true)
    expect(getBatchImageAccess).toHaveBeenCalledTimes(3)
  })

  it('continues caching a successful lookup with no eligible keys', async () => {
    getBatchImageAccess.mockResolvedValue({ has_access: false })
    const { useBatchImageAccess } = await import('../useBatchImageAccess')
    const access = useBatchImageAccess()
    expect(await access.refreshBatchImageAccess()).toBe(false)
    expect(access.batchImageAccessLoaded.value).toBe(true)
    expect(await access.refreshBatchImageAccess()).toBe(false)
    expect(getBatchImageAccess).toHaveBeenCalledTimes(1)
  })
})
