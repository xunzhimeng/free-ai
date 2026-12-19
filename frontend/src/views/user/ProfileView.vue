<template>
  <AppLayout>
    <div
      data-testid="profile-shell"
      class="mx-auto max-w-[950px] space-y-6"
    >
      <ProfileInfoCard
        :user="user"
        :linuxdo-enabled="linuxdoOAuthEnabled"
        :dingtalk-enabled="dingtalkOAuthEnabled"
        :oidc-enabled="oidcOAuthEnabled"
        :oidc-provider-name="oidcOAuthProviderName"
        :wechat-enabled="wechatOAuthEnabled"
        :wechat-open-enabled="wechatOAuthOpenEnabled"
        :wechat-mp-enabled="wechatOAuthMPEnabled"
      />

      <div
        v-if="contactInfo"
        class="card border-primary-200 bg-primary-50 p-6 dark:bg-primary-900/20"
      >
        <div class="flex items-center gap-4">
          <div class="rounded-xl bg-primary-100 p-3 text-primary-600">
            <Icon name="chat" size="lg" />
          </div>
          <div>
            <h3 class="font-semibold text-primary-800 dark:text-primary-200">
              {{ t('common.contactSupport') }}
            </h3>
            <p class="text-sm font-medium">{{ contactInfo }}</p>
          </div>
        </div>
      </div>

      <ProfileQQBotCard />
      <SecurityRecords />
      <ProfilePasswordForm />

      <ProfileBalanceNotifyCard
        v-if="user && balanceLowNotifyEnabled"
        :enabled="user.balance_notify_enabled ?? true"
        :threshold="user.balance_notify_threshold"
        :extra-emails="user.balance_notify_extra_emails ?? []"
        :system-default-threshold="systemDefaultThreshold"
        :user-email="user.email"
      />

      <ProfileTotpCard />
      <ProfilePasskeyCard :enabled="passkeyEnabled" />

      <section class="card p-6" data-testid="profile-appearance-card">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
          <div class="flex items-center gap-3">
            <div class="flex h-9 w-9 items-center justify-center rounded-xl bg-primary-500/[0.12] text-primary-700 dark:bg-primary-400/15 dark:text-primary-300">
              <Icon name="sparkles" size="sm" />
            </div>
            <div>
              <h2 class="text-base font-semibold text-gray-900 dark:text-white">
                {{ isZh ? '外观与个性化' : 'Appearance & Personalization' }}
              </h2>
              <p class="text-xs text-gray-500 dark:text-dark-400">
                {{ isZh ? '仅保存在当前浏览器，可随时恢复站点默认主题。' : 'Saved locally in this browser. Reset any time.' }}
              </p>
            </div>
          </div>
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            data-testid="profile-theme-reset"
            @click="resetPersonalPreferences"
          >
            <Icon name="refresh" size="xs" />
            {{ isZh ? '恢复站点默认' : 'Reset defaults' }}
          </button>
        </div>

        <div class="space-y-4">
          <fieldset>
            <legend class="mb-2 text-xs font-medium text-gray-500 dark:text-dark-400">
              {{ isZh ? '主题色' : 'Accent color' }}
            </legend>
            <div class="flex flex-wrap gap-2">
              <button
                type="button"
                class="inline-flex min-h-9 items-center gap-2 rounded-xl border px-3 py-1.5 text-xs font-medium transition-all"
                :class="preset === null
                  ? 'border-primary-500/50 bg-primary-500/10 text-primary-700 dark:border-primary-400/50 dark:bg-primary-400/15 dark:text-primary-300'
                  : 'border-gray-200/80 text-gray-700 hover:bg-gray-900/[0.04] dark:border-white/10 dark:text-gray-200 dark:hover:bg-white/[0.06]'"
                @click="setPreset(null)"
              >
                {{ isZh ? '跟随站点' : 'Site default' }}
              </button>
              <button
                v-for="item in THEME_PRESETS"
                :key="item.id"
                type="button"
                class="inline-flex min-h-9 items-center gap-2 rounded-xl border px-3 py-1.5 text-xs font-medium transition-all"
                :class="preset === item.id
                  ? 'bg-primary-500/10 text-gray-900 shadow-sm dark:bg-primary-400/15 dark:text-white'
                  : 'border-gray-200/80 text-gray-700 hover:bg-gray-900/[0.04] dark:border-white/10 dark:text-gray-200 dark:hover:bg-white/[0.06]'"
                :style="{ borderColor: preset === item.id ? presetSwatch(item) : undefined }"
                :data-testid="`profile-preset-${item.id}`"
                @click="setPreset(item.id)"
              >
                <span class="h-3 w-3 shrink-0 rounded-full" :style="{ background: presetSwatch(item) }" aria-hidden="true" />
                {{ isZh ? item.zh : item.en }}
              </button>
            </div>
          </fieldset>

          <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <fieldset>
              <legend class="mb-2 text-xs font-medium text-gray-500 dark:text-dark-400">
                {{ isZh ? '明暗模式' : 'Color mode' }}
              </legend>
              <div class="grid grid-cols-3 gap-1 rounded-xl bg-gray-900/[0.05] p-1 dark:bg-white/[0.06]">
                <button
                  v-for="mode in modeOptions"
                  :key="mode.id"
                  type="button"
                  class="rounded-lg px-2 py-1.5 text-xs font-medium transition-all"
                  :class="modePreference === mode.id
                    ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                    : 'text-gray-600 hover:text-gray-900 dark:text-dark-300 dark:hover:text-white'"
                  @click="setColorMode(mode.id)"
                >
                  {{ isZh ? mode.zh : mode.en }}
                </button>
              </div>
            </fieldset>

            <fieldset>
              <legend class="mb-2 text-xs font-medium text-gray-500 dark:text-dark-400">
                {{ isZh ? '玻璃质感' : 'Glass surface' }}
              </legend>
              <div class="grid grid-cols-3 gap-1 rounded-xl bg-gray-900/[0.05] p-1 dark:bg-white/[0.06]">
                <button
                  v-for="option in glassOptions"
                  :key="option.id"
                  type="button"
                  class="rounded-lg px-2 py-1.5 text-xs font-medium transition-all"
                  :class="glassIntensity === option.id
                    ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                    : 'text-gray-600 hover:text-gray-900 dark:text-dark-300 dark:hover:text-white'"
                  :data-testid="`profile-glass-${option.id}`"
                  @click="setGlassIntensity(option.id)"
                >
                  {{ isZh ? option.zh : option.en }}
                </button>
              </div>
            </fieldset>

            <fieldset>
              <legend class="mb-2 text-xs font-medium text-gray-500 dark:text-dark-400">
                {{ isZh ? '信息密度' : 'Density' }}
              </legend>
              <div class="grid grid-cols-2 gap-1 rounded-xl bg-gray-900/[0.05] p-1 dark:bg-white/[0.06]">
                <button
                  v-for="option in densityOptions"
                  :key="option.id"
                  type="button"
                  class="rounded-lg px-2 py-1.5 text-xs font-medium transition-all"
                  :class="density === option.id
                    ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                    : 'text-gray-600 hover:text-gray-900 dark:text-dark-300 dark:hover:text-white'"
                  :data-testid="`profile-density-${option.id}`"
                  @click="setDensity(option.id)"
                >
                  {{ isZh ? option.zh : option.en }}
                </button>
              </div>
            </fieldset>

            <fieldset>
              <legend class="mb-2 text-xs font-medium text-gray-500 dark:text-dark-400">
                {{ isZh ? '圆角' : 'Radius' }}
              </legend>
              <div class="grid grid-cols-3 gap-1 rounded-xl bg-gray-900/[0.05] p-1 dark:bg-white/[0.06]">
                <button
                  v-for="option in radiusOptions"
                  :key="option.id"
                  type="button"
                  class="rounded-lg px-2 py-1.5 text-xs font-medium transition-all"
                  :class="radius === option.id
                    ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                    : 'text-gray-600 hover:text-gray-900 dark:text-dark-300 dark:hover:text-white'"
                  @click="setRadius(option.id)"
                >
                  {{ isZh ? option.zh : option.en }}
                </button>
              </div>
            </fieldset>
          </div>
        </div>
      </section>

      <div class="card divide-y divide-gray-100/80 dark:divide-dark-700/70" data-testid="profile-quick-links">
        <router-link
          to="/settings/app-grants"
          class="flex items-center justify-between gap-3 px-6 py-4 text-sm font-medium text-gray-700 transition-colors hover:bg-gray-50 dark:text-gray-200 dark:hover:bg-dark-800/60"
        >
          <span class="flex items-center gap-3">
            <Icon name="key" size="sm" class="text-gray-400" />
            {{ t('apps.grants') }}
          </span>
          <Icon name="chevronRight" size="sm" class="text-gray-400" />
        </router-link>
        <router-link
          to="/security-records"
          class="flex items-center justify-between gap-3 px-6 py-4 text-sm font-medium text-gray-700 transition-colors hover:bg-gray-50 dark:text-gray-200 dark:hover:bg-dark-800/60"
        >
          <span class="flex items-center gap-3">
            <Icon name="shield" size="sm" class="text-gray-400" />
            {{ t('securityRecords.title') }}
          </span>
          <Icon name="chevronRight" size="sm" class="text-gray-400" />
        </router-link>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Icon } from '@/components/icons'
import AppLayout from '@/components/layout/AppLayout.vue'
import ProfileBalanceNotifyCard from '@/components/user/profile/ProfileBalanceNotifyCard.vue'
import ProfileInfoCard from '@/components/user/profile/ProfileInfoCard.vue'
import ProfileQQBotCard from '@/components/user/profile/ProfileQQBotCard.vue'
import SecurityRecords from '@/features/security-penalties/SecurityRecords.vue'
import ProfilePasswordForm from '@/components/user/profile/ProfilePasswordForm.vue'
import ProfileTotpCard from '@/components/user/profile/ProfileTotpCard.vue'
import ProfilePasskeyCard from '@/components/user/profile/ProfilePasskeyCard.vue'
import { isWeChatWebOAuthEnabled } from '@/api/auth'
import { THEME_PRESETS, useSiteColorMode, useSiteTheme } from '@/composables/useSiteTheme'
import { paletteHex } from '@/theme/palettes'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'

const { t, locale } = useI18n()
const isZh = computed(() => (locale?.value ?? 'zh').startsWith('zh'))
const {
  preset, setPreset,
  glassIntensity, setGlassIntensity,
  density, setDensity,
  radius, setRadius,
  resetPersonalPreferences
} = useSiteTheme()
const { preference: modePreference, setPreference: setColorMode } = useSiteColorMode()
const modeOptions = [
  { id: 'light', zh: '浅色', en: 'Light' },
  { id: 'dark', zh: '深色', en: 'Dark' },
  { id: 'system', zh: '系统', en: 'System' }
] as const
const glassOptions = [
  { id: 'off', zh: '关闭', en: 'Off' },
  { id: 'subtle', zh: '轻柔', en: 'Subtle' },
  { id: 'frosted', zh: '磨砂', en: 'Frosted' }
] as const
const densityOptions = [
  { id: 'comfortable', zh: '舒适', en: 'Comfy' },
  { id: 'compact', zh: '紧凑', en: 'Dense' }
] as const
const radiusOptions = [
  { id: 0.25, zh: '方', en: 'S' },
  { id: 0.375, zh: '中', en: 'M' },
  { id: 0.5, zh: '圆', en: 'L' }
] as const
const presetSwatch = (item: typeof THEME_PRESETS[number]) =>
  paletteHex(item.primary === 'black' ? 'neutral' : item.primary, 600)
const appStore = useAppStore()
const authStore = useAuthStore()
const user = computed(() => authStore.user)

const contactInfo = ref('')
const balanceLowNotifyEnabled = ref(false)
const systemDefaultThreshold = ref(0)
const linuxdoOAuthEnabled = ref(false)
const dingtalkOAuthEnabled = ref(false)
const wechatOAuthEnabled = ref(false)
const wechatOAuthOpenEnabled = ref<boolean | undefined>(undefined)
const wechatOAuthMPEnabled = ref<boolean | undefined>(undefined)
const oidcOAuthEnabled = ref(false)
const oidcOAuthProviderName = ref('OIDC')
const passkeyEnabled = ref(false)

onMounted(async () => {
  const profileRefresh = authStore.refreshUser().catch((error) => {
    console.error('Failed to refresh profile:', error)
  })

  const settingsLoad = appStore.fetchPublicSettings()
    .then((settings) => {
      if (!settings) {
        return
      }
      contactInfo.value = settings.contact_info || ''
      balanceLowNotifyEnabled.value = settings.balance_low_notify_enabled ?? false
      systemDefaultThreshold.value = settings.balance_low_notify_threshold ?? 0
      linuxdoOAuthEnabled.value = settings.linuxdo_oauth_enabled ?? false
      dingtalkOAuthEnabled.value = settings.dingtalk_oauth_enabled ?? false
      wechatOAuthEnabled.value = isWeChatWebOAuthEnabled(settings)
      wechatOAuthOpenEnabled.value = typeof settings.wechat_oauth_open_enabled === 'boolean'
        ? settings.wechat_oauth_open_enabled
        : undefined
      wechatOAuthMPEnabled.value = typeof settings.wechat_oauth_mp_enabled === 'boolean'
        ? settings.wechat_oauth_mp_enabled
        : undefined
      oidcOAuthEnabled.value = settings.oidc_oauth_enabled ?? false
      oidcOAuthProviderName.value = settings.oidc_oauth_provider_name || 'OIDC'
      passkeyEnabled.value = settings.passkey_enabled === true
    })
    .catch((error) => {
      console.error('Failed to load settings:', error)
    })

  await Promise.all([profileRefresh, settingsLoad])
})
</script>
