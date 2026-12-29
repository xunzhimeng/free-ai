export const ADMIN_SITE_SCOPE_HEADER = 'X-Admin-Subsite-Scope'
const STORAGE_KEY = 'admin_site_scope'

export type AdminSiteScope = 'all' | 'main' | number

let activeScopeHeader: string | null = null

export function formatAdminSiteScope(scope: AdminSiteScope): string {
  if (scope === 'all' || scope === 'main') return scope
  return String(scope)
}

export function parseAdminSiteScope(raw: string | null | undefined): AdminSiteScope | null {
  if (!raw) return null
  const trimmed = raw.trim().toLowerCase()
  if (trimmed === 'all') return 'all'
  if (trimmed === 'main') return 'main'
  if (/^\d+$/.test(trimmed)) {
    const id = Number(trimmed)
    if (Number.isSafeInteger(id) && id > 0) return id
  }
  return null
}

export function readSavedAdminSiteScope(): AdminSiteScope | null {
  try {
    if (typeof sessionStorage === 'undefined') return null
    return parseAdminSiteScope(sessionStorage.getItem(STORAGE_KEY))
  } catch {
    return null
  }
}

export function saveAdminSiteScope(scope: AdminSiteScope): void {
  const formatted = formatAdminSiteScope(scope)
  activeScopeHeader = formatted
  try {
    if (typeof sessionStorage !== 'undefined') {
      sessionStorage.setItem(STORAGE_KEY, formatted)
    }
  } catch {
    // Ignore storage failures in restricted contexts.
  }
}

export function setRuntimeAdminSiteScopeHeader(scope: AdminSiteScope | null): void {
  activeScopeHeader = scope === null ? null : formatAdminSiteScope(scope)
}

export function getAdminSiteScopeHeader(): string | null {
  if (activeScopeHeader) return activeScopeHeader
  const saved = readSavedAdminSiteScope()
  if (saved !== null) {
    activeScopeHeader = formatAdminSiteScope(saved)
    return activeScopeHeader
  }
  return null
}

function normalizeScopeRequestPath(requestURL: string): string {
  const raw = requestURL.trim()
  if (!raw) return ''
  let path = raw.split(/[?#]/, 1)[0] || ''
  try {
    if (/^https?:\/\//i.test(raw)) {
      path = new URL(raw).pathname
    }
  } catch {
    // Keep split path fallback.
  }
  if (!path.startsWith('/')) {
    path = `/${path}`
  }
  if (path === '/api/v1' || path.startsWith('/api/v1/')) {
    path = path.slice('/api/v1'.length) || '/'
  }
  return path
}

export function shouldAttachAdminSiteScope(requestURL: string): boolean {
  const path = normalizeScopeRequestPath(requestURL)
  return (
    path === '/admin' ||
    path.startsWith('/admin/') ||
    path === '/channel-monitor-v3' ||
    path.startsWith('/channel-monitor-v3/') ||
    path === '/model-plaza' ||
    path.startsWith('/model-plaza/')
  )
}
