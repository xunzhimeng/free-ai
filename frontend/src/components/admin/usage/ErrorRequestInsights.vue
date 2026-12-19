<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import DOMPurify from 'dompurify'
import type { OpsErrorInsights } from '@/api/admin/ops'
import ErrorReportDetails from './ErrorReportDetails.vue'

const props = defineProps<{ data: OpsErrorInsights | null; loading: boolean; failed: boolean }>()
const { t, te, locale } = useI18n()
const number = (value: number) => new Intl.NumberFormat(locale.value).format(value)
const detailsHTML = computed(() => DOMPurify.sanitize(props.data?.details_html ?? '', {
  ALLOWED_TAGS: ['p', 'table', 'thead', 'tbody', 'tr', 'th', 'td', 'br', 'a'],
  ALLOWED_ATTR: ['href', 'cellspacing', 'cellpadding', 'scope'],
}))
const showDistributions = ref(false)
const highlights = computed(() => (['types', 'accounts'] as const).map(dimension => {
  const bucket = [...(props.data?.[dimension] ?? [])].filter(item => item.key !== '__other__').sort((a, b) => b.count - a.count)[0]
  const label = !bucket?.key ? t(dimension === 'accounts' ? 'errorInsights.unassigned' : 'errorInsights.unknown') : bucket.label
  return { dimension, label: dimension === 'types' && te(`errorInsights.typeLabels.${bucket?.key}`) ? t(`errorInsights.typeLabels.${bucket?.key}`) + ` · ${label}` : label, count: bucket?.count ?? 0, percent: props.data?.total ? ((bucket?.count ?? 0) / props.data.total * 100).toFixed(1) : '0.0' }
}))
const colors = ['#6366F1', '#0EA5E9', '#8B5CF6', '#E11D48']
const charts = computed(() => (['types', 'accounts', 'groups', 'models'] as const).map((dimension, index) => {
  const buckets = (props.data?.[dimension] ?? []).map(bucket => ({
    ...bucket,
    label: bucket.key === '__other__' ? t('errorInsights.other') : !bucket.key ? t(`errorInsights.${dimension === 'accounts' || dimension === 'groups' ? 'unassigned' : 'unknown'}`) : bucket.label,
    percent: props.data?.total ? (bucket.count / props.data.total * 100).toFixed(1) : '0.0',
  }))
  return { dimension, buckets, color: colors[index] }
}))
const windowLabel = computed(() => {
  if (!props.data?.start_time || !props.data?.end_time) return ''
  const format = (value: string) => {
    const date = new Date(value)
    return Number.isNaN(date.getTime()) ? '' : date.toISOString().slice(0, 16).replace('T', ' ')
  }
  return `${format(props.data.start_time)} → ${format(props.data.end_time)} UTC`
})
</script>

<template>
  <section data-testid="error-request-insights" aria-live="polite" :aria-busy="loading" class="min-w-0 space-y-4">
    <div class="flex flex-wrap items-end justify-between gap-3">
      <div>
        <div class="flex flex-wrap items-center gap-2">
          <h2 class="text-lg font-semibold text-slate-900 dark:text-white">{{ t('errorInsights.title') }}</h2>
          <span v-if="data && !loading && !failed" class="rounded-md border border-slate-200 bg-slate-100 px-2 py-0.5 text-xs font-medium tabular-nums text-slate-700 dark:border-dark-600 dark:bg-dark-700 dark:text-gray-200">{{ t('errorInsights.total', { count: number(data.total) }) }}</span>
        </div>
        <p class="mt-1 text-xs leading-5 text-slate-600 dark:text-gray-400">{{ t('errorInsights.shortHint') }}</p>
      </div>
      <div v-if="data && !loading && !failed" class="min-w-0 text-xs text-slate-600 dark:text-gray-400">
        <p v-if="data.site_name" class="truncate font-medium text-slate-800 dark:text-gray-200">{{ data.site_name }}</p>
        <p v-if="windowLabel" class="mt-0.5 break-words tabular-nums">{{ windowLabel }}</p>
      </div>
    </div>
    <p v-if="failed" role="alert" class="card p-6 text-sm text-red-600 dark:text-red-400">{{ t('errorInsights.failed') }}</p>
    <template v-else>
      <div v-if="data && !loading && data.total" class="card overflow-hidden">
        <div class="grid divide-y divide-slate-200 dark:divide-dark-700 md:grid-cols-3 md:divide-x md:divide-y-0">
          <div class="px-5 py-4">
            <p class="text-xs font-medium text-slate-600 dark:text-gray-400">{{ t('errorInsights.sampleTotal') }}</p>
            <p class="mt-1.5 text-2xl font-semibold tracking-tight tabular-nums text-slate-900 dark:text-white">{{ number(data.total) }}<span class="ml-2 text-xs font-normal tracking-normal text-slate-500">{{ t('errorInsights.recordsUnit') }}</span></p>
          </div>
          <div v-for="item in highlights" :key="item.dimension" class="min-w-0 px-5 py-4">
            <p class="text-xs font-medium text-slate-600 dark:text-gray-400">{{ t(`errorInsights.highlight.${item.dimension}`) }}</p>
            <p class="mt-1.5 truncate text-sm font-semibold text-slate-900 dark:text-gray-100" :title="item.label">{{ item.label }}</p>
            <p class="mt-1 text-xs tabular-nums text-slate-600 dark:text-gray-400">{{ number(item.count) }} {{ t('errorInsights.recordsUnit') }} <span class="mx-1 text-slate-400">·</span> {{ item.percent }}%</p>
          </div>
        </div>
      </div>
      <button type="button" class="text-xs font-medium text-primary-600 hover:underline dark:text-primary-400" :aria-expanded="showDistributions" @click="showDistributions = !showDistributions">{{ t(showDistributions ? 'errorInsights.hideDistributions' : 'errorInsights.showDistributions') }}</button>
      <div v-if="showDistributions || loading || !data?.total" class="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <article v-for="chart in charts" :key="chart.dimension" class="card min-w-0 p-4">
          <h3 class="mb-3 flex items-center gap-2 text-xs font-semibold text-slate-800 dark:text-gray-200"><span class="h-2 w-2 rounded-full" :style="{ backgroundColor: chart.color }" aria-hidden="true" />{{ t(`errorInsights.${chart.dimension}`) }}</h3>
          <div v-if="loading" class="flex h-32 items-center justify-center text-xs text-slate-500">{{ t('common.loading') }}</div>
          <div v-else-if="!data?.total || !chart.buckets.length" class="flex h-32 items-center justify-center rounded-lg border border-dashed border-slate-200 text-xs text-slate-500 dark:border-dark-700">{{ t('common.noData') }}</div>
          <template v-else>
            <ul class="space-y-2.5">
              <li v-for="bucket in chart.buckets.slice(0, 3)" :key="bucket.key" class="text-xs">
                <div class="mb-1 flex items-center gap-2">
                  <span class="min-w-0 flex-1 truncate text-slate-700 dark:text-gray-300" :title="bucket.label">{{ bucket.label }}</span>
                  <span class="font-medium tabular-nums text-slate-900 dark:text-gray-100">{{ number(bucket.count) }}</span><span class="w-12 text-right tabular-nums text-slate-500 dark:text-slate-400">{{ bucket.percent }}%</span>
                </div>
                <div class="h-1.5 overflow-hidden rounded-full bg-slate-900/[0.06] dark:bg-white/[0.08]" aria-hidden="true"><div class="h-full rounded-full" :style="{ width: `${Math.min(100, Number(bucket.percent))}%`, backgroundColor: chart.color }" /></div>
              </li>
            </ul>
            <details v-if="chart.buckets.length > 3" class="mt-3 border-t border-slate-200 pt-2 dark:border-dark-700">
              <summary class="cursor-pointer text-xs font-medium text-slate-600 dark:text-gray-400">{{ t('errorInsights.moreBuckets', { count: chart.buckets.length - 3 }) }}</summary>
              <ul class="mt-2.5 space-y-2">
                <li v-for="bucket in chart.buckets.slice(3)" :key="bucket.key" class="flex items-start gap-2 text-xs">
                  <span class="min-w-0 flex-1 break-words text-slate-700 dark:text-gray-300">{{ bucket.label }}</span>
                  <span class="font-medium tabular-nums text-slate-900 dark:text-gray-100">{{ number(bucket.count) }}</span><span class="w-12 shrink-0 text-right tabular-nums text-slate-500 dark:text-slate-400">{{ bucket.percent }}%</span>
                </li>
              </ul>
            </details>
          </template>
        </article>
      </div>
      <ErrorReportDetails v-if="!loading && data?.details" :data="data" />
      <section v-else-if="!loading && data?.details_html" class="legacy-report card overflow-x-auto p-5" data-testid="error-report-details">
        <!-- Compatibility for older API responses; never render unsanitized HTML. -->
        <div v-html="detailsHTML" />
      </section>
    </template>
  </section>
</template>

<style scoped>
.legacy-report :deep(table) { @apply mt-4 w-full text-left text-xs; }
.legacy-report :deep(th) { @apply whitespace-nowrap border-b border-slate-200 bg-slate-50 px-3 py-2.5 font-semibold text-slate-600 dark:border-dark-600 dark:bg-dark-700 dark:text-gray-300; }
.legacy-report :deep(td) { @apply border-b border-slate-200 px-3 py-3 align-top leading-6 dark:border-dark-700; }
.legacy-report :deep(p) { @apply my-2 text-xs leading-6 text-slate-600 dark:text-gray-400; }
.legacy-report :deep(a) { @apply text-primary-600 underline dark:text-primary-400; }
</style>
