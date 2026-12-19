import { computed, ref } from 'vue'
import { keysAPI } from '@/api/keys'
import { useAuthStore } from '@/stores/auth'

const CACHE_TTL_MS = 5 * 60_000
const ERROR_BACKOFF_MS = 60_000
const loaded = ref(false)
const loading = ref(false)
const hasAllowedBatchImageKey = ref(false)
let pendingLoad: Promise<boolean> | null = null
let pendingUserKey: string | null = null
let cachedUserKey: string | null = null
let cacheExpiresAt = 0
let errorBackoffUntil = 0
let requestSeq = 0

function getUserCacheKey(authStore: ReturnType<typeof useAuthStore>): string {
  return authStore.user?.id !== undefined ? `user:${authStore.user.id}` : 'authenticated'
}

function resetCacheState() {
  loaded.value = false
  hasAllowedBatchImageKey.value = false
  cachedUserKey = null
  cacheExpiresAt = 0
  errorBackoffUntil = 0
}

async function loadBatchImageAccess(force = false): Promise<boolean> {
  const authStore = useAuthStore()
  if (!authStore.isAuthenticated) {
    requestSeq += 1
    pendingLoad = null
    pendingUserKey = null
    loading.value = false
    resetCacheState()
    loaded.value = true
    return false
  }

  const userKey = getUserCacheKey(authStore)
  if (cachedUserKey !== userKey) {
    requestSeq += 1
    pendingLoad = null
    pendingUserKey = null
    loading.value = false
    resetCacheState()
    cachedUserKey = userKey
  }

  const now = Date.now()
  if (!force) {
    if (loaded.value && now < cacheExpiresAt) {
      return hasAllowedBatchImageKey.value
    }
    if (!loaded.value && now < errorBackoffUntil) {
      return false
    }
    if (pendingLoad && pendingUserKey === userKey) {
      return pendingLoad
    }
  }

  const seq = ++requestSeq
  loading.value = true
  pendingUserKey = userKey
  const request = keysAPI.getBatchImageAccess()
    .then((response) => {
      const allowed = response.has_access === true
      if (seq === requestSeq) {
        hasAllowedBatchImageKey.value = allowed
        loaded.value = true
        cacheExpiresAt = Date.now() + CACHE_TTL_MS
        errorBackoffUntil = 0
      }
      return allowed
    })
    .catch(() => {
      if (seq === requestSeq) {
        hasAllowedBatchImageKey.value = false
        loaded.value = false
        cacheExpiresAt = 0
        errorBackoffUntil = Date.now() + ERROR_BACKOFF_MS
      }
      return false
    })
    .finally(() => {
      if (seq === requestSeq) {
        loading.value = false
        pendingLoad = null
        pendingUserKey = null
      }
    })

  pendingLoad = request
  return request
}

export function useBatchImageAccess() {
  const canUseBatchImage = computed(() => hasAllowedBatchImageKey.value)

  return {
    canUseBatchImage,
    batchImageAccessLoaded: computed(() => loaded.value),
    batchImageAccessLoading: computed(() => loading.value),
    refreshBatchImageAccess: loadBatchImageAccess,
  }
}
