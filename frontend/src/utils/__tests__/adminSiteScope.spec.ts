import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  clearAdminSiteScope,
  formatAdminSiteScope,
  getAdminSiteScopeHeader,
  hasActiveAdminSession,
  parseAdminSiteScope,
  readSavedAdminSiteScope,
  registerAdminSiteScopeResetHandler,
  saveAdminSiteScope,
  setRuntimeAdminSiteScopeHeader,
  shouldAttachAdminSiteScope,
} from '../adminSiteScope'

describe('adminSiteScope', () => {
  beforeEach(() => {
    localStorage.clear()
    sessionStorage.clear()
    setRuntimeAdminSiteScopeHeader(null)
  })

  it('parses and formats valid scope values', () => {
    expect(parseAdminSiteScope('all')).toBe('all')
    expect(parseAdminSiteScope(' MAIN ')).toBe('main')
    expect(parseAdminSiteScope('42')).toBe(42)
    expect(parseAdminSiteScope('0')).toBeNull()
    expect(parseAdminSiteScope('-1')).toBeNull()
    expect(parseAdminSiteScope('invalid')).toBeNull()
    expect(parseAdminSiteScope(null)).toBeNull()

    expect(formatAdminSiteScope('all')).toBe('all')
    expect(formatAdminSiteScope('main')).toBe('main')
    expect(formatAdminSiteScope(42)).toBe('42')
  })

  it('persists, reads, and clears runtime and sessionStorage scope', () => {
    const resetSpy = vi.fn()
    registerAdminSiteScopeResetHandler(resetSpy)

    expect(getAdminSiteScopeHeader()).toBeNull()
    saveAdminSiteScope(7)
    expect(readSavedAdminSiteScope()).toBe(7)
    expect(getAdminSiteScopeHeader()).toBe('7')

    setRuntimeAdminSiteScopeHeader('main')
    expect(getAdminSiteScopeHeader()).toBe('main')

    clearAdminSiteScope()
    expect(sessionStorage.getItem('admin_site_scope')).toBeNull()
    expect(readSavedAdminSiteScope()).toBeNull()
    expect(getAdminSiteScopeHeader()).toBeNull()
    expect(resetSpy).toHaveBeenCalledTimes(1)
  })

  it('detects active platform admin session strictly', () => {
    expect(hasActiveAdminSession()).toBe(false)

    localStorage.setItem('auth_token', 'tok')
    expect(hasActiveAdminSession()).toBe(false)

    localStorage.setItem('auth_user', JSON.stringify({ id: 1, role: 'user', subsite_id: null }))
    expect(hasActiveAdminSession()).toBe(false)

    localStorage.setItem('auth_user', JSON.stringify({ id: 2, role: 'observer', subsite_id: null }))
    expect(hasActiveAdminSession()).toBe(false)

    localStorage.setItem('auth_user', JSON.stringify({ id: 3, role: 'admin', subsite_id: 5 }))
    expect(hasActiveAdminSession()).toBe(false)

    localStorage.setItem('auth_user', JSON.stringify({ id: 4, role: 'admin', subsite_id: null }))
    expect(hasActiveAdminSession()).toBe(true)

    localStorage.setItem('auth_user', JSON.stringify({ id: 4, role: 'admin' }))
    expect(hasActiveAdminSession()).toBe(true)

    localStorage.removeItem('auth_token')
    expect(hasActiveAdminSession()).toBe(false)
  })

  it('attaches scope header for admin, monitor v3, and model plaza paths regardless of /api/v1 prefix', () => {
    expect(shouldAttachAdminSiteScope('/admin/users')).toBe(true)
    expect(shouldAttachAdminSiteScope('/admin?page=1')).toBe(true)
    expect(shouldAttachAdminSiteScope('/api/v1/admin/dashboard/stats')).toBe(true)
    expect(shouldAttachAdminSiteScope('admin/groups')).toBe(true)
    expect(shouldAttachAdminSiteScope('/channel-monitor-v3/status')).toBe(true)
    expect(shouldAttachAdminSiteScope('/api/v1/channel-monitor-v3/incidents?page=1')).toBe(true)
    expect(shouldAttachAdminSiteScope('/model-plaza')).toBe(true)
    expect(shouldAttachAdminSiteScope('/api/v1/model-plaza?lang=zh')).toBe(true)

    expect(shouldAttachAdminSiteScope('/auth/me')).toBe(false)
    expect(shouldAttachAdminSiteScope('/payment/orders')).toBe(false)
    expect(shouldAttachAdminSiteScope('/admin-tools')).toBe(false)
    expect(shouldAttachAdminSiteScope('')).toBe(false)
  })
})
