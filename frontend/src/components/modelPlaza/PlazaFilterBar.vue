<template>
  <div class="flex flex-wrap items-center gap-2">
    <select
      :value="platform"
      :aria-label="t('modelPlaza.filters.platformLabel')"
      data-testid="plaza-filter-platform"
      class="input h-9 w-auto min-w-[7.5rem] rounded-xl py-1 pl-3 pr-8 text-xs font-medium"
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
      class="input h-9 w-auto max-w-[14rem] rounded-xl py-1 pl-3 pr-8 text-xs font-medium"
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
      class="input h-9 w-auto min-w-[6.75rem] rounded-xl py-1 pl-3 pr-8 font-mono text-xs font-medium"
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
      class="inline-flex h-9 items-center gap-1 rounded-xl px-2.5 text-xs font-medium text-gray-500 transition hover:bg-gray-900/[0.05] hover:text-gray-900 dark:text-dark-300 dark:hover:bg-white/[0.08] dark:hover:text-white"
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
