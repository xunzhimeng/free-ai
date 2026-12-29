export const SIMPLE_MODE_RESTRICTED_PATHS = [
  '/admin/subscriptions',
  '/admin/redeem',
  '/subscriptions',
  '/rankings',
] as const

export function isSimpleModeRestrictedPath(path: string): boolean {
  return SIMPLE_MODE_RESTRICTED_PATHS.some((restricted) => path.startsWith(restricted))
}
