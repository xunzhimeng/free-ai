export const SIMPLE_MODE_RESTRICTED_PATHS = [
  '/admin/subscriptions',
  '/admin/redeem',
  '/admin/rankings',
  '/subscriptions',
] as const

export function isSimpleModeRestrictedPath(path: string): boolean {
  return SIMPLE_MODE_RESTRICTED_PATHS.some((restricted) => path.startsWith(restricted))
}
