<template>
  <BaseDialog
    :show="Boolean(model)"
    :title="model ? resolvedTitle : t('modelPlaza.videoModal.title')"
    width="extra-wide"
    @close="emit('close')"
  >
    <div v-if="model" class="space-y-3.5" data-testid="plaza-video-modal">
      <!-- Compact Spec Strip -->
      <div class="flex flex-wrap items-center gap-1.5 text-xs">
        <span class="rounded-md bg-gray-900/[0.06] px-2 py-0.5 font-medium text-gray-700 dark:bg-white/[0.08] dark:text-dark-200">
          {{ model.family }}
        </span>
        <span
          class="rounded-md px-2 py-0.5 font-medium"
          :class="
            model.billing_unit === 'second'
              ? 'bg-sky-500/10 text-sky-700 dark:text-sky-300'
              : 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
          "
        >
          {{
            model.billing_unit === 'second'
              ? t('modelPlaza.video.unitSecond')
              : t('modelPlaza.video.unitGeneration')
          }}
        </span>
        <span
          v-if="model.prompt_max_length"
          class="rounded-md bg-gray-900/[0.05] px-2 py-0.5 tabular-nums text-gray-600 dark:bg-white/[0.06] dark:text-dark-300"
        >
          {{ t('modelPlaza.videoModal.maxPromptSpec', { count: model.prompt_max_length }) }}
        </span>
        <code class="rounded-md bg-gray-900/[0.05] px-2 py-0.5 font-mono text-[11px] text-gray-700 dark:bg-white/[0.08] dark:text-dark-200">
          {{ model.id }}
        </code>
        <button
          type="button"
          class="inline-flex items-center gap-1 rounded-md border border-slate-300 px-2 py-0.5 text-gray-700 transition hover:border-primary-400 hover:text-primary-600 dark:border-white/20 dark:text-dark-200 dark:hover:text-primary-400"
          @click="copyText(model.id, 'id')"
        >
          <Icon :name="copiedKey === 'id' ? 'check' : 'copy'" size="xs" :class="{ 'text-emerald-500': copiedKey === 'id' }" />
          {{ copiedKey === 'id' ? t('modelPlaza.video.copied') : t('modelPlaza.video.copyId') }}
        </button>
      </div>

      <!-- Full Untruncated Description -->
      <p
        v-if="model.description"
        class="text-xs leading-relaxed text-gray-600 dark:text-dark-300"
        data-testid="video-modal-description"
      >
        {{ model.description }}
      </p>

      <!-- Clean Two-Column Layout (flat inner panels inside opaque elevated modal -> zero bleed) -->
      <div class="grid gap-4 lg:grid-cols-2">
        <!-- Left: Price Estimator -->
        <div class="space-y-3 rounded-2xl border border-slate-300/85 bg-slate-50/90 p-3.5 dark:border-white/20 dark:bg-white/[0.04]">
          <h4 class="text-sm font-semibold text-gray-900 dark:text-white">
            {{ t('modelPlaza.videoModal.estimatorTitle') }}
          </h4>

          <div class="space-y-1">
            <span class="block text-[11px] font-medium text-gray-500 dark:text-dark-400">
              {{ t('modelPlaza.videoModal.mode') }}
            </span>
            <div class="flex flex-wrap gap-1.5">
              <button
                v-for="cap in model.capabilities"
                :key="cap"
                type="button"
                class="rounded-lg px-2.5 py-1 text-xs font-medium transition"
                :class="
                  selectedMode === cap
                    ? 'bg-primary-600 text-white shadow-sm'
                    : 'bg-white text-gray-700 ring-1 ring-slate-300 hover:bg-gray-100 dark:bg-dark-800 dark:text-dark-200 dark:ring-white/20'
                "
                @click="selectedMode = cap"
              >
                {{ capabilityLabel(cap) }}
              </button>
            </div>
          </div>

          <div class="grid gap-3 sm:grid-cols-2">
            <div class="space-y-1">
              <span class="block text-[11px] font-medium text-gray-500 dark:text-dark-400">
                {{ t('modelPlaza.videoModal.resolution') }}
              </span>
              <div class="flex flex-wrap gap-1.5">
                <button
                  v-for="res in model.resolutions"
                  :key="res"
                  type="button"
                  class="rounded-lg px-2 py-1 font-mono text-xs font-medium transition"
                  :class="
                    selectedResolution === res
                      ? 'bg-primary-600 text-white shadow-sm'
                      : 'bg-white text-gray-700 ring-1 ring-slate-300 hover:bg-gray-100 dark:bg-dark-800 dark:text-dark-200 dark:ring-white/20'
                  "
                  @click="selectedResolution = res"
                >
                  {{ res }}
                </button>
              </div>
            </div>

            <div class="space-y-1">
              <label for="video-modal-duration" class="block text-[11px] font-medium text-gray-500 dark:text-dark-400">
                {{ t('modelPlaza.videoModal.duration') }}
              </label>
              <div v-if="modeOptions.durations" class="flex flex-wrap gap-1">
                <button
                  v-for="sec in modeOptions.durations"
                  :key="sec"
                  type="button"
                  class="rounded-lg px-2 py-1 font-mono text-xs font-medium tabular-nums transition"
                  :class="
                    selectedSeconds === sec
                      ? 'bg-primary-600 text-white shadow-sm'
                      : 'bg-white text-gray-700 ring-1 ring-slate-300 hover:bg-gray-100 dark:bg-dark-800 dark:text-dark-200 dark:ring-white/20'
                  "
                  @click="selectedSeconds = sec"
                >
                  {{ sec }}s
                </button>
              </div>
              <div v-else class="flex items-center gap-2">
                <input
                  id="video-modal-duration"
                  v-model.number="selectedSeconds"
                  type="number"
                  :min="modeOptions.min"
                  :max="modeOptions.max"
                  step="1"
                  class="input h-8 w-24 py-1 text-xs tabular-nums"
                />
                <span class="text-[11px] tabular-nums text-gray-500 dark:text-dark-400">
                  {{ modeOptions.min }}–{{ modeOptions.max }}s
                </span>
              </div>
            </div>
          </div>

          <div v-if="modeOptions.ratios.length > 0" class="space-y-1">
            <span class="block text-[11px] font-medium text-gray-500 dark:text-dark-400">
              {{ t('modelPlaza.videoModal.aspectRatio') }}
            </span>
            <div class="flex flex-wrap gap-1">
              <button
                v-for="ratio in modeOptions.ratios"
                :key="ratio"
                type="button"
                class="rounded-lg px-2 py-0.5 font-mono text-xs font-medium transition"
                :class="
                  selectedAspect === ratio
                    ? 'bg-primary-600 text-white shadow-sm'
                    : 'bg-white text-gray-700 ring-1 ring-slate-300 hover:bg-gray-100 dark:bg-dark-800 dark:text-dark-200 dark:ring-white/20'
                "
                @click="selectedAspect = ratio"
              >
                {{ ratio }}
              </button>
            </div>
          </div>

          <div v-if="modeOptions.allowVideo" class="flex items-center gap-2.5">
            <label for="video-modal-ref" class="shrink-0 text-[11px] font-medium text-gray-500 dark:text-dark-400">
              {{ t('modelPlaza.videoModal.referenceDuration') }}
            </label>
            <input
              id="video-modal-ref"
              v-model.number="referenceSeconds"
              type="number"
              :min="modeOptions.requireVideo ? 1 : 0"
              max="3600"
              step="1"
              class="input h-8 w-20 py-1 text-xs tabular-nums"
            />
            <span class="text-[11px] text-gray-400 dark:text-dark-500">
              {{
                modeOptions.requireVideo
                  ? t('modelPlaza.videoModal.referenceRequired')
                  : t('modelPlaza.videoModal.referenceOptional')
              }}
            </span>
          </div>

          <!-- Solid Elevated Breakdown Card -->
          <div
            class="rounded-xl border border-primary-500/35 bg-white p-3 dark:border-primary-400/35 dark:bg-dark-900"
            data-testid="video-estimate-summary"
          >
            <template v-if="estimate">
              <dl class="space-y-1 text-xs tabular-nums">
                <div class="flex items-center justify-between text-gray-600 dark:text-dark-300">
                  <dt>{{ t('modelPlaza.videoModal.baseCost') }}</dt>
                  <dd>{{ formatVideoAmount(estimate.base, priceDisplay) }}</dd>
                </div>
                <div
                  v-if="estimate.extraCents > 0n"
                  class="flex items-center justify-between text-gray-600 dark:text-dark-300"
                >
                  <dt>{{ t('modelPlaza.videoModal.referenceSurcharge') }}</dt>
                  <dd>{{ formatVideoAmount(estimate.extra, priceDisplay) }}</dd>
                </div>
                <div
                  class="flex items-center justify-between border-t border-gray-100 pt-1.5 text-sm font-bold text-gray-900 dark:border-white/10 dark:text-white"
                >
                  <dt>{{ t('modelPlaza.videoModal.totalEstimate') }}</dt>
                  <dd data-testid="video-estimate-total">{{ formatVideoAmount(estimate.total, priceDisplay) }}</dd>
                </div>
              </dl>
              <p class="mt-1.5 text-[10px] text-gray-400 dark:text-dark-500">
                {{ t('modelPlaza.videoModal.walletUnitNote') }}
              </p>
            </template>
            <p v-else class="text-xs leading-relaxed text-amber-700 dark:text-amber-300">
              {{ t('modelPlaza.videoModal.estimateUnavailable') }}
            </p>
          </div>
        </div>

        <!-- Right: API Snippets & Velai Pro CTA -->
        <div class="flex min-w-0 flex-col space-y-2.5">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h4 class="text-sm font-semibold text-gray-900 dark:text-white">
              {{ t('modelPlaza.videoModal.apiTitle') }}
            </h4>
            <div class="inline-flex rounded-xl bg-gray-100 p-0.5 dark:bg-white/[0.06]">
              <button
                v-for="tab in snippetTabs"
                :key="tab.id"
                type="button"
                class="rounded-lg px-2 py-1 text-[11px] font-medium transition"
                :class="
                  activeTab === tab.id
                    ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                    : 'text-gray-500 hover:text-gray-900 dark:text-dark-400 dark:hover:text-white'
                "
                @click="activeTab = tab.id"
              >
                {{ tab.label }}
              </button>
            </div>
          </div>

          <div v-if="activeSnippet" class="relative min-w-0 flex-1">
            <button
              type="button"
              class="absolute right-2.5 top-2.5 inline-flex items-center gap-1 rounded-lg bg-white/10 px-2 py-1 text-[11px] font-medium text-gray-200 transition hover:bg-white/20"
              @click="copyText(activeSnippet, 'snippet')"
            >
              <Icon :name="copiedKey === 'snippet' ? 'check' : 'copy'" size="xs" />
              {{
                copiedKey === 'snippet'
                  ? t('modelPlaza.videoModal.copied')
                  : t('modelPlaza.videoModal.copySnippet')
              }}
            </button>
            <pre
              class="max-h-60 overflow-auto rounded-2xl bg-slate-950 p-3.5 pr-20 font-mono text-[11px] leading-relaxed text-slate-100"
            ><code>{{ activeSnippet }}</code></pre>
          </div>
          <p
            v-else
            class="rounded-2xl border border-dashed border-gray-300 p-3.5 text-xs text-gray-500 dark:border-dark-600 dark:text-dark-400"
          >
            {{ t('modelPlaza.videoModal.templateUnavailable') }}
          </p>

          <p class="text-[11px] leading-snug text-gray-500 dark:text-dark-400">
            {{ t('modelPlaza.videoModal.idempotencyNote') }}
          </p>

          <div class="flex flex-wrap items-center justify-between gap-2 rounded-2xl border border-primary-500/20 bg-primary-50 p-3 dark:border-primary-400/25 dark:bg-primary-950/60">
            <p class="min-w-0 flex-1 text-xs leading-snug text-gray-700 dark:text-dark-200">
              {{ t('modelPlaza.videoModal.velaiHint') }}
            </p>
            <div class="flex shrink-0 items-center gap-2">
              <a
                href="/connect?client=video"
                class="btn btn-primary h-8 px-3 py-0 text-xs font-semibold"
                @click.prevent="navigate('/connect?client=video')"
              >
                <Icon name="link" size="xs" />
                {{ t('modelPlaza.videoModal.openConnectHub') }}
              </a>
              <a
                href="/video-tasks"
                class="btn btn-secondary h-8 px-3 py-0 text-xs font-medium"
                @click.prevent="navigate('/video-tasks')"
              >
                {{ t('modelPlaza.videoModal.viewVideoTasks') }}
              </a>
            </div>
          </div>
        </div>
      </div>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, inject, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { routerKey } from 'vue-router'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import type { VideoPlazaCapability, VideoPlazaModel } from '@/api/modelPlaza'
import type { PlazaPriceDisplay } from '@/utils/plazaCurrency'
import { useAppStore } from '@/stores/app'
import {
  VIDEO_CAPABILITY_KEYS,
  buildVideoCreateCurl,
  buildVideoPythonSnippet,
  buildVideoQuoteCurl,
  buildVideoRequestTemplate,
  estimateVideoPrice,
  formatVideoAmount,
  getVideoOptionsFor,
  stripVideoTitleHash,
  type VideoModeOptions
} from '@/utils/videoImport'

const props = defineProps<{
  model: VideoPlazaModel | null
  displayTitle?: string
  priceDisplay?: PlazaPriceDisplay
}>()

const emit = defineEmits<{
  close: []
}>()

const { t } = useI18n()
const appStore = useAppStore()
const router = inject(routerKey, null)

const selectedMode = ref<VideoPlazaCapability>('text-to-video')
const selectedResolution = ref('720p')
const selectedSeconds = ref(5)
const selectedAspect = ref('')
const referenceSeconds = ref(0)
const activeTab = ref<'quote' | 'create' | 'python' | 'json'>('quote')
const copiedKey = ref('')
let copyTimer: ReturnType<typeof setTimeout> | undefined

const resolvedTitle = computed(() =>
  props.displayTitle || (props.model ? stripVideoTitleHash(props.model.name) : '')
)

function capabilityLabel(cap: string): string {
  if (Object.prototype.hasOwnProperty.call(VIDEO_CAPABILITY_KEYS, cap)) {
    const key = VIDEO_CAPABILITY_KEYS[cap as VideoPlazaCapability]
    return t(`modelPlaza.video.capabilities.${key}`)
  }
  return cap
}

const apiBaseUrl = computed(
  () => appStore.cachedPublicSettings?.api_base_url || window.location.origin
)

const modeOptions = computed<VideoModeOptions>(() => {
  if (!props.model) {
    return {
      rule: {},
      min: 1,
      max: 60,
      durations: undefined,
      seconds: 5,
      ratios: [],
      allowVideo: false,
      requireVideo: false
    }
  }
  return getVideoOptionsFor(props.model, selectedMode.value, selectedResolution.value)
})

function syncDefaultsForMode() {
  const opts = modeOptions.value
  selectedSeconds.value = opts.seconds
  selectedAspect.value = opts.ratios[0] || ''
  referenceSeconds.value = opts.requireVideo ? 5 : 0
}

watch(
  () => props.model,
  (m) => {
    if (!m) return
    selectedMode.value = m.capabilities[0] || 'text-to-video'
    selectedResolution.value = m.resolutions[0] || '720p'
    activeTab.value = 'quote'
    syncDefaultsForMode()
  },
  { immediate: true }
)

watch([selectedMode, selectedResolution], () => {
  if (!props.model) return
  syncDefaultsForMode()
})

const safeSeconds = computed(() => {
  const n = Math.floor(Number(selectedSeconds.value))
  return Number.isSafeInteger(n) ? n : 0
})

const safeReference = computed(() => {
  if (!modeOptions.value.allowVideo) return 0
  const n = Math.floor(Number(referenceSeconds.value))
  return Number.isSafeInteger(n) && n >= 0 ? n : -1
})

const estimate = computed(() => {
  if (!props.model || safeReference.value < 0) return null
  return estimateVideoPrice(
    props.model,
    selectedMode.value,
    selectedResolution.value,
    safeSeconds.value,
    safeReference.value
  )
})

const payloadJson = computed(() => {
  if (!props.model || safeReference.value < 0) return null
  return buildVideoRequestTemplate(
    props.model,
    selectedMode.value,
    selectedResolution.value,
    safeSeconds.value,
    selectedAspect.value,
    safeReference.value,
    t('modelPlaza.videoModal.promptDefault')
  )
})

const snippetTabs = computed(() => [
  { id: 'quote' as const, label: t('modelPlaza.videoModal.tabQuote') },
  { id: 'create' as const, label: t('modelPlaza.videoModal.tabCreate') },
  { id: 'python' as const, label: t('modelPlaza.videoModal.tabPython') },
  { id: 'json' as const, label: t('modelPlaza.videoModal.tabJson') }
])

const activeSnippet = computed(() => {
  if (!payloadJson.value) return null
  switch (activeTab.value) {
    case 'quote':
      return buildVideoQuoteCurl(apiBaseUrl.value, payloadJson.value)
    case 'create':
      return buildVideoCreateCurl(apiBaseUrl.value, payloadJson.value)
    case 'python':
      return buildVideoPythonSnippet(apiBaseUrl.value, payloadJson.value)
    case 'json':
      return payloadJson.value
  }
})

async function copyText(text: string, key: string) {
  try {
    await navigator.clipboard.writeText(text)
    copiedKey.value = key
    if (copyTimer) clearTimeout(copyTimer)
    copyTimer = setTimeout(() => {
      if (copiedKey.value === key) copiedKey.value = ''
    }, 1500)
  } catch {
    // Clipboard unavailable.
  }
}

function navigate(path: string) {
  emit('close')
  if (router) {
    void router.push(path)
  } else {
    window.location.assign(path)
  }
}

onUnmounted(() => {
  if (copyTimer) clearTimeout(copyTimer)
})
</script>
