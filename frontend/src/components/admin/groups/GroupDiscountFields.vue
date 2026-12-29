<template>
  <div class="border-t pt-4 dark:border-dark-700" data-testid="group-discount-fields">
    <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
      <label class="flex items-center gap-2 text-sm font-medium text-gray-700 dark:text-gray-300">
        <input
          :checked="enabled"
          type="checkbox"
          class="rounded border-gray-300 text-orange-600 focus:ring-orange-500"
          data-testid="group-discount-enabled"
          @change="emit('update:enabled', ($event.target as HTMLInputElement).checked)"
        />
        <span>{{ t('groupDiscount.admin.enable') }}</span>
      </label>

      <button
        v-if="showCancelButton"
        type="button"
        class="btn btn-secondary btn-sm text-rose-600 hover:text-rose-700 dark:text-rose-300"
        :disabled="canceling"
        data-testid="group-discount-cancel"
        @click="emit('cancel')"
      >
        {{ canceling ? t('common.saving') : t('groupDiscount.admin.cancelNow') }}
      </button>
    </div>

    <div v-if="enabled" class="space-y-3 rounded-xl border border-orange-200/80 bg-orange-50/40 p-3 dark:border-orange-900/40 dark:bg-orange-950/20">
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <div>
          <label class="input-label">{{ t('groupDiscount.admin.targetRate') }}</label>
          <input
            :value="rateMultiplier ?? ''"
            type="number"
            step="0.0001"
            min="0"
            :max="maxRateHint"
            class="input"
            :placeholder="t('groupDiscount.admin.targetRatePlaceholder')"
            data-testid="group-discount-rate"
            @input="onRateInput"
          />
          <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
            {{ t('groupDiscount.admin.baseRateHint', { rate: formatMultiplierValue(baseRateMultiplier) }) }}
          </p>
        </div>

        <div>
          <label class="input-label">{{ t('groupDiscount.admin.startsAt') }}</label>
          <input
            :value="startsAt"
            type="datetime-local"
            class="input"
            data-testid="group-discount-starts-at"
            @input="emit('update:startsAt', ($event.target as HTMLInputElement).value)"
          />
          <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
            {{ t('groupDiscount.admin.startsAtHint') }}
          </p>
        </div>

        <div>
          <label class="input-label">{{ t('groupDiscount.admin.expiresAt') }} <span class="text-rose-500">*</span></label>
          <input
            :value="expiresAt"
            type="datetime-local"
            class="input"
            data-testid="group-discount-expires-at"
            @input="emit('update:expiresAt', ($event.target as HTMLInputElement).value)"
          />
          <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">
            {{ t('groupDiscount.admin.expiresAtHint') }}
          </p>
        </div>
      </div>

      <p v-if="previewText" class="text-xs font-medium text-orange-700 dark:text-orange-300" data-testid="group-discount-preview">
        {{ previewText }}
      </p>
      <p v-if="validationError" class="text-xs font-medium text-rose-600 dark:text-rose-400" role="alert">
        {{ validationError }}
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { formatDiscountFold, formatMultiplierValue } from '@/utils/group-discount'

const props = withDefaults(
  defineProps<{
    enabled: boolean
    baseRateMultiplier: number
    rateMultiplier: number | null
    startsAt: string
    expiresAt: string
    showCancelButton?: boolean
    canceling?: boolean
  }>(),
  {
    showCancelButton: false,
    canceling: false,
  }
)

const emit = defineEmits<{
  (e: 'update:enabled', value: boolean): void
  (e: 'update:rateMultiplier', value: number | null): void
  (e: 'update:startsAt', value: string): void
  (e: 'update:expiresAt', value: string): void
  (e: 'cancel'): void
}>()

const { t, locale } = useI18n()

const maxRateHint = computed(() =>
  props.baseRateMultiplier > 0 ? Math.max(0, props.baseRateMultiplier - 0.0001) : undefined
)

const previewText = computed(() => {
  if (!props.enabled || props.rateMultiplier === null || !Number.isFinite(props.rateMultiplier)) return ''
  if (props.rateMultiplier < 0 || props.rateMultiplier >= props.baseRateMultiplier) return ''
  const fold = formatDiscountFold(props.baseRateMultiplier, props.rateMultiplier, locale.value)
  return t('groupDiscount.admin.preview', {
    original: `${formatMultiplierValue(props.baseRateMultiplier)}x`,
    target: `${formatMultiplierValue(props.rateMultiplier)}x`,
    fold,
  })
})

const validationError = computed(() => {
  if (!props.enabled) return ''
  if (props.rateMultiplier === null || !Number.isFinite(props.rateMultiplier) || props.rateMultiplier < 0) {
    return t('groupDiscount.admin.rateInvalid')
  }
  if (props.rateMultiplier >= props.baseRateMultiplier) {
    return t('groupDiscount.admin.rateMustBeLower')
  }
  if (!props.expiresAt) {
    return t('groupDiscount.admin.expiresRequired')
  }
  const expMs = Date.parse(props.expiresAt)
  if (!Number.isFinite(expMs) || expMs <= Date.now()) {
    return t('groupDiscount.admin.expiresMustBeFuture')
  }
  if (props.startsAt) {
    const startMs = Date.parse(props.startsAt)
    if (!Number.isFinite(startMs) || startMs >= expMs) {
      return t('groupDiscount.admin.startBeforeEnd')
    }
  }
  return ''
})

function onRateInput(event: Event): void {
  const raw = (event.target as HTMLInputElement).value
  if (raw === '') {
    emit('update:rateMultiplier', null)
    return
  }
  const parsed = Number(raw)
  emit('update:rateMultiplier', Number.isFinite(parsed) ? parsed : null)
}
</script>
