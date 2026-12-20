<template>
  <div class="v6-plaza-filter flex shrink-0 flex-wrap items-center gap-1.5 lg:flex-nowrap">
    <Select
      :model-value="platform"
      :options="platformOptions"
      :aria-label="t('modelPlaza.filters.platformLabel')"
      :searchable="false"
      data-testid="plaza-filter-platform"
      class="v6-filter-select w-[7.75rem] shrink-0"
      @update:model-value="onPlatformChange"
    />

    <Select
      :model-value="groupId === 'all' ? 'all' : String(groupId)"
      :options="groupOptions"
      :aria-label="t('modelPlaza.filters.groupLabel')"
      :searchable="groups.length > 5"
      data-testid="plaza-filter-group"
      class="v6-filter-select w-[8.75rem] shrink-0"
      @update:model-value="onGroupChange"
    />

    <Select
      :model-value="rate === 'all' ? 'all' : String(rate)"
      :options="rateOptions"
      :aria-label="t('modelPlaza.filters.rateLabel')"
      :searchable="false"
      data-testid="plaza-filter-rate"
      class="v6-filter-select w-[6.75rem] shrink-0 tabular-nums"
      @update:model-value="onRateChange"
    />

    <button
      v-if="hasActiveFilter"
      type="button"
      data-testid="plaza-filter-reset"
      class="inline-flex h-9 shrink-0 items-center gap-1 whitespace-nowrap rounded-xl px-2.5 text-xs font-medium text-[color:var(--v6-ink-3,#475569)] transition hover:bg-black/[0.05] hover:text-[color:var(--v6-ink,#0B1220)] dark:text-[color:var(--v6-ink-3,#B8C7DC)] dark:hover:bg-white/[0.09] dark:hover:text-white"
      @click="resetFilters"
    >
      <Icon name="x" size="xs" />
      {{ t('modelPlaza.controls.resetFilters') }}
    </button>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import Select, { type SelectOption } from '@/components/common/Select.vue'

const props = defineProps<{
  platforms: string[]
  groups: Array<{ id: number; name: string; platform: string; rate: number }>
  rates: number[]
  platform: string
  groupId: number | 'all'
  rate: number | 'all'
  search: string
}>()

const emit = defineEmits<{
  'update:platform': [value: string]
  'update:groupId': [value: number | 'all']
  'update:rate': [value: number | 'all']
  'update:search': [value: string]
}>()

const { t } = useI18n()

const hasActiveFilter = computed(
  () => props.platform !== 'all' || props.groupId !== 'all' || props.rate !== 'all' || props.search.trim() !== ''
)

const platformOptions = computed<SelectOption[]>(() => [
  { value: 'all', label: t('modelPlaza.controls.allPlatforms') },
  ...props.platforms.map((p) => ({
    value: p,
    label: p,
    disabled: !platformEnabled(p)
  }))
])

const groupOptions = computed<SelectOption[]>(() => [
  { value: 'all', label: t('modelPlaza.controls.allGroups') },
  ...props.groups.map((g) => ({
    value: String(g.id),
    label: g.name,
    disabled: !groupEnabled(g)
  }))
])

const rateOptions = computed<SelectOption[]>(() => [
  { value: 'all', label: t('modelPlaza.controls.allRates') },
  ...props.rates.map((r) => ({
    value: String(r),
    label: `${r}x`,
    disabled: !rateEnabled(r)
  }))
])

function onPlatformChange(val: string | number | null) {
  emit('update:platform', val == null ? 'all' : String(val))
}

function onGroupChange(val: string | number | null) {
  emit('update:groupId', val == null || val === 'all' ? 'all' : Number(val))
}

function onRateChange(val: string | number | null) {
  emit('update:rate', val == null || val === 'all' ? 'all' : Number(val))
}

function resetFilters() {
  emit('update:platform', 'all')
  emit('update:groupId', 'all')
  emit('update:rate', 'all')
  emit('update:search', '')
}

function platformEnabled(p: string): boolean {
  return props.groups.some(
    (g) =>
      g.platform === p &&
      (props.groupId === 'all' || g.id === props.groupId) &&
      (props.rate === 'all' || g.rate === props.rate)
  )
}

function groupEnabled(g: { platform: string; rate: number }): boolean {
  return (
    (props.platform === 'all' || g.platform === props.platform) &&
    (props.rate === 'all' || g.rate === props.rate)
  )
}

function rateEnabled(r: number): boolean {
  return props.groups.some(
    (g) =>
      g.rate === r &&
      (props.platform === 'all' || g.platform === props.platform) &&
      (props.groupId === 'all' || g.id === props.groupId)
  )
}
</script>

<style scoped>
.v6-filter-select :deep(.select-trigger) {
  height: 2.25rem;
  min-height: 2.25rem;
  border-radius: 12px;
  padding: 0.25rem 0.625rem 0.25rem 0.75rem;
  font-size: 0.75rem;
  font-weight: 500;
}
</style>
