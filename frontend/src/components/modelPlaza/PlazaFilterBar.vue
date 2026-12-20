<template>
  <div class="v6-plaza-filter flex shrink-0 flex-wrap items-center gap-1.5 lg:flex-nowrap">
    <select
      :value="platform"
      :aria-label="t('modelPlaza.filters.platformLabel')"
      data-testid="plaza-filter-platform"
      class="v6-select h-9 w-auto min-w-[6.75rem] max-w-[9.5rem]"
      @change="$emit('update:platform', ($event.target as HTMLSelectElement).value)"
    >
      <option value="all">{{ t('modelPlaza.controls.allPlatforms') }}</option>
      <option
        v-for="p in platforms"
        :key="`platform-${p}`"
        :value="p"
        :disabled="!platformEnabled(p)"
      >
        {{ p }}
      </option>
    </select>

    <select
      :value="groupId === 'all' ? 'all' : String(groupId)"
      :aria-label="t('modelPlaza.filters.groupLabel')"
      data-testid="plaza-filter-group"
      class="v6-select h-9 w-auto min-w-[6.75rem] max-w-[11rem]"
      @change="onGroupChange(($event.target as HTMLSelectElement).value)"
    >
      <option value="all">{{ t('modelPlaza.controls.allGroups') }}</option>
      <option
        v-for="g in groups"
        :key="`group-${g.id}`"
        :value="String(g.id)"
        :disabled="!groupEnabled(g)"
      >
        {{ g.name }}
      </option>
    </select>

    <select
      :value="rate === 'all' ? 'all' : String(rate)"
      :aria-label="t('modelPlaza.filters.rateLabel')"
      data-testid="plaza-filter-rate"
      class="v6-select h-9 w-auto min-w-[6rem] max-w-[7.5rem] tabular-nums"
      @change="onRateChange(($event.target as HTMLSelectElement).value)"
    >
      <option value="all">{{ t('modelPlaza.controls.allRates') }}</option>
      <option
        v-for="r in rates"
        :key="`rate-${r}`"
        :value="String(r)"
        :disabled="!rateEnabled(r)"
      >
        {{ r }}x
      </option>
    </select>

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

function onGroupChange(val: string) {
  emit('update:groupId', val === 'all' ? 'all' : Number(val))
}

function onRateChange(val: string) {
  emit('update:rate', val === 'all' ? 'all' : Number(val))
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
.v6-select {
  appearance: none !important;
  -webkit-appearance: none !important;
  -moz-appearance: none !important;
  border-radius: 12px;
  border: 1px solid rgba(15, 23, 42, 0.22);
  background-color: rgba(255, 255, 255, 0.88);
  background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='14' height='14' viewBox='0 0 24 24' fill='none' stroke='%23334155' stroke-width='2.2' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpath d='m6 9 6 6 6-6'/%3E%3C/svg%3E") !important;
  background-repeat: no-repeat !important;
  background-position: right 0.625rem center !important;
  background-size: 0.875rem !important;
  padding: 0.25rem 2rem 0.25rem 0.75rem;
  font-size: 0.75rem;
  font-weight: 500;
  color: var(--v6-ink, #0b1220);
  box-shadow: inset 0 1px 2px rgba(15, 23, 42, 0.05);
  outline: none;
  transition: border-color 0.16s ease, box-shadow 0.16s ease, background-color 0.16s ease;
}

.v6-select:hover {
  background-color: #ffffff;
  border-color: rgb(var(--c-primary-500, 59 130 246) / 0.55);
}

.v6-select:focus {
  background-color: #ffffff;
  border-color: rgb(var(--c-primary-600, 37 99 235));
  box-shadow: 0 0 0 3px rgb(var(--c-primary-500, 59 130 246) / 0.18);
}

.v6-select option {
  background-color: #fafbfd;
  color: #0b0e17;
}
</style>

<style>
.dark .v6-plaza-filter .v6-select {
  border-color: rgba(255, 255, 255, 0.20);
  background-color: rgba(8, 13, 24, 0.84);
  background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='14' height='14' viewBox='0 0 24 24' fill='none' stroke='%23CBD5E1' stroke-width='2.2' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpath d='m6 9 6 6 6-6'/%3E%3C/svg%3E") !important;
  color: #ffffff;
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.22);
}

.dark .v6-plaza-filter .v6-select:hover {
  background-color: rgba(15, 22, 36, 0.94);
  border-color: rgba(255, 255, 255, 0.36);
}

.dark .v6-plaza-filter .v6-select option {
  background-color: #0f1626;
  color: #f8fafc;
}
</style>
