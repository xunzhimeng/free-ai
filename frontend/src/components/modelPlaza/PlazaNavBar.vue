<template>
  <header class="glass sticky top-0 z-30 border-b shadow-[0_4px_24px_-14px_rgba(15,23,42,0.14)] dark:shadow-[0_10px_30px_-16px_rgba(0,0,0,0.62)]">
    <div class="mx-auto flex h-14 max-w-7xl items-center justify-between gap-3 px-4 sm:px-6 lg:px-8">
      <!-- Left: Brand logo + name -->
      <RouterLink
        to="/home"
        class="flex min-w-0 items-center gap-2.5 transition-opacity hover:opacity-85"
      >
        <template v-if="settings">
          <span
            class="flex h-8 w-8 flex-shrink-0 items-center justify-center overflow-hidden rounded-xl shadow-sm ring-1 ring-gray-900/[0.08] dark:ring-white/10"
            :class="showLogoImage ? 'bg-white dark:bg-dark-800' : 'bg-gradient-to-br from-primary-600 to-primary-700 text-sm font-bold text-white'"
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
          <span class="truncate text-sm font-semibold tracking-[-0.015em] text-gray-900 dark:text-white">
            {{ siteName }}
          </span>
        </template>
        <template v-else>
          <span class="h-8 w-8 flex-shrink-0 animate-pulse rounded-xl bg-gray-200 dark:bg-dark-700" aria-hidden="true"></span>
          <span class="h-4 w-24 animate-pulse rounded bg-gray-200 dark:bg-dark-700" aria-hidden="true"></span>
        </template>
      </RouterLink>

      <!-- Right: Locale + Theme + Console / Sign In -->
      <div class="flex shrink-0 items-center gap-1.5 sm:gap-2">
        <LocaleSwitcher />
        <button
          type="button"
          class="inline-flex h-9 w-9 items-center justify-center rounded-xl text-gray-600 transition-colors hover:bg-gray-900/[0.05] hover:text-gray-900 dark:text-dark-300 dark:hover:bg-white/[0.08] dark:hover:text-white"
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
          class="btn btn-primary h-9 px-3.5 py-0 text-xs font-semibold sm:text-sm"
        >
          {{ t('modelPlaza.nav.backToDashboard') }}
        </RouterLink>
        <RouterLink
          v-else
          :to="{ path: '/login', query: { redirect: '/model-plaza' } }"
          class="btn btn-primary h-9 px-3.5 py-0 text-xs font-semibold sm:text-sm"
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
