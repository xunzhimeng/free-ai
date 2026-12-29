<template>
  <div class="space-y-5 rounded-xl border border-gray-200 bg-gray-50/50 p-4 dark:border-dark-700 dark:bg-dark-900/40" data-testid="affiliate-tier-config-section">
    <!-- Site Rankings switches -->
    <div v-if="showRankings" class="space-y-3 border-b border-gray-200 pb-4 dark:border-dark-700">
      <div class="flex items-center justify-between gap-4">
        <div>
          <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t('admin.settings.features.rankings.enabled') }}
          </label>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.settings.features.rankings.enabledHint') }}
          </p>
        </div>
        <Toggle
          :model-value="rankingsEnabled"
          @update:model-value="emit('update:rankingsEnabled', $event)"
        />
      </div>
      <div v-if="rankingsEnabled" class="flex items-center justify-between gap-4">
        <div>
          <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t('admin.settings.features.rankings.showAmount') }}
          </label>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.settings.features.rankings.showAmountHint') }}
          </p>
        </div>
        <Toggle
          :model-value="rankingsShowAmount"
          @update:model-value="emit('update:rankingsShowAmount', $event)"
        />
      </div>
    </div>

    <!-- Rebate Validity & Qualification -->
    <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
      <div>
        <label class="input-label">
          {{ t('admin.settings.features.affiliate.validityDays') }}
        </label>
        <input
          :value="validityDays"
          type="number"
          min="1"
          max="3650"
          step="1"
          class="input"
          @input="onValidityInput"
        />
        <p class="mt-1 text-xs text-gray-400">
          {{ t('admin.settings.features.affiliate.validityDaysDesc') }}
        </p>
      </div>
      <div>
        <label class="input-label">
          {{ t('admin.settings.features.affiliate.tierQualification') }}
        </label>
        <select
          :value="tierQualification"
          class="input"
          @change="emit('update:tierQualification', ($event.target as HTMLSelectElement).value as AffiliateTierQualification)"
        >
          <option value="paid">{{ t('admin.settings.features.affiliate.qualificationPaid') }}</option>
          <option value="registered">{{ t('admin.settings.features.affiliate.qualificationRegistered') }}</option>
        </select>
        <p class="mt-1 text-xs text-gray-400">
          {{ t('admin.settings.features.affiliate.tierQualificationDesc') }}
        </p>
      </div>
    </div>

    <!-- Tier Rules Editor -->
    <div class="space-y-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h4 class="text-sm font-semibold text-gray-800 dark:text-gray-200">
            {{ t('admin.settings.features.affiliate.tiersTitle') }}
          </h4>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.settings.features.affiliate.tiersHint') }}
          </p>
        </div>
        <button
          type="button"
          class="btn btn-secondary btn-sm disabled:opacity-40"
          :disabled="tiers.length >= 20"
          @click="addTier"
        >
          <Icon name="plus" size="sm" />
          <span>{{ t('admin.settings.features.affiliate.addTier') }}</span>
        </button>
      </div>

      <div class="space-y-2">
        <div
          v-for="(tier, idx) in tiers"
          :key="idx"
          class="grid grid-cols-1 gap-2 rounded-lg border border-gray-200 bg-white p-3 dark:border-dark-700 dark:bg-dark-800 sm:grid-cols-[1fr_1fr_1fr_auto] sm:items-end"
        >
          <div>
            <label class="input-label text-xs">{{ t('admin.settings.features.affiliate.tierMin') }}</label>
            <input
              :value="tier.min_invites"
              type="number"
              min="0"
              step="1"
              class="input"
              @input="updateTier(idx, 'min_invites', parseIntField($event, 0))"
            />
          </div>
          <div>
            <label class="input-label text-xs">{{ t('admin.settings.features.affiliate.tierMax') }}</label>
            <input
              :value="tier.max_invites ?? ''"
              type="number"
              min="1"
              step="1"
              class="input"
              :placeholder="t('admin.settings.features.affiliate.tierMaxUnlimited')"
              @input="updateTier(idx, 'max_invites', parseNullableInt($event))"
            />
          </div>
          <div>
            <label class="input-label text-xs">{{ t('admin.settings.features.affiliate.tierRate') }}</label>
            <div class="relative">
              <input
                :value="tier.rate_percent"
                type="number"
                min="0"
                max="100"
                step="0.1"
                class="input pr-7"
                @input="updateTier(idx, 'rate_percent', parseFloatField($event, 0))"
              />
              <span class="pointer-events-none absolute right-2.5 top-1/2 -translate-y-1/2 text-xs text-gray-400">%</span>
            </div>
          </div>
          <button
            type="button"
            class="btn btn-secondary btn-sm text-rose-600 hover:text-rose-700 disabled:opacity-40"
            :disabled="tiers.length <= 1"
            :aria-label="t('common.delete')"
            @click="removeTier(idx)"
          >
            <Icon name="trash" size="sm" />
          </button>
        </div>
      </div>

      <p v-if="tierError" class="text-xs font-medium text-rose-600 dark:text-rose-400" role="alert">
        {{ tierError }}
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'
import type { AffiliateRebateTier, AffiliateTierQualification } from '@/types'
import { validateAffiliateRebateTiers } from './affiliateTierValidation'

const props = withDefaults(
  defineProps<{
    tiers: AffiliateRebateTier[]
    validityDays: number
    tierQualification: AffiliateTierQualification
    rankingsEnabled?: boolean
    rankingsShowAmount?: boolean
    showRankings?: boolean
  }>(),
  {
    rankingsEnabled: true,
    rankingsShowAmount: true,
    showRankings: false,
  }
)

const emit = defineEmits<{
  (e: 'update:tiers', value: AffiliateRebateTier[]): void
  (e: 'update:validityDays', value: number): void
  (e: 'update:tierQualification', value: AffiliateTierQualification): void
  (e: 'update:rankingsEnabled', value: boolean): void
  (e: 'update:rankingsShowAmount', value: boolean): void
}>()

const { t } = useI18n()

const tierError = computed(() => {
  const key = validateAffiliateRebateTiers(props.tiers)
  return key ? t(key) : ''
})

function parseIntField(event: Event, fallback: number): number {
  const n = Math.floor(Number((event.target as HTMLInputElement).value))
  return Number.isFinite(n) && n >= 0 ? n : fallback
}

function parseNullableInt(event: Event): number | null {
  const raw = (event.target as HTMLInputElement).value.trim()
  if (raw === '') return null
  const n = Math.floor(Number(raw))
  return Number.isFinite(n) && n >= 0 ? n : null
}

function parseFloatField(event: Event, fallback: number): number {
  const n = Number((event.target as HTMLInputElement).value)
  return Number.isFinite(n) ? n : fallback
}

function onValidityInput(event: Event): void {
  const n = Math.floor(Number((event.target as HTMLInputElement).value))
  if (Number.isFinite(n) && n >= 1) emit('update:validityDays', Math.min(3650, n))
}

function updateTier(
  index: number,
  field: keyof AffiliateRebateTier,
  value: number | null
): void {
  const next = props.tiers.map((item, idx) =>
    idx === index ? { ...item, [field]: value } : item
  )
  emit('update:tiers', next)
}

function addTier(): void {
  if (props.tiers.length >= 20) return
  if (props.tiers.length === 0) {
    emit('update:tiers', [{ min_invites: 1, max_invites: null, rate_percent: 3 }])
    return
  }
  const next = props.tiers.map((item) => ({ ...item }))
  const last = next[next.length - 1]
  const lastMin = last.min_invites <= 0 ? 1 : last.min_invites
  const closedMax = last.max_invites !== null && last.max_invites >= lastMin ? last.max_invites : lastMin + 4
  last.min_invites = lastMin
  last.max_invites = closedMax
  next.push({
    min_invites: closedMax + 1,
    max_invites: null,
    rate_percent: Math.min(100, Math.max(0, last.rate_percent)),
  })
  emit('update:tiers', next)
}

function removeTier(index: number): void {
  if (props.tiers.length <= 1) return
  const next = props.tiers
    .filter((_, idx) => idx !== index)
    .map((item) => ({ ...item }))
  next[next.length - 1].max_invites = null
  emit('update:tiers', next)
}
</script>
