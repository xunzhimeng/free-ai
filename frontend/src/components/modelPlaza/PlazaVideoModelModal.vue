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
        <span class="rounded-lg bg-[rgba(15,23,42,0.048)] px-2 py-0.5 font-medium text-[color:var(--v6-ink-2,#334155)] dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E2E8F4)]">
          {{ model.family }}
        </span>
        <span
          class="rounded-lg px-2 py-0.5 font-medium"
          :class="
            model.billing_unit === 'second'
              ? 'bg-[var(--v6-dur-bg,rgba(14,165,233,0.11))] text-[color:var(--v6-dur-fg,#0369A1)] dark:text-[color:var(--v6-dur-fg,#7DD3FC)]'
              : 'bg-[rgba(15,23,42,0.048)] text-[color:var(--v6-ink-2,#334155)] dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E2E8F4)]'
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
          class="rounded-lg bg-[rgba(15,23,42,0.048)] px-2 py-0.5 tabular-nums text-[color:var(--v6-ink-2,#334155)] dark:bg-white/[0.07] dark:text-[color:var(--v6-ink-3,#A8B6CC)]"
        >
          {{ t('modelPlaza.videoModal.maxPromptSpec', { count: model.prompt_max_length }) }}
        </span>
        <code class="rounded-lg bg-[rgba(15,23,42,0.048)] px-2 py-0.5 font-mono text-[11px] text-[color:var(--v6-ink-2,#334155)] dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E2E8F4)]">
          {{ model.id }}
        </code>
        <button
          type="button"
          class="inline-flex items-center gap-1 rounded-lg border border-[rgba(15,23,42,0.10)] bg-white/80 px-2 py-0.5 text-[color:var(--v6-ink-2,#334155)] transition hover:bg-white dark:border-white/15 dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E2E8F4)] dark:hover:bg-white/[0.14]"
          @click="copyText(model.id, 'id')"
        >
          <Icon :name="copiedKey === 'id' ? 'check' : 'copy'" size="xs" :class="{ 'text-[#047857] dark:text-[#4ADE80]': copiedKey === 'id' }" />
          {{ copiedKey === 'id' ? t('modelPlaza.video.copied') : t('modelPlaza.video.copyId') }}
        </button>
      </div>

      <!-- Full Untruncated Description -->
      <p
        v-if="model.description"
        class="text-xs leading-relaxed text-[color:var(--v6-ink-2,#334155)] dark:text-[color:var(--v6-ink-2,#E2E8F4)]"
        data-testid="video-modal-description"
      >
        {{ model.description }}
      </p>

      <!-- Clean Two-Column Layout (crisp readable inner panels inside modal) -->
      <div class="grid gap-4 lg:grid-cols-2">
        <!-- Left: Price Estimator -->
        <div class="space-y-3 rounded-2xl border border-[rgba(15,23,42,0.08)] bg-[#F7F8FC] p-4 dark:border-white/[0.12] dark:bg-[#1D2132]">
          <h4 class="text-sm font-semibold text-[color:var(--v6-ink,#0F172A)] dark:text-white">
            {{ t('modelPlaza.videoModal.estimatorTitle') }}
          </h4>

          <div class="space-y-1.5">
            <span class="block text-[11px] font-medium text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
              {{ t('modelPlaza.videoModal.mode') }}
            </span>
            <div class="flex flex-wrap gap-1.5">
              <button
                v-for="cap in model.capabilities"
                :key="cap"
                type="button"
                class="rounded-[10px] px-2.5 py-1 text-xs font-medium transition"
                :class="
                  selectedMode === cap
                    ? 'bg-[#10131C] text-white shadow-[0_6px_16px_-6px_rgba(15,23,42,0.42)] dark:bg-white dark:text-[#0B0E17]'
                    : 'bg-white text-[color:var(--v6-ink-2,#334155)] ring-1 ring-[rgba(15,23,42,0.10)] hover:bg-slate-50 dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E2E8F4)] dark:ring-white/15'
                "
                @click="selectedMode = cap"
              >
                {{ capabilityLabel(cap) }}
              </button>
            </div>
          </div>

          <div class="grid gap-3 sm:grid-cols-2">
            <div class="space-y-1.5">
              <span class="block text-[11px] font-medium text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
                {{ t('modelPlaza.videoModal.resolution') }}
              </span>
              <div class="flex flex-wrap gap-1.5">
                <button
                  v-for="res in model.resolutions"
                  :key="res"
                  type="button"
                  class="rounded-[10px] px-2.5 py-1 text-xs font-semibold tabular-nums transition"
                  :class="
                    selectedResolution === res
                      ? 'bg-[#10131C] text-white shadow-[0_6px_16px_-6px_rgba(15,23,42,0.42)] dark:bg-white dark:text-[#0B0E17]'
                      : 'bg-white text-[color:var(--v6-ink-2,#334155)] ring-1 ring-[rgba(15,23,42,0.10)] hover:bg-slate-50 dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E2E8F4)] dark:ring-white/15'
                  "
                  @click="selectedResolution = res"
                >
                  {{ res }}
                </button>
              </div>
            </div>

            <div class="space-y-1.5">
              <label for="video-modal-duration" class="block text-[11px] font-medium text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
                {{ t('modelPlaza.videoModal.duration') }}
              </label>
              <div v-if="modeOptions.durations" class="flex flex-wrap gap-1">
                <button
                  v-for="sec in modeOptions.durations"
                  :key="sec"
                  type="button"
                  class="rounded-[10px] px-2.5 py-1 text-xs font-semibold tabular-nums transition"
                  :class="
                    selectedSeconds === sec
                      ? 'bg-[#10131C] text-white shadow-[0_6px_16px_-6px_rgba(15,23,42,0.42)] dark:bg-white dark:text-[#0B0E17]'
                      : 'bg-white text-[color:var(--v6-ink-2,#334155)] ring-1 ring-[rgba(15,23,42,0.10)] hover:bg-slate-50 dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E2E8F4)] dark:ring-white/15'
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
                <span class="text-[11px] tabular-nums text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
                  {{ modeOptions.min }}–{{ modeOptions.max }}s
                </span>
              </div>
            </div>
          </div>

          <div v-if="modeOptions.ratios.length > 0" class="space-y-1.5">
            <span class="block text-[11px] font-medium text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
              {{ t('modelPlaza.videoModal.aspectRatio') }}
            </span>
            <div class="flex flex-wrap gap-1">
              <button
                v-for="ratio in modeOptions.ratios"
                :key="ratio"
                type="button"
                class="rounded-[10px] px-2 py-0.5 text-xs font-medium tabular-nums transition"
                :class="
                  selectedAspect === ratio
                    ? 'bg-[#10131C] text-white shadow-[0_6px_16px_-6px_rgba(15,23,42,0.42)] dark:bg-white dark:text-[#0B0E17]'
                    : 'bg-white text-[color:var(--v6-ink-2,#334155)] ring-1 ring-[rgba(15,23,42,0.10)] hover:bg-slate-50 dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E2E8F4)] dark:ring-white/15'
                "
                @click="selectedAspect = ratio"
              >
                {{ ratio }}
              </button>
            </div>
          </div>

          <div v-if="modeOptions.allowVideo" class="flex items-center gap-2.5">
            <label for="video-modal-ref" class="shrink-0 text-[11px] font-medium text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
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
            <span class="text-[11px] text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
              {{
                modeOptions.requireVideo
                  ? t('modelPlaza.videoModal.referenceRequired')
                  : t('modelPlaza.videoModal.referenceOptional')
              }}
            </span>
          </div>

          <!-- Crisp Elevated Breakdown Card -->
          <div
            class="rounded-2xl border border-[rgba(15,23,42,0.08)] bg-white p-3.5 shadow-[0_6px_20px_-10px_rgba(30,27,75,0.12)] dark:border-white/[0.12] dark:bg-[#141722]"
            data-testid="video-estimate-summary"
          >
            <template v-if="estimate">
              <dl class="space-y-1 text-xs tabular-nums">
                <div class="flex items-center justify-between text-[color:var(--v6-ink-2,#334155)] dark:text-[color:var(--v6-ink-2,#E2E8F4)]">
                  <dt>{{ t('modelPlaza.videoModal.baseCost') }}</dt>
                  <dd>{{ formatVideoAmount(estimate.base, priceDisplay) }}</dd>
                </div>
                <div
                  v-if="estimate.extraCents > 0n"
                  class="flex items-center justify-between text-[color:var(--v6-ink-2,#334155)] dark:text-[color:var(--v6-ink-2,#E2E8F4)]"
                >
                  <dt>{{ t('modelPlaza.videoModal.referenceSurcharge') }}</dt>
                  <dd>{{ formatVideoAmount(estimate.extra, priceDisplay) }}</dd>
                </div>
                <div
                  class="flex items-center justify-between border-t border-[rgba(15,23,42,0.08)] pt-2 text-sm font-bold text-[color:var(--v6-ink,#0F172A)] dark:border-white/10 dark:text-white"
                >
                  <dt>{{ t('modelPlaza.videoModal.totalEstimate') }}</dt>
                  <dd
                    class="text-lg font-bold tracking-tight tabular-nums text-[color:var(--v6-price-col,#312E81)] dark:text-[color:var(--v6-price-col,#C7D2FE)]"
                    data-testid="video-estimate-total"
                  >
                    {{ formatVideoAmount(estimate.total, priceDisplay) }}
                  </dd>
                </div>
              </dl>
              <p class="mt-1.5 text-[10px] text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
                {{ t('modelPlaza.videoModal.walletUnitNote') }}
              </p>
            </template>
            <p v-else class="text-xs leading-relaxed text-[#B45309] dark:text-[#FCD34D]">
              {{ t('modelPlaza.videoModal.estimateUnavailable') }}
            </p>
          </div>
        </div>

        <!-- Right: API Snippets & Velai Pro CTA -->
        <div class="flex min-w-0 flex-col space-y-2.5">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h4 class="text-sm font-semibold text-[color:var(--v6-ink,#0F172A)] dark:text-white">
              {{ t('modelPlaza.videoModal.apiTitle') }}
            </h4>
            <div class="inline-flex rounded-[13px] border border-[rgba(15,23,42,0.075)] bg-[rgba(15,23,42,0.048)] p-[3px] dark:border-white/[0.12] dark:bg-white/[0.08]">
              <button
                v-for="tab in snippetTabs"
                :key="tab.id"
                type="button"
                class="rounded-[10px] px-2.5 py-1 text-[11px] font-semibold transition"
                :class="
                  activeTab === tab.id
                    ? 'bg-white text-[color:var(--v6-ink,#0F172A)] shadow-[0_4px_12px_-4px_rgba(30,27,75,0.16)] dark:bg-white/15 dark:text-white'
                    : 'text-[color:var(--v6-ink-2,#334155)] hover:text-[color:var(--v6-ink,#0F172A)] dark:text-[color:var(--v6-ink-3,#A8B6CC)] dark:hover:text-white'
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
              class="absolute right-2.5 top-2.5 inline-flex items-center gap-1 rounded-lg bg-white/10 px-2 py-1 text-[11px] font-medium text-slate-100 transition hover:bg-white/20"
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
              class="max-h-60 overflow-auto rounded-2xl bg-[#141722] p-3.5 pr-20 font-mono text-[11px] leading-relaxed text-[#E8ECF5]"
            ><code>{{ activeSnippet }}</code></pre>
          </div>
          <p
            v-else
            class="rounded-2xl border border-dashed border-[rgba(15,23,42,0.14)] p-3.5 text-xs text-[color:var(--v6-ink-3,#5B687E)] dark:border-white/15 dark:text-[color:var(--v6-ink-3,#A8B6CC)]"
          >
            {{ t('modelPlaza.videoModal.templateUnavailable') }}
          </p>

          <p class="text-[11px] leading-snug text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
            {{ t('modelPlaza.videoModal.idempotencyNote') }}
          </p>

          <div class="flex flex-wrap items-center justify-between gap-2 rounded-2xl border border-[rgba(15,23,42,0.08)] bg-[#F7F8FC] p-3.5 dark:border-white/[0.12] dark:bg-[#1D2132]">
            <p class="min-w-0 flex-1 text-xs leading-snug text-[color:var(--v6-ink-2,#334155)] dark:text-[color:var(--v6-ink-2,#E2E8F4)]">
              {{ t('modelPlaza.videoModal.velaiHint') }}
            </p>
            <div class="flex shrink-0 items-center gap-2">
              <a
                href="/connect?client=video"
                class="btn btn-primary h-8 rounded-xl px-3 py-0 text-xs font-semibold"
                @click.prevent="navigate('/connect?client=video')"
              >
                <Icon name="link" size="xs" />
                {{ t('modelPlaza.videoModal.openConnectHub') }}
              </a>
              <a
                href="/video-tasks"
                class="btn btn-secondary h-8 rounded-xl px-3 py-0 text-xs font-medium"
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
