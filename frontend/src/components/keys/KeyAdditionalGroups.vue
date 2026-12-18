<template>
  <fieldset class="mt-3 min-w-0 space-y-3" data-testid="key-additional-groups">
    <legend class="input-label">{{ t('keys.additionalGroups') }}</legend>
    <p class="input-hint">{{ t('keys.multiGroupHint') }}</p>
    <div class="grid min-w-0 grid-cols-1 gap-2 sm:grid-cols-2">
      <label class="min-w-0 text-xs text-gray-500 dark:text-gray-400">
        {{ t('keys.groupPlatformFilter') }}
        <select v-model="platform" class="input mt-1 w-full min-w-0" data-testid="group-platform-filter">
          <option value="">{{ t('keys.allGroupPlatforms') }}</option>
          <option v-for="item in platforms" :key="item" :value="item">{{ platformLabel(item) }}</option>
        </select>
      </label>
      <label class="min-w-0 text-xs text-gray-500 dark:text-gray-400">
        {{ t('keys.groupRateSort') }}
        <select v-model="sortOrder" class="input mt-1 w-full min-w-0" data-testid="group-rate-sort">
          <option value="default">{{ t('keys.groupDefaultOrder') }}</option>
          <option value="asc">{{ t('keys.groupRateAscending') }}</option>
          <option value="desc">{{ t('keys.groupRateDescending') }}</option>
        </select>
      </label>
    </div>
    <p class="text-xs text-gray-500 dark:text-gray-400" aria-live="polite">
      {{ t('keys.groupSelectionSummary', { visible: visibleGroups.length, selected: selectedIDs.size, max: maxGroups }) }}
    </p>
    <div
      v-if="orderedAdditionalGroups.length > 0"
      class="space-y-1.5 rounded-lg border border-gray-200 bg-gray-50/70 p-2.5 dark:border-dark-600 dark:bg-dark-800/50"
      data-testid="key-group-order"
    >
      <p class="text-xs font-medium text-gray-600 dark:text-gray-300">
        {{ t('keys.groupFailoverOrder') }}
      </p>
      <ol class="space-y-1">
        <li
          v-if="primaryGroup"
          class="flex items-center justify-between gap-2 rounded bg-white px-2 py-1 text-xs dark:bg-dark-900"
        >
          <span class="flex min-w-0 items-center gap-1.5">
            <span class="inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-full bg-primary-100 font-semibold text-primary-700 dark:bg-primary-900/40 dark:text-primary-300">1</span>
            <span class="truncate font-medium text-gray-800 dark:text-gray-100">{{ primaryGroup.name }}</span>
            <span class="shrink-0 rounded bg-primary-50 px-1.5 py-0.5 text-[10px] font-medium text-primary-700 dark:bg-primary-900/30 dark:text-primary-300">{{ t('keys.primaryGroupBadge') }}</span>
          </span>
        </li>
        <li
          v-for="(group, idx) in orderedAdditionalGroups"
          :key="group.id"
          class="flex items-center justify-between gap-2 rounded bg-white px-2 py-1 text-xs dark:bg-dark-900"
          :data-testid="`key-group-order-item-${group.id}`"
        >
          <span class="flex min-w-0 items-center gap-1.5">
            <span class="inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-full bg-gray-100 font-semibold text-gray-600 dark:bg-dark-700 dark:text-gray-300">{{ (primaryGroup ? 2 : 1) + idx }}</span>
            <span class="truncate text-gray-700 dark:text-gray-200">{{ group.name }}</span>
          </span>
          <span class="flex shrink-0 items-center gap-1">
            <button
              type="button"
              class="rounded border border-gray-200 px-1.5 py-0.5 text-[11px] text-gray-600 hover:bg-gray-100 disabled:cursor-not-allowed disabled:opacity-40 dark:border-dark-600 dark:text-gray-300 dark:hover:bg-dark-700"
              :disabled="idx === 0"
              :aria-label="t('keys.moveGroupUp')"
              :data-testid="`move-group-up-${group.id}`"
              @click="moveGroup(group.id, -1)"
            >
              ↑
            </button>
            <button
              type="button"
              class="rounded border border-gray-200 px-1.5 py-0.5 text-[11px] text-gray-600 hover:bg-gray-100 disabled:cursor-not-allowed disabled:opacity-40 dark:border-dark-600 dark:text-gray-300 dark:hover:bg-dark-700"
              :disabled="idx === orderedAdditionalGroups.length - 1"
              :aria-label="t('keys.moveGroupDown')"
              :data-testid="`move-group-down-${group.id}`"
              @click="moveGroup(group.id, 1)"
            >
              ↓
            </button>
          </span>
        </li>
      </ol>
    </div>
    <div class="max-h-60 space-y-1 overflow-y-auto rounded-lg border border-gray-200 p-2 dark:border-dark-600">
      <label
        v-for="group in visibleGroups"
        :key="group.id"
        class="flex min-w-0 cursor-pointer items-start gap-2 rounded-md p-2 text-sm hover:bg-gray-50 dark:hover:bg-dark-800"
        :class="isDisabled(group.id) && 'cursor-not-allowed opacity-50'"
      >
        <input
          type="checkbox"
          :value="group.id"
          :checked="modelValue.includes(group.id)"
          :disabled="isDisabled(group.id)"
          class="mt-1 h-4 w-4 shrink-0 rounded border-gray-300 text-primary-500 focus:ring-primary-500 dark:border-dark-500"
          @change="toggleGroup(group.id, ($event.target as HTMLInputElement).checked)"
        />
        <GroupBadge
          :name="group.name"
          :platform="group.platform"
          :subscription-type="group.subscription_type"
          :rate-multiplier="group.rate_multiplier"
          :user-rate-multiplier="userRates[group.id]"
          :truncate="false"
          always-show-rate
          class="min-w-0 max-w-full [&>span:last-child]:shrink-0 [&>span:last-child]:whitespace-nowrap"
        />
      </label>
      <p v-if="visibleGroups.length === 0" class="px-2 py-4 text-center text-sm text-gray-500 dark:text-gray-400">
        {{ t('keys.noGroupFound') }}
      </p>
    </div>
  </fieldset>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import GroupBadge from '@/components/common/GroupBadge.vue'
import type { Group, GroupPlatform } from '@/types'
import { platformLabel } from '@/utils/platformColors'

const props = withDefaults(defineProps<{
  modelValue: number[]
  groups: Group[]
  primaryGroupId: number | null
  userRates: Record<number, number>
  maxGroups?: number
}>(), { maxGroups: 20 })
const emit = defineEmits<{ 'update:modelValue': [value: number[]] }>()
const { t } = useI18n()
const platform = ref<GroupPlatform | ''>('')
const sortOrder = ref<'default' | 'asc' | 'desc'>('default')
const availableGroups = computed(() => props.groups.filter(group => group.id !== props.primaryGroupId))
const primaryGroup = computed(() => props.primaryGroupId === null ? null : (props.groups.find(group => group.id === props.primaryGroupId) ?? null))
const orderedAdditionalGroups = computed(() => {
  const byID = new Map(props.groups.map(group => [group.id, group]))
  const out: Group[] = []
  for (const id of props.modelValue) {
    if (id === props.primaryGroupId) continue
    const group = byID.get(id)
    if (group) out.push(group)
  }
  return out
})
const platforms = computed(() => [...new Set(availableGroups.value.map(group => group.platform))])
const selectedIDs = computed(() => new Set([
  ...props.modelValue,
  ...(props.primaryGroupId === null ? [] : [props.primaryGroupId])
]))
const visibleGroups = computed(() => {
  const result = availableGroups.value.filter(group => !platform.value || group.platform === platform.value)
  if (sortOrder.value === 'default') return result
  const direction = sortOrder.value === 'asc' ? 1 : -1
  // Match the displayed personal rate, including a valid zero multiplier.
  return result.sort((a, b) => direction * (
    (props.userRates[a.id] ?? a.rate_multiplier) - (props.userRates[b.id] ?? b.rate_multiplier)
  ))
})
// A primary-group change or refreshed catalog may remove the filtered platform.
watch(platforms, values => {
  if (platform.value && !values.includes(platform.value)) platform.value = ''
})
const isDisabled = (id: number) => !props.modelValue.includes(id) && selectedIDs.value.size >= props.maxGroups
const toggleGroup = (id: number, checked: boolean) => {
  if (checked && (isDisabled(id) || props.modelValue.includes(id))) return
  emit('update:modelValue', checked ? [...props.modelValue, id] : props.modelValue.filter(value => value !== id))
}
const moveGroup = (id: number, delta: -1 | 1) => {
  const ordered = orderedAdditionalGroups.value.map(group => group.id)
  const index = ordered.indexOf(id)
  const targetIndex = index + delta
  if (index < 0 || targetIndex < 0 || targetIndex >= ordered.length) return
  const next = [...ordered]
  ;[next[index], next[targetIndex]] = [next[targetIndex], next[index]]
  const knownSet = new Set(ordered)
  const preservedPrimary = props.modelValue.filter(value => value === props.primaryGroupId)
  const preservedUnknown = props.modelValue.filter(value => value !== props.primaryGroupId && !knownSet.has(value))
  emit('update:modelValue', [...preservedPrimary, ...next, ...preservedUnknown])
}
</script>
