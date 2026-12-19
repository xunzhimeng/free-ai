<template>
  <div
    :class="[
      'flex flex-wrap items-center justify-between gap-2 rounded-2xl border transition-all',
      selectedIds.length > 0
        ? 'mb-3 border-white/15 bg-[#0F121C]/90 px-4 py-2.5 text-white shadow-[inset_0_1px_0_rgba(255,255,255,0.22),0_20px_44px_-14px_rgba(15,23,42,0.45)] backdrop-blur-xl'
        : 'mb-2.5 border-slate-900/[0.08] bg-white/60 px-3 py-1.5 backdrop-blur-md dark:border-white/[0.12] dark:bg-white/[0.06]',
    ]"
  >
    <div class="flex flex-wrap items-center gap-2">
      <span v-if="allResultsSelected" class="text-sm font-semibold text-white">
        {{ t('admin.accounts.bulkActions.selectedAll', { count: selectedIds.length }) }}
      </span>
      <span v-else-if="selectedIds.length > 0" class="text-sm font-semibold text-white">
        {{ t('admin.accounts.bulkActions.selected', { count: selectedIds.length }) }}
      </span>
      <span v-else class="text-xs font-medium text-[#334155] dark:text-[#E2E8F4]">
        {{ t('admin.accounts.bulkEdit.title') }}
      </span>
      <template v-if="selectedIds.length > 0">
        <button
          @click="$emit('select-page')"
          class="text-xs font-medium text-indigo-200 hover:text-white"
        >
          {{ t('admin.accounts.bulkActions.selectCurrentPage') }}
        </button>
      </template>
      <template v-if="!allResultsSelected && totalResults > selectedIds.length">
        <span v-if="selectedIds.length > 0" class="text-white/30">•</span>
        <button
          :disabled="selectingAll"
          @click="$emit('select-all-results')"
          :class="[
            'text-xs font-medium disabled:cursor-not-allowed disabled:opacity-60',
            selectedIds.length > 0 ? 'text-indigo-200 hover:text-white' : 'text-[#3730A3] hover:text-[#312E81] dark:text-[#C7D2FE] dark:hover:text-white'
          ]"
        >
          {{
            selectingAll
              ? t('admin.accounts.bulkActions.selectingAll')
              : t('admin.accounts.bulkActions.selectAllResults', { count: totalResults })
          }}
        </button>
      </template>
      <template v-if="selectedIds.length > 0">
        <span class="text-white/30">•</span>
        <button
          @click="$emit('clear')"
          class="text-xs font-medium text-slate-300 hover:text-white"
        >
          {{ t('admin.accounts.bulkActions.clear') }}
        </button>
      </template>
    </div>
    <div class="flex flex-wrap justify-end gap-2">
      <template v-if="selectedIds.length > 0">
        <button @click="$emit('delete')" class="btn btn-danger btn-sm">{{ t('admin.accounts.bulkActions.delete') }}</button>
        <button @click="$emit('reset-status')" class="rounded-lg bg-white/15 px-2.5 py-1.5 text-xs font-semibold text-white transition hover:bg-white/25">{{ t('admin.accounts.bulkActions.resetStatus') }}</button>
        <button @click="$emit('refresh-token')" class="rounded-lg bg-white/15 px-2.5 py-1.5 text-xs font-semibold text-white transition hover:bg-white/25">{{ t('admin.accounts.bulkActions.refreshToken') }}</button>
        <button @click="$emit('probe-upstream-billing')" class="rounded-lg bg-white/15 px-2.5 py-1.5 text-xs font-semibold text-white transition hover:bg-white/25">{{ t('admin.accounts.bulkActions.probeUpstreamBilling') }}</button>
        <button @click="$emit('toggle-schedulable', true)" class="btn btn-success btn-sm">{{ t('admin.accounts.bulkActions.enableScheduling') }}</button>
        <button @click="$emit('toggle-schedulable', false)" class="btn btn-warning btn-sm">{{ t('admin.accounts.bulkActions.disableScheduling') }}</button>
        <button @click="$emit('edit-selected')" class="rounded-lg bg-white px-2.5 py-1.5 text-xs font-semibold text-[#0F172A] shadow-sm transition hover:bg-indigo-50">{{ t('admin.accounts.bulkActions.edit') }}</button>
        <button v-if="canExport2fa" @click="$emit('export-2fa')" class="rounded-lg bg-white/15 px-2.5 py-1.5 text-xs font-semibold text-white transition hover:bg-white/25">{{ t('admin.accounts.bulkExport2fa.title') }}</button>
      </template>
      <button v-if="selectedIds.length === 0" @click="$emit('edit-filtered')" class="btn btn-primary btn-sm">
        {{ t('admin.accounts.bulkActions.editFiltered', { count: totalResults }) }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

defineProps<{
  selectedIds: number[]
  totalResults: number
  selectingAll: boolean
  allResultsSelected: boolean
  canExport2fa?: boolean
}>()

defineEmits([
  'delete',
  'edit-selected',
  'edit-filtered',
  'clear',
  'select-page',
  'select-all-results',
  'toggle-schedulable',
  'reset-status',
  'refresh-token',
  'probe-upstream-billing',
  'export-2fa'
])

const { t } = useI18n()
</script>
