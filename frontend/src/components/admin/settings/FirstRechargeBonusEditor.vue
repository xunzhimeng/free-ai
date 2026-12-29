<template>
  <div class="card" data-testid="first-recharge-bonus-editor">
    <div class="border-b border-gray-100 px-4 py-3 dark:border-dark-700">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="min-w-0">
          <h2 class="text-base font-semibold text-gray-900 dark:text-white">
            {{ t('admin.settings.payment.firstRecharge.title') }}
          </h2>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.settings.payment.firstRecharge.description') }}
          </p>
        </div>
        <Toggle
          :model-value="enabled"
          data-testid="first-recharge-enabled-toggle"
          @update:model-value="emit('update:enabled', $event)"
        />
      </div>
    </div>

    <div class="space-y-4 p-4">
      <div class="grid grid-cols-1 gap-4 sm:grid-cols-3">
        <div>
          <label class="input-label">
            {{ t('admin.settings.payment.firstRecharge.windowHoursLabel') }}
          </label>
          <input
            :value="windowHours"
            type="number"
            min="0"
            max="8760"
            step="1"
            class="input"
            @input="onWindowHoursInput"
          />
          <p class="mt-1 text-xs text-gray-400">
            {{ t('admin.settings.payment.firstRecharge.windowHoursHint') }}
          </p>
        </div>

        <div>
          <label class="input-label">
            {{ t('admin.settings.payment.firstRecharge.validityDaysLabel') }}
          </label>
          <input
            :value="validityDays"
            type="number"
            min="1"
            max="3650"
            step="1"
            class="input"
            @input="onValidityDaysInput"
          />
          <p class="mt-1 text-xs text-gray-400">
            {{ t('admin.settings.payment.firstRecharge.validityDaysHint') }}
          </p>
        </div>

        <div>
          <label class="input-label">
            {{ t('admin.settings.payment.firstRecharge.stackModeLabel') }}
          </label>
          <select
            :value="stackMode"
            class="input"
            @change="emit('update:stackMode', ($event.target as HTMLSelectElement).value as FirstRechargeStackMode)"
          >
            <option value="best_of">{{ t('admin.settings.payment.firstRecharge.stackBestOf') }}</option>
            <option value="exclusive">{{ t('admin.settings.payment.firstRecharge.stackExclusive') }}</option>
          </select>
          <p class="mt-1 text-xs text-gray-400">
            {{ t('admin.settings.payment.firstRecharge.stackModeHint') }}
          </p>
        </div>
      </div>

      <!-- Tiers Editor -->
      <div class="space-y-2 border-t border-gray-100 pt-4 dark:border-dark-700">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t('admin.settings.payment.firstRecharge.tiersLabel') }}
          </span>
          <button
            type="button"
            class="btn btn-secondary btn-sm disabled:opacity-40"
            :disabled="tiers.length >= 20"
            data-testid="first-recharge-add-tier"
            @click="addTier"
          >
            <Icon name="plus" size="sm" />
            <span>{{ t('admin.settings.payment.firstRecharge.addTier') }}</span>
          </button>
        </div>

        <div
          v-if="tiers.length === 0"
          class="rounded-xl border border-dashed border-gray-300 px-4 py-3 text-sm text-gray-500 dark:border-dark-600 dark:text-gray-400"
        >
          {{ t('admin.settings.payment.firstRecharge.emptyTiers') }}
        </div>
        <div v-else class="space-y-2">
          <div
            v-for="(tier, idx) in tiers"
            :key="idx"
            class="grid grid-cols-1 gap-2 rounded-lg border border-gray-200 bg-gray-50/60 p-3 dark:border-dark-700 dark:bg-dark-800/60 sm:grid-cols-[1fr_1fr_1fr_auto] sm:items-end"
          >
            <div>
              <label class="input-label text-xs">{{ t('admin.settings.payment.firstRecharge.minAmountLabel') }}</label>
              <input
                :value="tier.min_amount"
                type="number"
                min="0.01"
                step="1"
                class="input"
                @input="updateTier(idx, 'min_amount', parseNumber($event, 0))"
              />
            </div>
            <div>
              <label class="input-label text-xs">{{ t('admin.settings.payment.firstRecharge.percentLabel') }}</label>
              <div class="relative">
                <input
                  :value="tier.bonus_percent"
                  type="number"
                  min="0.01"
                  max="100"
                  step="0.1"
                  class="input pr-7"
                  @input="updateTier(idx, 'bonus_percent', parseNumber($event, 0))"
                />
                <span class="pointer-events-none absolute right-2.5 top-1/2 -translate-y-1/2 text-xs text-gray-400">%</span>
              </div>
            </div>
            <div>
              <label class="input-label text-xs">{{ t('admin.settings.payment.firstRecharge.maxCapLabel') }}</label>
              <input
                :value="tier.max_bonus_amount ?? ''"
                type="number"
                min="0.01"
                step="1"
                class="input"
                :placeholder="t('admin.settings.payment.firstRecharge.maxCapPlaceholder')"
                @input="updateTier(idx, 'max_bonus_amount', parseNullableNumber($event))"
              />
            </div>
            <button
              type="button"
              class="btn btn-secondary btn-sm text-rose-600 hover:text-rose-700"
              :aria-label="t('common.delete')"
              @click="removeTier(idx)"
            >
              <Icon name="trash" size="sm" />
            </button>
          </div>
        </div>

        <p v-if="tierError" class="text-xs font-medium text-rose-600 dark:text-rose-400" role="alert">
          {{ t(tierError) }}
        </p>
      </div>

      <div class="border-t border-gray-100 pt-4 dark:border-dark-700">
        <label class="input-label">
          {{ t('admin.settings.payment.firstRecharge.noticeLabel') }}
        </label>
        <input
          :value="notice"
          type="text"
          class="input"
          :placeholder="t('admin.settings.payment.firstRecharge.noticePlaceholder')"
          @input="emit('update:notice', ($event.target as HTMLInputElement).value)"
        />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'
import type { FirstRechargeBonusTier, FirstRechargeStackMode } from '@/types/payment'
import { validateFirstRechargeTiers } from '@/utils/firstRechargeBonus'

const props = defineProps<{
  enabled: boolean
  windowHours: number
  validityDays: number
  stackMode: FirstRechargeStackMode
  tiers: FirstRechargeBonusTier[]
  notice: string
}>()

const emit = defineEmits<{
  (e: 'update:enabled', value: boolean): void
  (e: 'update:windowHours', value: number): void
  (e: 'update:validityDays', value: number): void
  (e: 'update:stackMode', value: FirstRechargeStackMode): void
  (e: 'update:tiers', value: FirstRechargeBonusTier[]): void
  (e: 'update:notice', value: string): void
}>()

const { t } = useI18n()

const tierError = computed(() =>
  validateFirstRechargeTiers(props.tiers, { requireAtLeastOne: props.enabled })
)

function parseNumber(event: Event, fallback: number): number {
  const n = Number((event.target as HTMLInputElement).value)
  return Number.isFinite(n) ? n : fallback
}

function parseNullableNumber(event: Event): number | null {
  const raw = (event.target as HTMLInputElement).value.trim()
  if (raw === '') return null
  const n = Number(raw)
  return Number.isFinite(n) ? n : Number.NaN
}

function onWindowHoursInput(event: Event): void {
  const n = Math.floor(Number((event.target as HTMLInputElement).value))
  if (Number.isFinite(n) && n >= 0) emit('update:windowHours', Math.min(8760, n))
}

function onValidityDaysInput(event: Event): void {
  const n = Math.floor(Number((event.target as HTMLInputElement).value))
  if (Number.isFinite(n) && n >= 1) emit('update:validityDays', Math.min(3650, n))
}

function updateTier(
  index: number,
  field: keyof FirstRechargeBonusTier,
  value: number | null
): void {
  const next = props.tiers.map((item, idx) =>
    idx === index ? { ...item, [field]: value } : item
  )
  emit('update:tiers', next)
}

function addTier(): void {
  if (props.tiers.length >= 20) return
  const last = props.tiers[props.tiers.length - 1]
  const nextMin = last ? Math.max(last.min_amount + 50, 10) : 10
  const nextPct = last ? Math.min(100, last.bonus_percent + 2) : 5
  emit('update:tiers', [
    ...props.tiers,
    { min_amount: nextMin, bonus_percent: nextPct, max_bonus_amount: null },
  ])
}

function removeTier(index: number): void {
  emit('update:tiers', props.tiers.filter((_, idx) => idx !== index))
}
</script>
