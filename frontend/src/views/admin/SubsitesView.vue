<template>
  <AppLayout>
    <div class="mx-auto max-w-6xl space-y-6 p-4 sm:p-6">
      <!-- Header & Master Switch -->
      <div class="card p-5">
        <div class="flex flex-wrap items-start justify-between gap-4">
          <div class="space-y-1">
            <h1 class="text-xl font-semibold text-gray-900 dark:text-white">
              {{ t('admin.subsites.title') }}
            </h1>
            <p class="text-sm text-gray-500 dark:text-gray-400">
              {{ t('admin.subsites.description') }}
            </p>
          </div>
          <div class="flex flex-wrap items-center gap-3">
            <div class="flex items-center gap-2 rounded-lg border border-gray-200 px-3 py-2 dark:border-dark-700">
              <span class="text-sm font-medium text-gray-700 dark:text-gray-200">
                {{ t('admin.subsites.masterSwitch') }}
              </span>
              <Toggle
                :model-value="settings.subsites_enabled"
                :disabled="savingSettings"
                @update:model-value="handleToggleEnabled"
              />
            </div>
            <button class="btn btn-secondary" :disabled="loading" @click="loadAll">
              <Icon name="refresh" size="sm" :class="loading ? 'animate-spin' : ''" />
            </button>
            <button class="btn btn-primary" @click="openCreateDialog">
              <Icon name="plus" size="sm" class="mr-1" />
              {{ t('admin.subsites.createSite') }}
            </button>
          </div>
        </div>

        <!-- Concise Multi-Tenant Setup Guide -->
        <div class="mt-4 rounded-lg bg-gray-50 p-3.5 text-xs leading-relaxed text-gray-600 dark:bg-dark-800/70 dark:text-gray-300">
          <div class="font-medium text-gray-800 dark:text-gray-100">
            {{ t('admin.subsites.guideTitle') }}
          </div>
          <ol class="mt-1.5 list-inside list-decimal space-y-1">
            <li>{{ t('admin.subsites.guideStep1') }}</li>
            <li>{{ t('admin.subsites.guideStep2') }}</li>
            <li>{{ t('admin.subsites.guideStep3') }}</li>
            <li>{{ t('admin.subsites.guideStep4') }}</li>
          </ol>
        </div>
      </div>

      <!-- Loading -->
      <div v-if="loading && subsites.length === 0" class="card p-10 text-center text-sm text-gray-500 dark:text-gray-400">
        {{ t('common.loading') }}
      </div>

      <!-- Empty State -->
      <div v-else-if="subsites.length === 0" class="card p-10 text-center">
        <p class="text-sm text-gray-500 dark:text-gray-400">
          {{ t('admin.subsites.empty') }}
        </p>
        <button class="btn btn-primary mt-4" @click="openCreateDialog">
          <Icon name="plus" size="sm" class="mr-1" />
          {{ t('admin.subsites.createSite') }}
        </button>
      </div>

      <!-- Subsite Cards -->
      <div v-else class="space-y-4">
        <div
          v-if="typeof appStore.adminSiteScope === 'number'"
          class="flex items-center justify-between rounded-xl border border-primary-200 bg-primary-50/70 px-4 py-2.5 text-xs text-primary-800 dark:border-primary-800/60 dark:bg-primary-900/20 dark:text-primary-200"
        >
          <span>{{ t('admin.subsites.scopedNotice') }}</span>
          <button
            type="button"
            class="font-medium underline hover:no-underline"
            @click="appStore.setAdminSiteScope('all')"
          >
            {{ t('admin.subsites.showAllSites') }}
          </button>
        </div>
        <div v-if="displayedSubsites.length === 0" class="card p-10 text-center text-sm text-gray-500 dark:text-gray-400">
          {{ t('admin.subsites.empty') }}
        </div>
        <div v-else class="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <div
          v-for="site in displayedSubsites"
          :key="site.id"
          class="card flex flex-col justify-between p-5"
        >
          <div>
            <div class="flex items-start justify-between gap-3">
              <div class="flex min-w-0 items-center gap-3">
                <div class="flex h-11 w-11 flex-shrink-0 items-center justify-center overflow-hidden rounded-xl border border-gray-200 bg-gray-50 dark:border-dark-700 dark:bg-dark-800">
                  <img
                    v-if="site.logo_url"
                    :src="site.logo_url"
                    :alt="site.site_name"
                    class="h-full w-full object-contain"
                  />
                  <Icon v-else name="globe" size="md" class="text-gray-400" />
                </div>
                <div class="min-w-0">
                  <div class="flex items-center gap-2">
                    <h2 class="truncate text-base font-semibold text-gray-900 dark:text-white">
                      {{ site.site_name }}
                    </h2>
                    <span class="text-xs text-gray-400">#{{ site.id }}</span>
                    <span
                      class="rounded-full px-2 py-0.5 text-xs font-medium"
                      :class="statusBadgeClass(site.status)"
                    >
                      {{ statusLabel(site.status) }}
                    </span>
                  </div>
                  <p v-if="site.site_subtitle" class="mt-0.5 truncate text-xs text-gray-500 dark:text-gray-400">
                    {{ site.site_subtitle }}
                  </p>
                </div>
              </div>

              <button
                v-if="site.status !== 'closed'"
                class="btn btn-secondary btn-sm flex-shrink-0"
                @click="toggleSiteStatus(site)"
              >
                {{ site.status === 'active' ? t('admin.subsites.suspend') : t('admin.subsites.activate') }}
              </button>
            </div>

            <!-- Domains preview -->
            <div class="mt-4">
              <div class="mb-1.5 text-xs font-medium text-gray-500 dark:text-gray-400">
                {{ t('admin.subsites.boundDomains') }}
              </div>
              <div v-if="site.domains && site.domains.length > 0" class="flex flex-wrap gap-1.5">
                <span
                  v-for="dom in site.domains"
                  :key="dom.id"
                  class="inline-flex items-center gap-1 rounded-md bg-primary-50 px-2 py-0.5 font-mono text-xs text-primary-700 dark:bg-primary-900/30 dark:text-primary-300"
                >
                  {{ dom.domain }}
                </span>
              </div>
              <p v-else class="text-xs text-amber-600 dark:text-amber-400">
                {{ t('admin.subsites.noDomainsYet') }}
              </p>
            </div>

            <!-- Counts & Feature Badges -->
            <div class="mt-4 flex flex-wrap items-center gap-x-4 gap-y-1.5 border-t border-gray-100 pt-3 text-xs text-gray-500 dark:border-dark-700 dark:text-gray-400">
              <span>{{ t('admin.subsites.groupCount', { count: site.group_count ?? 0 }) }}</span>
              <span>{{ t('admin.subsites.customerCount', { count: site.customer_count ?? 0 }) }}</span>
              <span v-if="site.contact_url" class="truncate">{{ site.contact_url }}</span>
              <span
                v-if="site.payment_enabled === false"
                class="rounded-full bg-amber-50 px-2 py-0.5 font-medium text-amber-700 dark:bg-amber-900/30 dark:text-amber-300"
                data-testid="subsite-payment-disabled-badge"
              >
                {{ t('admin.subsites.paymentDisabledBadge') }}
              </span>
              <span
                v-if="site.custom_menus_enabled === false"
                class="rounded-full bg-gray-100 px-2 py-0.5 font-medium text-gray-700 dark:bg-dark-700 dark:text-gray-300"
                data-testid="subsite-custom-menus-disabled-badge"
              >
                {{ t('admin.subsites.customMenusDisabledBadge') }}
              </span>
            </div>
          </div>

          <!-- Actions -->
          <div class="mt-4 flex flex-wrap gap-2 border-t border-gray-100 pt-3 dark:border-dark-700">
            <button class="btn btn-secondary btn-sm" @click="openEditBrandDialog(site)">
              {{ t('admin.subsites.editBrand') }}
            </button>
            <button class="btn btn-secondary btn-sm" @click="openDomainsDialog(site)">
              {{ t('admin.subsites.manageDomains') }}
            </button>
            <button class="btn btn-secondary btn-sm" @click="openGroupsDialog(site)">
              {{ t('admin.subsites.manageGroups') }}
            </button>
            <button class="btn btn-secondary btn-sm" @click="openCustomersDialog(site)">
              {{ t('admin.subsites.viewCustomers') }}
            </button>
          </div>
        </div>
        </div>
      </div>
    </div>

    <!-- Create / Edit Brand Dialog -->
    <BaseDialog
      :show="brandDialogVisible"
      :title="editingSite ? t('admin.subsites.editBrand') : t('admin.subsites.createSite')"
      width="normal"
      @close="brandDialogVisible = false"
    >
      <div class="space-y-4">
        <div>
          <label class="mb-1 block text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t('admin.subsites.siteName') }} *
          </label>
          <input
            v-model="brandForm.site_name"
            type="text"
            maxlength="100"
            class="input"
            :placeholder="t('admin.subsites.siteNamePlaceholder')"
          />
        </div>
        <div>
          <label class="mb-1 block text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t('admin.subsites.siteSubtitle') }}
          </label>
          <input
            v-model="brandForm.site_subtitle"
            type="text"
            maxlength="200"
            class="input"
            :placeholder="t('admin.subsites.siteSubtitlePlaceholder')"
          />
        </div>
        <div>
          <label class="mb-1.5 block text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t('admin.subsites.siteLogo') }}
          </label>
          <ImageUpload
            v-model="brandForm.logo_url"
            mode="image"
            :max-size="300 * 1024"
          />
          <input
            v-model="brandForm.logo_url"
            type="text"
            class="input mt-2 text-xs"
            :placeholder="t('admin.subsites.logoUrlPlaceholder')"
          />
        </div>
        <div>
          <label class="mb-1 block text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t('admin.subsites.contactInfo') }}
          </label>
          <input
            v-model="brandForm.contact_url"
            type="text"
            maxlength="200"
            class="input"
            :placeholder="t('admin.subsites.contactPlaceholder')"
          />
        </div>
        <div>
          <label class="mb-1 block text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t('admin.subsites.footerText') }}
          </label>
          <input
            v-model="brandForm.footer_text"
            type="text"
            maxlength="500"
            class="input"
            :placeholder="t('admin.subsites.footerPlaceholder')"
          />
        </div>
        <div class="space-y-3 rounded-lg border border-gray-200 p-3.5 dark:border-dark-700">
          <div class="text-xs font-semibold uppercase tracking-wide text-gray-500 dark:text-gray-400">
            {{ t('admin.subsites.featureSwitchesTitle') }}
          </div>
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0">
              <div class="text-sm font-medium text-gray-800 dark:text-gray-200">
                {{ t('admin.subsites.paymentEnabled') }}
              </div>
              <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.subsites.paymentEnabledHint') }}
              </p>
            </div>
            <Toggle
              v-model="brandForm.payment_enabled"
              data-testid="subsite-payment-toggle"
            />
          </div>
          <div class="flex items-start justify-between gap-3 border-t border-gray-100 pt-3 dark:border-dark-700">
            <div class="min-w-0">
              <div class="text-sm font-medium text-gray-800 dark:text-gray-200">
                {{ t('admin.subsites.customMenusEnabled') }}
              </div>
              <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.subsites.customMenusEnabledHint') }}
              </p>
            </div>
            <Toggle
              v-model="brandForm.custom_menus_enabled"
              data-testid="subsite-custom-menus-toggle"
            />
          </div>
        </div>
      </div>
      <template #footer>
        <div class="flex justify-end gap-2">
          <button class="btn btn-secondary" @click="brandDialogVisible = false">
            {{ t('common.cancel') }}
          </button>
          <button class="btn btn-primary" :disabled="savingBrand || !brandForm.site_name.trim()" @click="saveBrand">
            {{ t('common.save') }}
          </button>
        </div>
      </template>
    </BaseDialog>

    <!-- Domains Dialog -->
    <BaseDialog
      :show="domainsDialogVisible"
      :title="`${activeSite?.site_name ?? ''} · ${t('admin.subsites.manageDomains')}`"
      width="normal"
      @close="domainsDialogVisible = false"
    >
      <div class="space-y-4">
        <div class="flex gap-2">
          <input
            v-model="newDomainInput"
            type="text"
            class="input flex-1 font-mono text-sm"
            placeholder="ai.newdomain.com"
            @keyup.enter="handleAddDomain"
          />
          <button class="btn btn-primary" :disabled="domainBusy || !newDomainInput.trim()" @click="handleAddDomain">
            {{ t('admin.subsites.addDomain') }}
          </button>
        </div>

        <div v-if="activeDomains.length === 0" class="rounded-lg border border-dashed border-gray-200 p-4 text-center text-xs text-gray-500 dark:border-dark-700">
          {{ t('admin.subsites.noDomainsYet') }}
        </div>
        <ul v-else class="divide-y divide-gray-100 rounded-lg border border-gray-200 dark:divide-dark-700 dark:border-dark-700">
          <li v-for="dom in activeDomains" :key="dom.id" class="flex items-center justify-between gap-2 px-3 py-2.5 text-sm">
            <div class="flex min-w-0 items-center gap-2">
              <span class="truncate font-mono text-gray-900 dark:text-white">{{ dom.domain }}</span>
              <span class="rounded bg-emerald-50 px-1.5 py-0.5 text-xs text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300">
                {{ dom.status }}
              </span>
            </div>
            <button
              class="btn btn-secondary btn-sm text-red-600 dark:text-red-400"
              :disabled="domainBusy"
              @click="handleDeleteDomain(dom)"
            >
              {{ t('common.delete') }}
            </button>
          </li>
        </ul>

        <!-- Reverse Proxy Snippet -->
        <div class="rounded-lg bg-gray-50 p-3 text-xs dark:bg-dark-800">
          <div class="mb-1.5 font-medium text-gray-700 dark:text-gray-200">
            {{ t('admin.subsites.proxySnippetTitle') }}
          </div>
          <pre class="overflow-x-auto rounded bg-gray-900 p-2.5 font-mono text-[11px] leading-relaxed text-gray-100">{{ proxySnippet }}</pre>
        </div>
      </div>
    </BaseDialog>

    <!-- Groups & Multipliers Dialog -->
    <BaseDialog
      :show="groupsDialogVisible"
      :title="`${activeSite?.site_name ?? ''} · ${t('admin.subsites.manageGroups')}`"
      width="wide"
      @close="groupsDialogVisible = false"
    >
      <div class="space-y-4">
        <p class="rounded-lg bg-blue-50 p-3 text-xs leading-relaxed text-blue-700 dark:bg-blue-900/20 dark:text-blue-300">
          {{ t('admin.subsites.groupsHint') }}
        </p>

        <!-- Add Group Form -->
        <div class="grid grid-cols-1 gap-2 rounded-lg border border-gray-200 p-3 dark:border-dark-700 sm:grid-cols-12">
          <div class="sm:col-span-5">
            <label class="mb-1 block text-xs text-gray-500 dark:text-gray-400">{{ t('admin.subsites.selectGroup') }}</label>
            <select v-model.number="newGroupForm.group_id" class="input text-sm">
              <option :value="0" disabled>{{ t('admin.subsites.selectGroupPlaceholder') }}</option>
              <option v-for="g in selectableGroups" :key="g.id" :value="g.id">
                {{ g.name }} ({{ g.platform }} · {{ g.rate_multiplier }}x{{ g.is_exclusive ? ` · ${t('admin.subsites.exclusiveTag')}` : '' }})
              </option>
            </select>
          </div>
          <div class="sm:col-span-3">
            <label class="mb-1 block text-xs text-gray-500 dark:text-gray-400">{{ t('admin.subsites.displayName') }}</label>
            <input
              v-model="newGroupForm.display_name"
              type="text"
              maxlength="100"
              class="input text-sm"
              :placeholder="t('admin.subsites.displayNamePlaceholder')"
            />
          </div>
          <div class="sm:col-span-2">
            <label class="mb-1 block text-xs text-gray-500 dark:text-gray-400">{{ t('admin.subsites.extraMultiplier') }}</label>
            <input
              v-model.number="newGroupForm.sell_multiplier"
              type="number"
              min="0"
              max="100"
              step="0.05"
              class="input text-sm"
            />
          </div>
          <div class="flex items-end sm:col-span-2">
            <button
              class="btn btn-primary w-full"
              :disabled="groupBusy || !newGroupForm.group_id"
              @click="handleAddGroup"
            >
              {{ t('common.add') }}
            </button>
          </div>
        </div>

        <!-- Bound Groups List -->
        <div v-if="activeGroups.length === 0" class="rounded-lg border border-dashed border-gray-200 p-5 text-center text-xs text-gray-500 dark:border-dark-700">
          {{ t('admin.subsites.noGroupsYet') }}
        </div>
        <div v-else class="overflow-x-auto rounded-lg border border-gray-200 dark:border-dark-700">
          <table class="min-w-full divide-y divide-gray-200 text-sm dark:divide-dark-700">
            <thead class="bg-gray-50 text-xs text-gray-500 dark:bg-dark-800 dark:text-gray-400">
              <tr>
                <th class="px-3 py-2 text-left">{{ t('admin.subsites.colGroup') }}</th>
                <th class="px-3 py-2 text-left">{{ t('admin.subsites.displayName') }}</th>
                <th class="px-3 py-2 text-left">{{ t('admin.subsites.extraMultiplier') }}</th>
                <th class="px-3 py-2 text-left">{{ t('common.status') }}</th>
                <th class="px-3 py-2 text-right">{{ t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
              <tr v-for="item in activeGroups" :key="item.group_id">
                <td class="px-3 py-2 font-medium text-gray-900 dark:text-white">
                  <div>{{ item.group_name }}</div>
                  <div class="text-xs font-normal text-gray-400">
                    #{{ item.group_id }}
                    <span v-if="groupMap[item.group_id]">
                      · {{ groupMap[item.group_id].rate_multiplier }}x
                      <span v-if="groupMap[item.group_id].is_exclusive" class="ml-1 rounded bg-purple-50 px-1 text-purple-700 dark:bg-purple-900/30 dark:text-purple-300">
                        {{ t('admin.subsites.exclusiveTag') }}
                      </span>
                    </span>
                  </div>
                </td>
                <td class="px-3 py-2">
                  <input
                    v-model="item.display_name"
                    type="text"
                    maxlength="100"
                    class="input py-1 text-xs"
                    :placeholder="item.group_name"
                  />
                </td>
                <td class="px-3 py-2">
                  <input
                    v-model.number="item.sell_multiplier"
                    type="number"
                    min="0"
                    max="100"
                    step="0.05"
                    class="input w-24 py-1 text-xs"
                  />
                </td>
                <td class="px-3 py-2">
                  <Toggle v-model="item.enabled" />
                </td>
                <td class="px-3 py-2 text-right">
                  <div class="flex justify-end gap-1.5">
                    <button class="btn btn-primary btn-sm" :disabled="groupBusy" @click="handleUpdateGroup(item)">
                      {{ t('common.save') }}
                    </button>
                    <button
                      class="btn btn-secondary btn-sm text-red-600 dark:text-red-400"
                      :disabled="groupBusy"
                      @click="handleDeleteGroup(item)"
                    >
                      {{ t('common.delete') }}
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </BaseDialog>

    <!-- Customers Dialog -->
    <BaseDialog
      :show="customersDialogVisible"
      :title="`${activeSite?.site_name ?? ''} · ${t('admin.subsites.viewCustomers')}`"
      width="wide"
      @close="customersDialogVisible = false"
    >
      <div v-if="loadingCustomers" class="py-8 text-center text-sm text-gray-500">
        {{ t('common.loading') }}
      </div>
      <div v-else-if="activeCustomers.length === 0" class="py-8 text-center text-sm text-gray-500">
        {{ t('admin.subsites.noCustomersYet') }}
      </div>
      <div v-else class="overflow-x-auto rounded-lg border border-gray-200 dark:border-dark-700">
        <table class="min-w-full divide-y divide-gray-200 text-sm dark:divide-dark-700">
          <thead class="bg-gray-50 text-xs text-gray-500 dark:bg-dark-800 dark:text-gray-400">
            <tr>
              <th class="px-3 py-2 text-left">ID</th>
              <th class="px-3 py-2 text-left">{{ t('common.email') }}</th>
              <th class="px-3 py-2 text-left">{{ t('common.status') }}</th>
              <th class="px-3 py-2 text-right">{{ t('admin.subsites.colBalance') }}</th>
              <th class="px-3 py-2 text-left">{{ t('admin.subsites.colCreatedAt') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
            <tr v-for="u in activeCustomers" :key="u.id">
              <td class="px-3 py-2 text-gray-500">#{{ u.id }}</td>
              <td class="px-3 py-2">
                <div class="font-medium text-gray-900 dark:text-white">{{ u.email }}</div>
                <div v-if="u.username" class="text-xs text-gray-400">{{ u.username }}</div>
              </td>
              <td class="px-3 py-2 text-xs">{{ u.status }}</td>
              <td class="px-3 py-2 text-right font-mono">${{ Number(u.balance ?? 0).toFixed(4) }}</td>
              <td class="px-3 py-2 text-xs text-gray-500">{{ formatDateTime(u.created_at) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </BaseDialog>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { adminAPI } from '@/api/admin'
import type {
  Subsite,
  SubsiteCustomer,
  SubsiteDomain,
  SubsiteGroup,
  SubsiteSettings
} from '@/api/admin/subsites'
import type { AdminGroup } from '@/types'
import { formatDateTime } from '@/utils/format'

import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Toggle from '@/components/common/Toggle.vue'
import ImageUpload from '@/components/common/ImageUpload.vue'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()
const appStore = useAppStore()

const loading = ref(false)
const savingSettings = ref(false)
const settings = reactive<SubsiteSettings>({
  teams_enabled: false,
  subsites_enabled: false
})
const subsites = ref<Subsite[]>([])
const allGroups = ref<AdminGroup[]>([])

const groupMap = computed<Record<number, AdminGroup>>(() => {
  const map: Record<number, AdminGroup> = {}
  for (const g of allGroups.value) {
    map[g.id] = g
  }
  return map
})

// Brand dialog
const brandDialogVisible = ref(false)
const savingBrand = ref(false)
const editingSite = ref<Subsite | null>(null)
const brandForm = reactive({
  site_name: '',
  site_subtitle: '',
  logo_url: '',
  contact_url: '',
  footer_text: '',
  payment_enabled: true,
  custom_menus_enabled: true
})

// Domains dialog
const domainsDialogVisible = ref(false)
const activeSite = ref<Subsite | null>(null)
const activeDomains = ref<SubsiteDomain[]>([])
const newDomainInput = ref('')
const domainBusy = ref(false)

// Groups dialog
const groupsDialogVisible = ref(false)
const activeGroups = ref<SubsiteGroup[]>([])
const groupBusy = ref(false)
const newGroupForm = reactive({
  group_id: 0,
  display_name: '',
  sell_multiplier: 1
})

// Customers dialog
const customersDialogVisible = ref(false)
const loadingCustomers = ref(false)
const activeCustomers = ref<SubsiteCustomer[]>([])

const displayedSubsites = computed(() => {
  if (typeof appStore.adminSiteScope === 'number') {
    return subsites.value.filter((s) => s.id === appStore.adminSiteScope)
  }
  return subsites.value
})

const selectableGroups = computed(() => {
  const bound = new Set(activeGroups.value.map(g => g.group_id))
  return allGroups.value.filter(
    g => g.subscription_type !== 'subscription' && !bound.has(g.id)
  )
})

const proxySnippet = computed(() => {
  const domain = activeDomains.value[0]?.domain || 'ai.newdomain.com'
  return `# Caddyfile\n${domain} {\n    reverse_proxy localhost:8080\n}\n\n# Nginx\nserver {\n    listen 443 ssl http2;\n    server_name ${domain};\n    location / {\n        proxy_pass http://127.0.0.1:8080;\n        proxy_set_header Host $host;\n        proxy_set_header X-Real-IP $remote_addr;\n        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n        proxy_set_header X-Forwarded-Proto $scheme;\n        proxy_buffering off;\n    }\n}`
})

function statusBadgeClass(status: string) {
  if (status === 'active') return 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300'
  if (status === 'suspended') return 'bg-amber-50 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300'
  return 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
}

function statusLabel(status: string) {
  if (status === 'active') return t('admin.subsites.statusActive')
  if (status === 'suspended') return t('admin.subsites.statusSuspended')
  if (status === 'closed') return t('admin.subsites.statusClosed')
  return status
}

async function loadAll() {
  loading.value = true
  try {
    const [cfg, list, groups] = await Promise.all([
      adminAPI.subsites.getSettings(),
      adminAPI.subsites.list(),
      adminAPI.groups.getAll()
    ])
    settings.teams_enabled = cfg.teams_enabled
    settings.subsites_enabled = cfg.subsites_enabled
    subsites.value = list
    allGroups.value = groups
  } catch (err: any) {
    appStore.showError(err?.message || t('common.error'))
  } finally {
    loading.value = false
  }
}

async function handleToggleEnabled(enabled: boolean) {
  savingSettings.value = true
  try {
    const updated = await adminAPI.subsites.saveSettings({
      teams_enabled: settings.teams_enabled,
      subsites_enabled: enabled
    })
    settings.subsites_enabled = updated.subsites_enabled
    appStore.showSuccess(t('common.saved'))
  } catch (err: any) {
    appStore.showError(err?.message || t('common.error'))
  } finally {
    savingSettings.value = false
  }
}

function openCreateDialog() {
  editingSite.value = null
  brandForm.site_name = ''
  brandForm.site_subtitle = ''
  brandForm.logo_url = ''
  brandForm.contact_url = ''
  brandForm.footer_text = ''
  brandForm.payment_enabled = true
  brandForm.custom_menus_enabled = true
  brandDialogVisible.value = true
}

function openEditBrandDialog(site: Subsite) {
  editingSite.value = site
  brandForm.site_name = site.site_name
  brandForm.site_subtitle = site.site_subtitle || ''
  brandForm.logo_url = site.logo_url || ''
  brandForm.contact_url = site.contact_url || ''
  brandForm.footer_text = site.footer_text || ''
  brandForm.payment_enabled = site.payment_enabled !== false
  brandForm.custom_menus_enabled = site.custom_menus_enabled !== false
  brandDialogVisible.value = true
}

async function saveBrand() {
  savingBrand.value = true
  try {
    const payload = {
      site_name: brandForm.site_name.trim(),
      site_subtitle: brandForm.site_subtitle.trim(),
      logo_url: brandForm.logo_url.trim(),
      contact_url: brandForm.contact_url.trim(),
      footer_text: brandForm.footer_text.trim(),
      payment_enabled: brandForm.payment_enabled,
      custom_menus_enabled: brandForm.custom_menus_enabled
    }
    if (editingSite.value) {
      await adminAPI.subsites.updateBrand(editingSite.value.id, payload)
    } else {
      await adminAPI.subsites.create(payload)
    }
    brandDialogVisible.value = false
    appStore.showSuccess(t('common.saved'))
    await loadAll()
  } catch (err: any) {
    appStore.showError(err?.message || t('common.error'))
  } finally {
    savingBrand.value = false
  }
}

async function toggleSiteStatus(site: Subsite) {
  const next = site.status === 'active' ? 'suspended' : 'active'
  try {
    await adminAPI.subsites.setStatus(site.id, next)
    appStore.showSuccess(t('common.saved'))
    await loadAll()
  } catch (err: any) {
    appStore.showError(err?.message || t('common.error'))
  }
}

async function openDomainsDialog(site: Subsite) {
  activeSite.value = site
  newDomainInput.value = ''
  domainsDialogVisible.value = true
  try {
    activeDomains.value = await adminAPI.subsites.listDomains(site.id)
  } catch (err: any) {
    appStore.showError(err?.message || t('common.error'))
  }
}

async function handleAddDomain() {
  if (!activeSite.value || !newDomainInput.value.trim()) return
  domainBusy.value = true
  try {
    await adminAPI.subsites.addDomain(activeSite.value.id, newDomainInput.value.trim())
    newDomainInput.value = ''
    activeDomains.value = await adminAPI.subsites.listDomains(activeSite.value.id)
    appStore.showSuccess(t('common.saved'))
    await loadAll()
  } catch (err: any) {
    appStore.showError(err?.message || t('common.error'))
  } finally {
    domainBusy.value = false
  }
}

async function handleDeleteDomain(dom: SubsiteDomain) {
  if (!activeSite.value) return
  domainBusy.value = true
  try {
    await adminAPI.subsites.deleteDomain(activeSite.value.id, dom.id)
    activeDomains.value = await adminAPI.subsites.listDomains(activeSite.value.id)
    appStore.showSuccess(t('common.deleted'))
    await loadAll()
  } catch (err: any) {
    appStore.showError(err?.message || t('common.error'))
  } finally {
    domainBusy.value = false
  }
}

async function openGroupsDialog(site: Subsite) {
  activeSite.value = site
  newGroupForm.group_id = 0
  newGroupForm.display_name = ''
  newGroupForm.sell_multiplier = 1
  groupsDialogVisible.value = true
  try {
    activeGroups.value = await adminAPI.subsites.listGroups(site.id)
  } catch (err: any) {
    appStore.showError(err?.message || t('common.error'))
  }
}

async function handleAddGroup() {
  if (!activeSite.value || !newGroupForm.group_id) return
  groupBusy.value = true
  try {
    await adminAPI.subsites.saveGroup(activeSite.value.id, {
      group_id: newGroupForm.group_id,
      enabled: true,
      display_name: newGroupForm.display_name.trim(),
      sell_multiplier: Number(newGroupForm.sell_multiplier)
    })
    newGroupForm.group_id = 0
    newGroupForm.display_name = ''
    newGroupForm.sell_multiplier = 1
    activeGroups.value = await adminAPI.subsites.listGroups(activeSite.value.id)
    appStore.showSuccess(t('common.saved'))
    await loadAll()
  } catch (err: any) {
    appStore.showError(err?.message || t('common.error'))
  } finally {
    groupBusy.value = false
  }
}

async function handleUpdateGroup(item: SubsiteGroup) {
  if (!activeSite.value) return
  groupBusy.value = true
  try {
    await adminAPI.subsites.saveGroup(activeSite.value.id, {
      group_id: item.group_id,
      enabled: item.enabled,
      display_name: item.display_name.trim(),
      sell_multiplier: Number(item.sell_multiplier)
    })
    appStore.showSuccess(t('common.saved'))
    await loadAll()
  } catch (err: any) {
    appStore.showError(err?.message || t('common.error'))
  } finally {
    groupBusy.value = false
  }
}

async function handleDeleteGroup(item: SubsiteGroup) {
  if (!activeSite.value) return
  groupBusy.value = true
  try {
    await adminAPI.subsites.deleteGroup(activeSite.value.id, item.group_id)
    activeGroups.value = await adminAPI.subsites.listGroups(activeSite.value.id)
    appStore.showSuccess(t('common.deleted'))
    await loadAll()
  } catch (err: any) {
    appStore.showError(err?.message || t('common.error'))
  } finally {
    groupBusy.value = false
  }
}

async function openCustomersDialog(site: Subsite) {
  activeSite.value = site
  customersDialogVisible.value = true
  loadingCustomers.value = true
  try {
    activeCustomers.value = await adminAPI.subsites.listCustomers(site.id)
  } catch (err: any) {
    appStore.showError(err?.message || t('common.error'))
  } finally {
    loadingCustomers.value = false
  }
}

onMounted(() => {
  loadAll()
})
</script>
