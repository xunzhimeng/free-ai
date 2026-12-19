<template>
  <header class="sticky top-0 z-30 border-b border-[rgba(15,23,42,0.068)] bg-[rgba(255,255,255,0.68)] shadow-[0_6px_24px_-14px_rgba(30,27,75,0.14)] backdrop-blur-2xl backdrop-saturate-150 dark:border-white/10 dark:bg-[rgba(26,30,46,0.66)] dark:shadow-[0_12px_30px_-16px_rgba(0,0,0,0.58)]">
    <div class="mx-auto flex h-14 max-w-7xl items-center justify-between gap-3 px-4 sm:px-6 lg:px-8">
      <!-- Left: Brand logo + name -->
      <RouterLink
        to="/home"
        class="flex min-w-0 items-center gap-2.5 transition-opacity hover:opacity-85"
      >
        <template v-if="settings">
          <span
            class="flex h-8 w-8 flex-shrink-0 items-center justify-center overflow-hidden rounded-[11px] ring-1 ring-inset ring-white/40 dark:ring-white/20"
            :class="showLogoImage ? 'bg-white shadow-sm dark:bg-dark-800' : 'text-sm font-bold text-white shadow-[0_6px_16px_-6px_rgba(67,56,202,0.55)]'"
            :style="showLogoImage ? undefined : { background: 'var(--v6-brand-grad, linear-gradient(135deg, #4338CA 0%, #7C3AED 52%, #DB2777 100%))' }"
          >
            <img
              v-if="showLogoImage"
              :src="siteLogo"
              alt="Logo"
              class="h-full w-full object-contain"
              @error="logoFailed = true"
            />
            <span v-else aria-hidden="true">{{ siteInitial }}</span>
          </span>
          <span class="truncate text-sm font-bold tracking-[-0.02em] text-[color:var(--v6-ink,#0F172A)] dark:text-white">
            {{ siteName }}
          </span>
        </template>
        <template v-else>
          <span class="h-8 w-8 flex-shrink-0 animate-pulse rounded-[11px] bg-black/[0.06] dark:bg-white/[0.08]" aria-hidden="true"></span>
          <span class="h-4 w-24 animate-pulse rounded bg-black/[0.06] dark:bg-white/[0.08]" aria-hidden="true"></span>
        </template>
      </RouterLink>

      <!-- Right: Locale + Theme + Console / Sign In -->
      <div class="flex shrink-0 items-center gap-1.5 sm:gap-2">
        <LocaleSwitcher />
        <button
          type="button"
          class="inline-flex h-9 w-9 items-center justify-center rounded-xl text-[color:var(--v6-ink-2,#334155)] transition-colors hover:bg-black/[0.05] hover:text-[color:var(--v6-ink,#0F172A)] dark:text-[color:var(--v6-ink-2,#E2E8F4)] dark:hover:bg-white/[0.09] dark:hover:text-white"
          :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
          :aria-label="isDark ? t('home.switchToLight') : t('home.switchToDark')"
          @click="toggleColorMode"
        >
          <Icon v-if="isDark" name="sun" size="sm" />
          <Icon v-else name="moon" size="sm" />
        </button>
        <RouterLink
          v-if="isAuthenticated"
          :to="backTarget"
          class="btn btn-primary h-9 rounded-xl px-3.5 py-0 text-xs font-semibold sm:text-sm"
        >
          {{ t('modelPlaza.nav.backToDashboard') }}
        </RouterLink>
        <RouterLink
          v-else
          :to="{ path: '/login', query: { redirect: '/model-plaza' } }"
          class="btn btn-primary h-9 rounded-xl px-3.5 py-0 text-xs font-semibold sm:text-sm"
        >
          {{ t('modelPlaza.nav.login') }}
        </RouterLink>
      </div>
    </div>
  </header>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import { sanitizeUrl } from '@/utils/url'
import { useSiteColorMode } from '@/composables/useSiteTheme'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const { isDark, toggle: toggleColorMode } = useSiteColorMode()

const settings = computed(() => appStore.cachedPublicSettings)
const siteName = computed(() => settings.value?.site_name || 'Sub2API')
const siteLogo = computed(() =>
  sanitizeUrl(settings.value?.site_logo || '', { allowRelative: true, allowDataUrl: true })
)
const logoFailed = ref(false)
watch(siteLogo, () => {
  logoFailed.value = false
})
const showLogoImage = computed(() => Boolean(siteLogo.value) && !logoFailed.value)
const siteInitial = computed(() => Array.from(siteName.value.trim())[0]?.toUpperCase() || 'A')

const isAuthenticated = computed(() => authStore.isAuthenticated)
const backTarget = computed(() => (authStore.isAdmin ? '/admin/dashboard' : '/dashboard'))
</script>
