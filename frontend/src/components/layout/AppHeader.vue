<template>
  <header class="sticky top-0 z-30 shrink-0 lg:relative lg:px-5 lg:pt-3">
    <div class="v6-topbar relative flex h-14 w-full items-center justify-between gap-2 rounded-none px-3 sm:px-5 lg:rounded-[18px] lg:px-5">
      <!-- Left: Mobile Menu Toggle + Page Title -->
      <div class="flex min-w-0 items-center gap-2 sm:gap-4">
        <button
          @click="toggleMobileSidebar"
          class="inline-flex h-9 w-9 items-center justify-center rounded-xl text-slate-700 transition-colors hover:bg-gray-900/[0.05] hover:text-slate-900 dark:text-slate-200 dark:hover:bg-white/[0.08] dark:hover:text-white lg:hidden"
          :aria-label="t('common.toggleMenu')"
        >
          <Icon name="menu" size="md" />
        </button>

        <div class="hidden min-w-0 lg:block">
          <h1 class="truncate text-[17px] font-semibold tracking-[-0.025em] text-[color:var(--v6-ink)]">
            {{ pageTitle }}
          </h1>
          <p v-if="pageDescription" class="truncate text-xs text-slate-600 dark:text-slate-300" :title="pageDescription">
            {{ pageDescription }}
          </p>
        </div>
      </div>

      <!-- Right: Utility Controls + Balance + User Dropdown -->
      <div class="flex shrink-0 items-center gap-1.5 sm:gap-2">
        <!-- Admin Site Scope Switcher -->
        <AdminSiteSwitcher v-if="authStore.isAdmin" />

        <!-- Announcement Bell -->
        <AnnouncementBell v-if="user" />

        <!-- Docs Link -->
        <a
          v-if="docUrl"
          :href="docUrl"
          target="_blank"
          rel="noopener noreferrer"
          class="hidden h-9 items-center gap-1.5 rounded-xl px-2.5 text-sm font-medium text-slate-700 transition-colors hover:bg-gray-900/[0.05] hover:text-slate-900 dark:text-slate-200 dark:hover:bg-white/[0.08] dark:hover:text-white sm:inline-flex"
        >
          <Icon name="book" size="sm" />
          <span class="hidden sm:inline">{{ t('nav.docs') }}</span>
        </a>

        <!-- Model Plaza Entry (icon only below sm) -->
        <router-link
          v-if="user && modelPlazaEnabled"
          :to="{ path: '/model-plaza', query: { embedded: '1' } }"
          :title="t('nav.modelPlaza')"
          :aria-label="t('nav.modelPlaza')"
          class="inline-flex h-9 items-center gap-1.5 rounded-xl px-2.5 text-sm font-medium text-slate-700 transition-colors hover:bg-gray-900/[0.05] hover:text-slate-900 dark:text-slate-200 dark:hover:bg-white/[0.08] dark:hover:text-white"
        >
          <Icon name="grid" size="sm" />
          <span class="hidden xl:inline">{{ t('nav.modelPlaza') }}</span>
        </router-link>

        <ThemePicker />

        <!-- Language Switcher -->
        <LocaleSwitcher />

        <!-- Subscription Progress (for users with active subscriptions; not mounted at all when the feature is off) -->
        <SubscriptionProgressMini v-if="user && subscriptionFeatureEnabled" />

        <span v-if="user" class="mx-0.5 hidden h-5 w-px bg-slate-900/[0.16] dark:bg-white/[0.18] sm:block" aria-hidden="true" />

        <!-- Balance Display -->
        <div
          v-if="user"
          class="group relative hidden h-9 min-h-9 items-center gap-2 rounded-xl border border-[color:var(--v6-ctrl-border)] bg-[var(--v6-ctrl-bg)] px-3 [box-shadow:inset_0_1px_0_var(--v6-ctrl-spec)] transition-colors hover:bg-[var(--v6-ctrl-hover)] sm:flex"
        >
          <svg
            class="h-4 w-4 text-[color:var(--v6-ink-2)]"
            fill="none"
            viewBox="0 0 24 24"
            stroke="currentColor"
            stroke-width="1.5"
          >
            <path
              stroke-linecap="round"
              stroke-linejoin="round"
              d="M2.25 18.75a60.07 60.07 0 0115.797 2.101c.727.198 1.453-.342 1.453-1.096V18.75M3.75 4.5v.75A.75.75 0 013 6h-.75m0 0v-.375c0-.621.504-1.125 1.125-1.125H20.25M2.25 6v9m18-10.5v.75c0 .414.336.75.75.75h.75m-1.5-1.5h.375c.621 0 1.125.504 1.125 1.125v9.75c0 .621-.504 1.125-1.125 1.125h-.375m1.5-1.5H21a.75.75 0 00-.75.75v.75m0 0H3.75m0 0h-.375a1.125 1.125 0 01-1.125-1.125V15m1.5 1.5v-.75A.75.75 0 003 15h-.75M15 10.5a3 3 0 11-6 0 3 3 0 016 0zm3 0h.008v.008H18V10.5zm-12 0h.008v.008H6V10.5z"
            />
          </svg>
          <span class="font-sans tabular-nums text-sm font-semibold text-[color:var(--v6-ink)]" data-testid="header-balance">
            {{ formatHeaderMoney(availableBalance) }}
          </span>
          <span
            v-if="rebateBalance > 0"
            class="tabular-nums rounded-full bg-emerald-100 px-1.5 py-0.5 text-[11px] font-medium text-emerald-700 dark:bg-emerald-900/40 dark:text-emerald-200"
            data-testid="header-rebate-badge"
          >
            {{ t('common.rebateShortBadge', { amount: formatHeaderMoney(rebateBalance) }) }}
          </span>
          <span
            v-if="frozenBalance > 0"
            class="tabular-nums rounded-full bg-amber-100 px-1.5 py-0.5 text-xs font-medium text-amber-700 dark:bg-amber-900/40 dark:text-amber-200"
          >
            {{ balanceFrozenLabel }}
          </span>
          <div
            class="glass-popover pointer-events-none absolute right-0 top-full mt-2 hidden w-64 rounded-xl p-3 text-xs group-hover:block"
          >
            <div class="flex items-center justify-between">
              <span class="text-[color:var(--v6-ink-3)]">{{ balanceAvailableText }}</span>
              <span class="font-medium text-[color:var(--v6-ink)]">{{ formatHeaderMoney(availableBalance) }}</span>
            </div>
            <div class="mt-2 flex items-center justify-between">
              <span class="text-[color:var(--v6-ink-3)]">{{ balanceFrozenText }}</span>
              <span class="font-medium text-amber-700 dark:text-amber-200">{{ formatHeaderMoney(frozenBalance) }}</span>
            </div>
            <div class="mt-2 border-t border-[color:var(--v6-line)] pt-2">
              <div class="flex items-center justify-between">
                <span class="text-[color:var(--v6-ink-3)]">{{ balanceTotalText }}</span>
                <span class="font-semibold text-[color:var(--v6-ink)]">{{ formatHeaderMoney(totalBalance) }}</span>
              </div>
            </div>
            <div v-if="rebateBalance > 0 || rebateFrozenBalance > 0" class="mt-2 border-t border-[color:var(--v6-line)] pt-2">
              <div class="flex items-center justify-between">
                <span class="text-emerald-700 dark:text-emerald-300">{{ t('common.rebateBalance') }}</span>
                <span class="font-semibold tabular-nums text-emerald-700 dark:text-emerald-300">{{ formatHeaderMoney(rebateBalance) }}</span>
              </div>
              <div v-if="showRebateBreakdown" class="mt-1 space-y-0.5 text-[11px] text-[color:var(--v6-ink-3)]">
                <div class="flex items-center justify-between">
                  <span>{{ t('common.rebateBreakdownAffiliate') }}</span>
                  <span class="tabular-nums">{{ formatHeaderMoney(rebateBreakdown.affiliate) }}</span>
                </div>
                <div class="flex items-center justify-between">
                  <span>{{ t('common.rebateBreakdownFirstRecharge') }}</span>
                  <span class="tabular-nums">{{ formatHeaderMoney(rebateBreakdown.first_recharge) }}</span>
                </div>
              </div>
              <p v-if="rebateNextExpireAt" class="mt-1 text-[11px] text-amber-600 dark:text-amber-300">
                {{ t('common.rebateNextExpire', { amount: formatHeaderMoney(rebateNextExpireAmount), time: formatDateTime(rebateNextExpireAt) }) }}
              </p>
              <p class="mt-0.5 text-[10px] text-[color:var(--v6-ink-3)]">
                {{ t('common.rebateNonWithdrawable') }}
              </p>
            </div>
          </div>
        </div>

        <!-- User Dropdown -->
        <div v-if="user" class="relative" ref="dropdownRef">
          <button
            @click="toggleDropdown"
            class="flex min-h-9 items-center gap-2 rounded-xl px-1.5 py-0.5 transition-colors hover:bg-gray-900/[0.05] dark:hover:bg-white/[0.08]"
            :aria-label="t('common.userMenu')"
          >
            <div
              class="flex h-8 w-8 shrink-0 items-center justify-center overflow-hidden rounded-xl text-sm font-medium text-white shadow-sm"
              style="background: var(--v6-brand-grad);"
            >
              <img
                v-if="avatarUrl"
                :src="avatarUrl"
                :alt="displayName"
                class="h-full w-full object-cover"
              >
              <span v-else>{{ userInitials }}</span>
            </div>
            <div class="hidden text-left leading-tight md:block">
              <div class="text-sm font-medium leading-tight text-[color:var(--v6-ink)]">
                {{ displayName }}
              </div>
              <div class="text-[11px] leading-tight text-[color:var(--v6-ink-3)]">
                {{ t('admin.users.roles.' + user.role) }}
              </div>
            </div>
            <Icon name="chevronDown" size="sm" class="hidden text-[color:var(--v6-ink-3)] md:block" />
          </button>

          <!-- Dropdown Menu -->
          <transition name="dropdown">
            <div v-if="dropdownOpen" class="dropdown right-0 mt-2 w-56">
              <!-- User Info -->
              <div class="border-b border-[color:var(--v6-line)] px-4 py-3">
                <div class="text-sm font-medium text-[color:var(--v6-ink)]">
                  {{ displayName }}
                </div>
                <div class="text-xs text-[color:var(--v6-ink-3)]">{{ user.email }}</div>
                <div class="mt-2 flex items-center gap-2">
                  <button
                    type="button"
                    :aria-label="t('common.copyUserId', { id: user.id })"
                    :title="t('common.copyUserId', { id: user.id })"
                    class="inline-flex min-w-0 items-center gap-1.5 rounded text-xs text-[color:var(--v6-ink-3)] transition-colors hover:text-primary-600 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 dark:hover:text-primary-400"
                    @click="copyToClipboard(String(user.id))"
                  >
                    <span>{{ t('common.userId') }}: {{ user.id }}</span>
                    <Icon name="copy" size="sm" class="shrink-0" aria-hidden="true" />
                  </button>
                  <NewFeatureBadge
                    v-if="authStore.isAdmin"
                    :notice-id="NEW_FEATURE_NOTICES.userIdCopy"
                    :user-id="user.id"
                  />
                </div>
              </div>

              <!-- Balance (mobile only) -->
              <div class="border-b border-[color:var(--v6-line)] px-4 py-2 sm:hidden">
                <div class="text-xs text-[color:var(--v6-ink-3)]">
                  {{ t('common.balance') }}
                </div>
                <div class="font-sans tabular-nums text-sm font-semibold text-[color:var(--v6-ink)]">
                  {{ formatHeaderMoney(availableBalance) }}
                </div>
                <div v-if="frozenBalance > 0" class="mt-1 text-xs text-amber-600 dark:text-amber-300">
                  {{ balanceFrozenText }} {{ formatHeaderMoney(frozenBalance) }}
                </div>
                <div v-if="rebateBalance > 0" class="mt-1.5 border-t border-[color:var(--v6-line)] pt-1.5 text-xs">
                  <div class="flex items-center justify-between text-emerald-700 dark:text-emerald-300">
                    <span>{{ t('common.rebateBalance') }}</span>
                    <span class="font-semibold tabular-nums">{{ formatHeaderMoney(rebateBalance) }}</span>
                  </div>
                  <div v-if="rebateNextExpireAt" class="mt-0.5 text-[11px] text-amber-600 dark:text-amber-300">
                    {{ t('common.rebateNextExpire', { amount: formatHeaderMoney(rebateNextExpireAmount), time: formatDateTime(rebateNextExpireAt) }) }}
                  </div>
                </div>
              </div>

              <div class="py-1">
                <router-link to="/profile" @click="closeDropdown" class="dropdown-item">
                  <Icon name="user" size="sm" />
                  {{ t('nav.profile') }}
                </router-link>

                <router-link to="/keys" @click="closeDropdown" class="dropdown-item">
                  <Icon name="key" size="sm" />
                  {{ t('nav.apiKeys') }}
                </router-link>

                <router-link
                  v-if="rankingsEnabled && dropdownRankLabel"
                  to="/rankings"
                  @click="closeDropdown"
                  class="dropdown-item"
                  data-testid="yesterday-site-rank"
                >
                  <Icon name="trophy" size="sm" aria-hidden="true" />
                  <span>{{ dropdownRankLabel }}</span>
                </router-link>
                <div v-else-if="yesterdaySiteRank" class="dropdown-item" data-testid="yesterday-site-rank">
                  <Icon name="trophy" size="sm" aria-hidden="true" />
                  <span>{{ t('common.yesterdaySiteRank', { rank: yesterdaySiteRank.rank }) }}</span>
                </div>

                <a
                  v-if="authStore.isAdmin"
                  href="https://github.com/Wei-Shaw/sub2api"
                  target="_blank"
                  rel="noopener noreferrer"
                  @click="closeDropdown"
                  class="dropdown-item"
                >
                  <svg class="h-4 w-4" fill="currentColor" viewBox="0 0 24 24">
                    <path
                      fill-rule="evenodd"
                      clip-rule="evenodd"
                      d="M12 2C6.477 2 2 6.477 2 12c0 4.42 2.865 8.17 6.839 9.49.5.092.682-.217.682-.482 0-.237-.008-.866-.013-1.7-2.782.604-3.369-1.34-3.369-1.34-.454-1.156-1.11-1.464-1.11-1.464-.908-.62.069-.608.069-.608 1.003.07 1.531 1.03 1.531 1.03.892 1.529 2.341 1.087 2.91.831.092-.646.35-1.086.636-1.336-2.22-.253-4.555-1.11-4.555-4.943 0-1.091.39-1.984 1.029-2.683-.103-.253-.446-1.27.098-2.647 0 0 .84-.269 2.75 1.025A9.578 9.578 0 0112 6.836c.85.004 1.705.114 2.504.336 1.909-1.294 2.747-1.025 2.747-1.025.546 1.377.203 2.394.1 2.647.64.699 1.028 1.592 1.028 2.683 0 3.842-2.339 4.687-4.566 4.935.359.309.678.919.678 1.852 0 1.336-.012 2.415-.012 2.743 0 .267.18.578.688.48C19.138 20.167 22 16.418 22 12c0-5.523-4.477-10-10-10z"
                    />
                  </svg>
                  {{ t('nav.github') }}
                </a>

              </div>

              <!-- Contact Support (only show if configured) -->
              <div
                v-if="contactInfo"
                class="border-t border-[color:var(--v6-line)] px-4 py-2.5"
              >
                <div class="flex items-center gap-2 text-xs text-[color:var(--v6-ink-3)]">
                  <svg
                    class="h-3.5 w-3.5 flex-shrink-0"
                    fill="none"
                    viewBox="0 0 24 24"
                    stroke="currentColor"
                    stroke-width="1.5"
                  >
                    <path
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      d="M20.25 8.511c.884.284 1.5 1.128 1.5 2.097v4.286c0 1.136-.847 2.1-1.98 2.193-.34.027-.68.052-1.02.072v3.091l-3-3c-1.354 0-2.694-.055-4.02-.163a2.115 2.115 0 01-.825-.242m9.345-8.334a2.126 2.126 0 00-.476-.095 48.64 48.64 0 00-8.048 0c-1.131.094-1.976 1.057-1.976 2.192v4.286c0 .837.46 1.58 1.155 1.951m9.345-8.334V6.637c0-1.621-1.152-3.026-2.76-3.235A48.455 48.455 0 0011.25 3c-2.115 0-4.198.137-6.24.402-1.608.209-2.76 1.614-2.76 3.235v6.226c0 1.621 1.152 3.026 2.76 3.235.577.075 1.157.14 1.74.194V21l4.155-4.155"
                    />
                  </svg>
                  <span>{{ t('common.contactSupport') }}:</span>
                  <span class="font-medium text-gray-700 dark:text-gray-300">{{
                    contactInfo
                  }}</span>
                </div>
              </div>

              <div v-if="showOnboardingButton" class="border-t border-[color:var(--v6-line)] py-1">
                <button @click="handleReplayGuide" class="dropdown-item w-full">
                  <svg class="h-4 w-4" fill="currentColor" viewBox="0 0 24 24">
                    <path
                      d="M12 2a10 10 0 100 20 10 10 0 000-20zm0 14a1 1 0 110 2 1 1 0 010-2zm1.07-7.75c0-.6-.49-1.25-1.32-1.25-.7 0-1.22.4-1.43 1.02a1 1 0 11-1.9-.62A3.41 3.41 0 0111.8 5c2.02 0 3.25 1.4 3.25 2.9 0 2-1.83 2.55-2.43 3.12-.43.4-.47.75-.47 1.23a1 1 0 01-2 0c0-1 .16-1.82 1.1-2.7.69-.64 1.82-1.05 1.82-2.06z"
                    />
                  </svg>
                  {{ $t('onboarding.restartTour') }}
                </button>
              </div>

              <div class="border-t border-[color:var(--v6-line)] py-1">
                <button
                  @click="handleLogout"
                  class="dropdown-item w-full text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/20"
                >
                  <svg
                    class="h-4 w-4"
                    fill="none"
                    viewBox="0 0 24 24"
                    stroke="currentColor"
                    stroke-width="1.5"
                  >
                    <path
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      d="M15.75 9V5.25A2.25 2.25 0 0013.5 3h-6a2.25 2.25 0 00-2.25 2.25v13.5A2.25 2.25 0 007.5 21h6a2.25 2.25 0 002.25-2.25V15M12 9l-3 3m0 0l3 3m-3-3h12.75"
                    />
                  </svg>
                  {{ t('nav.logout') }}
                </button>
              </div>
            </div>
          </transition>
        </div>
      </div>
    </div>
  </header>
</template>

<script setup lang="ts">
import ThemePicker from './ThemePicker.vue'
import AdminSiteSwitcher from './AdminSiteSwitcher.vue'
import { ref, computed, onMounted, onBeforeUnmount } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAppStore, useAuthStore, useOnboardingStore } from '@/stores'
import { useAdminSettingsStore } from '@/stores/adminSettings'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import SubscriptionProgressMini from '@/components/common/SubscriptionProgressMini.vue'
import AnnouncementBell from '@/components/common/AnnouncementBell.vue'
import NewFeatureBadge from '@/components/common/NewFeatureBadge.vue'
import Icon from '@/components/icons/Icon.vue'
import { useCustomerSummary } from '@/composables/useCustomerSummary'
import { useClipboard } from '@/composables/useClipboard'
import { NEW_FEATURE_NOTICES } from '@/constants/newFeatureNotices'
import { sanitizeUrl } from '@/utils/url'
import { formatDateTime } from '@/utils/format'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { resolveRouteMetaKeys } from '@/router/title'
import { resolveSiteBillingMode } from '@/utils/siteBillingMode'
import { getCustomMenuLabel } from '@/utils/customMenu'

const router = useRouter()
const route = useRoute()
const { t, locale } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const adminSettingsStore = useAdminSettingsStore()
const onboardingStore = useOnboardingStore()
const { copyToClipboard } = useClipboard()

const dropdownOpen = ref(false)
// Share the dashboard and billing snapshot so opening the menu never starts a ranking query.
const { stats: customerSummary, refresh: refreshCustomerSummary } = useCustomerSummary()
const beijingCalendar = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit' })
const yesterdaySiteRank = computed(() => {
  const entry = customerSummary.value?.yesterday_site_rank
  if (!dropdownOpen.value || !entry || !Number.isSafeInteger(entry.rank) || entry.rank <= 0) return null
  const parts = beijingCalendar.formatToParts(Date.now() - 86_400_000)
  const part = (type: string) => parts.find(p => p.type === type)?.value
  return entry.day === `${part('year')}-${part('month')}-${part('day')}` ? entry : null
})
const user = computed(() => authStore.user)
const dropdownRef = ref<HTMLElement | null>(null)
const contactInfo = computed(() => appStore.contactInfo)
const docUrl = computed(() => sanitizeUrl(appStore.docUrl))
const modelPlazaEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))
const rankingsEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.rankings))
const dropdownRankLabel = computed(() => {
  const summary = customerSummary.value?.site_rank_summary
  if (dropdownOpen.value && summary && summary.rank && summary.rank > 0) {
    return t('rankings.dropdownRank', { rank: summary.rank })
  }
  if (yesterdaySiteRank.value) {
    return t('common.yesterdaySiteRank', { rank: yesterdaySiteRank.value.rank })
  }
  return ''
})
const avatarUrl = computed(() => user.value?.avatar_url?.trim() || '')
const availableBalance = computed(() => Number(user.value?.balance || 0))
const frozenBalance = computed(() => Number(user.value?.frozen_balance || 0))
const totalBalance = computed(() => availableBalance.value + frozenBalance.value)
const rebateBalance = computed(() => Number(user.value?.rebate_balance || 0))
const rebateFrozenBalance = computed(() => Number(user.value?.rebate_frozen_balance || 0))
const rebateNextExpireAmount = computed(() => Number(user.value?.rebate_next_expire_amount || 0))
const rebateNextExpireAt = computed(() => user.value?.rebate_next_expire_at || null)
const rebateBreakdown = computed(() => ({
  affiliate: Number(user.value?.rebate_balance_breakdown?.affiliate || 0),
  first_recharge: Number(user.value?.rebate_balance_breakdown?.first_recharge || 0),
}))
const showRebateBreakdown = computed(() => rebateBreakdown.value.first_recharge > 0)
const balanceAvailableText = computed(() => t('common.availableBalance') === 'common.availableBalance' ? '可用余额' : t('common.availableBalance'))
const balanceFrozenText = computed(() => t('common.frozenBalance') === 'common.frozenBalance' ? '冻结金额' : t('common.frozenBalance'))
const balanceTotalText = computed(() => t('common.totalBalance') === 'common.totalBalance' ? '总余额' : t('common.totalBalance'))
const balanceFrozenLabel = computed(() => `${balanceFrozenText.value} ${formatHeaderMoney(frozenBalance.value)}`)

// 只在标准模式的管理员下显示新手引导按钮
const showOnboardingButton = computed(() => {
  return !authStore.isSimpleMode && user.value?.role === 'admin'
})

const userInitials = computed(() => {
  if (!user.value) return ''
  // Prefer username, fallback to email
  if (user.value.username) {
    return user.value.username.substring(0, 2).toUpperCase()
  }
  if (user.value.email) {
    // Get the part before @ and take first 2 chars
    const localPart = user.value.email.split('@')[0]
    return localPart.substring(0, 2).toUpperCase()
  }
  return ''
})

const displayName = computed(() => {
  if (!user.value) return ''
  return user.value.username || user.value.email?.split('@')[0] || ''
})

// 订阅功能关闭时不挂载顶栏订阅徽章（组件 onMounted 会拉取订阅接口）。
const subscriptionFeatureEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.subscription))

// /purchase 的标题/描述随站点计费模式切换，与 document.title 共用同一解析。
const routeMetaKeys = computed(() => resolveRouteMetaKeys(route, {
  billingMode: resolveSiteBillingMode(appStore.cachedPublicSettings),
}))

const pageTitle = computed(() => {
  // For custom pages, use the menu item's label instead of generic "自定义页面"
  if (route.name === 'CustomPage') {
    const id = route.params.id as string
    const publicItems = appStore.cachedPublicSettings?.custom_menu_items ?? []
    const menuItem = publicItems.find((item) => item.id === id)
      ?? (authStore.isAdmin ? adminSettingsStore.customMenuItems.find((item) => item.id === id) : undefined)
    if (menuItem) return getCustomMenuLabel(menuItem, locale.value)
  }
  const titleKey = routeMetaKeys.value.titleKey
  if (titleKey) {
    return t(titleKey)
  }
  return (route.meta.title as string) || ''
})

const pageDescription = computed(() => {
  const descKey = routeMetaKeys.value.descriptionKey
  if (descKey) {
    return t(descKey)
  }
  return (route.meta.description as string) || ''
})

function toggleMobileSidebar() {
  appStore.toggleMobileSidebar()
}

function toggleDropdown() {
  dropdownOpen.value = !dropdownOpen.value
}

function closeDropdown() {
  dropdownOpen.value = false
}

async function handleLogout() {
  closeDropdown()
  try {
    await authStore.logout()
  } catch (error) {
    // Ignore logout errors - still redirect to login
    console.error('Logout error:', error)
  }
  await router.push('/login')
}

function handleReplayGuide() {
  closeDropdown()
  onboardingStore.replay()
}

function formatHeaderMoney(value: number) {
  if (!Number.isFinite(value)) return '$0.00'
  return `$${value.toFixed(2)}`
}

function handleClickOutside(event: MouseEvent) {
  if (dropdownRef.value && !dropdownRef.value.contains(event.target as Node)) {
    closeDropdown()
  }
}

onMounted(() => {
  document.addEventListener('click', handleClickOutside)
  if (user.value && !authStore.isAdmin && !authStore.isSimpleMode && !appStore.backendModeEnabled) {
    void refreshCustomerSummary()
  }
})

onBeforeUnmount(() => {
  document.removeEventListener('click', handleClickOutside)
})
</script>

<style scoped>
.dropdown-enter-active,
.dropdown-leave-active {
  transition: all 0.2s ease;
}

.dropdown-enter-from,
.dropdown-leave-to {
  opacity: 0;
  transform: scale(0.95) translateY(-4px);
}
</style>
