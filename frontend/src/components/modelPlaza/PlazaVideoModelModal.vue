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
        <span class="rounded-lg bg-[rgba(15,23,42,0.048)] px-2 py-0.5 font-medium text-[color:var(--v6-ink-2,#263247)] dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E6EDF7)]">
          {{ model.family }}
        </span>
        <span
          class="rounded-lg px-2 py-0.5 font-medium"
          :class="
            model.billing_unit === 'second'
              ? 'bg-[var(--v6-dur-bg,rgba(14,165,233,0.11))] text-[color:var(--v6-dur-fg,#0369A1)] dark:text-[color:var(--v6-dur-fg,#7DD3FC)]'
              : 'bg-[rgba(15,23,42,0.048)] text-[color:var(--v6-ink-2,#263247)] dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E6EDF7)]'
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
          class="rounded-lg bg-[rgba(15,23,42,0.048)] px-2 py-0.5 tabular-nums text-[color:var(--v6-ink-2,#263247)] dark:bg-white/[0.07] dark:text-[color:var(--v6-ink-3,#B8C7DC)]"
        >
          {{ t('modelPlaza.videoModal.maxPromptSpec', { count: model.prompt_max_length }) }}
        </span>
        <code class="rounded-lg border border-[rgba(13,148,136,0.24)] bg-[rgba(13,148,136,0.09)] px-2 py-0.5 font-mono text-[11px] font-medium text-[#0F766E] dark:border-[rgba(45,212,191,0.30)] dark:bg-[rgba(20,184,166,0.14)] dark:text-[#5EEAD4]">
          {{ model.id }}
        </code>
        <button
          type="button"
          class="inline-flex items-center gap-1 rounded-lg border border-slate-900/[0.18] bg-white/75 px-2 py-0.5 text-[color:var(--v6-ink-2,#263247)] transition hover:border-indigo-500/35 hover:bg-white/95 dark:border-white/20 dark:bg-[#0D1322]/85 dark:hover:border-white/35 dark:text-[color:var(--v6-ink-2,#E6EDF7)] dark:hover:bg-white/[0.14]"
          @click="copyText(model.id, 'id')"
        >
          <Icon :name="copiedKey === 'id' ? 'check' : 'copy'" size="xs" :class="{ 'text-[#047857] dark:text-[#4ADE80]': copiedKey === 'id' }" />
          {{ copiedKey === 'id' ? t('modelPlaza.video.copied') : t('modelPlaza.video.copyId') }}
        </button>
      </div>

      <!-- Full Untruncated Description -->
      <p
        v-if="model.description"
        class="text-xs leading-relaxed text-[color:var(--v6-ink-2,#263247)] dark:text-[color:var(--v6-ink-2,#E6EDF7)]"
        data-testid="video-modal-description"
      >
        {{ model.description }}
      </p>

      <!-- Clean Two-Column Layout (crisp readable inner panels inside modal) -->
      <div class="grid gap-4 lg:grid-cols-2">
        <!-- Left: Price Estimator -->
        <div class="space-y-3 rounded-2xl border border-slate-900/[0.16] bg-[#F4F6FD]/85 p-4 dark:border-white/[0.18] dark:bg-[#0F1626]">
          <h4 class="text-sm font-semibold text-[color:var(--v6-ink,#0B1220)] dark:text-white">
            {{ t('modelPlaza.videoModal.estimatorTitle') }}
          </h4>

          <div class="space-y-1.5">
            <span class="block text-[11px] font-medium text-[color:var(--v6-ink-3,#475569)] dark:text-[color:var(--v6-ink-3,#B8C7DC)]">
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
                    : 'bg-white/75 text-[color:var(--v6-ink-2,#263247)] ring-1 ring-slate-900/[0.18] hover:bg-white/95 dark:bg-[#0D1322]/85 dark:text-[#F8FAFC] dark:ring-white/20 dark:hover:bg-[#162036]'
                "
                @click="selectedMode = cap"
              >
                {{ capabilityLabel(cap) }}
              </button>
            </div>
          </div>

          <div class="grid gap-3 sm:grid-cols-2">
            <div class="space-y-1.5">
              <span class="block text-[11px] font-medium text-[color:var(--v6-ink-3,#475569)] dark:text-[color:var(--v6-ink-3,#B8C7DC)]">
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
                      : 'bg-white/75 text-[color:var(--v6-ink-2,#263247)] ring-1 ring-slate-900/[0.18] hover:bg-white/95 dark:bg-[#0D1322]/85 dark:text-[#F8FAFC] dark:ring-white/20 dark:hover:bg-[#162036]'
                  "
                  @click="selectedResolution = res"
                >
                  {{ res }}
                </button>
              </div>
            </div>

            <div class="space-y-1.5">
              <label for="video-modal-duration" class="block text-[11px] font-medium text-[color:var(--v6-ink-3,#475569)] dark:text-[color:var(--v6-ink-3,#B8C7DC)]">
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
                      : 'bg-white/75 text-[color:var(--v6-ink-2,#263247)] ring-1 ring-slate-900/[0.18] hover:bg-white/95 dark:bg-[#0D1322]/85 dark:text-[#F8FAFC] dark:ring-white/20 dark:hover:bg-[#162036]'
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
                <span class="text-[11px] tabular-nums text-[color:var(--v6-ink-3,#475569)] dark:text-[color:var(--v6-ink-3,#B8C7DC)]">
                  {{ modeOptions.min }}–{{ modeOptions.max }}s
                </span>
              </div>
            </div>
          </div>

          <div v-if="modeOptions.ratios.length > 0" class="space-y-1.5">
            <span class="block text-[11px] font-medium text-[color:var(--v6-ink-3,#475569)] dark:text-[color:var(--v6-ink-3,#B8C7DC)]">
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
                    : 'bg-white/75 text-[color:var(--v6-ink-2,#263247)] ring-1 ring-slate-900/[0.18] hover:bg-white/95 dark:bg-[#0D1322]/85 dark:text-[#F8FAFC] dark:ring-white/20 dark:hover:bg-[#162036]'
                "
                @click="selectedAspect = ratio"
              >
                {{ ratio }}
              </button>
            </div>
          </div>

          <div v-if="modeOptions.allowVideo" class="flex items-center gap-2.5">
            <label for="video-modal-ref" class="shrink-0 text-[11px] font-medium text-[color:var(--v6-ink-3,#475569)] dark:text-[color:var(--v6-ink-3,#B8C7DC)]">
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
            <span class="text-[11px] text-[color:var(--v6-ink-3,#475569)] dark:text-[color:var(--v6-ink-3,#B8C7DC)]">
              {{
                modeOptions.requireVideo
                  ? t('modelPlaza.videoModal.referenceRequired')
                  : t('modelPlaza.videoModal.referenceOptional')
              }}
            </span>
          </div>

          <!-- Crisp Elevated Breakdown Card -->
          <div
            class="rounded-2xl border border-slate-900/[0.16] bg-white/90 p-3.5 shadow-[0_8px_22px_-12px_rgba(32,28,76,0.16)] dark:border-white/[0.20] dark:bg-[#0B101D]"
            data-testid="video-estimate-summary"
          >
            <template v-if="estimate">
              <dl class="space-y-1 text-xs tabular-nums">
                <div class="flex items-center justify-between text-[color:var(--v6-ink-2,#263247)] dark:text-[color:var(--v6-ink-2,#E6EDF7)]">
                  <dt>{{ t('modelPlaza.videoModal.baseCost') }}</dt>
                  <dd>{{ formatVideoAmount(estimate.base, priceDisplay) }}</dd>
                </div>
                <div
                  v-if="estimate.extraCents > 0n"
                  class="flex items-center justify-between text-[color:var(--v6-ink-2,#263247)] dark:text-[color:var(--v6-ink-2,#E6EDF7)]"
                >
                  <dt>{{ t('modelPlaza.videoModal.referenceSurcharge') }}</dt>
                  <dd>{{ formatVideoAmount(estimate.extra, priceDisplay) }}</dd>
                </div>
                <div
                  class="flex items-center justify-between border-t border-slate-900/[0.16] pt-2 text-sm font-bold text-[color:var(--v6-ink,#0B1220)] dark:border-white/[0.18] dark:text-white"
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
              <p class="mt-1.5 text-[10px] text-[color:var(--v6-ink-3,#475569)] dark:text-[color:var(--v6-ink-3,#B8C7DC)]">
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
            <h4 class="text-sm font-semibold text-[color:var(--v6-ink,#0B1220)] dark:text-white">
              {{ t('modelPlaza.videoModal.apiTitle') }}
            </h4>
            <div class="inline-flex rounded-[13px] border border-slate-900/[0.16] bg-[rgba(15,23,42,0.048)] p-[3px] dark:border-white/20 dark:bg-[#080D18]/80">
              <button
                v-for="tab in snippetTabs"
                :key="tab.id"
                type="button"
                class="rounded-[10px] px-2.5 py-1 text-[11px] font-semibold transition"
                :class="
                  activeTab === tab.id
                    ? 'bg-white text-primary-700 shadow-[0_2px_8px_-2px_rgba(37,99,235,0.24),0_0_0_1px_rgba(59,130,246,0.38)] dark:bg-primary-500/25 dark:text-white dark:shadow-[0_0_0_1px_rgba(96,165,250,0.48)]'
                    : 'text-[color:var(--v6-ink-2,#263247)] hover:text-[color:var(--v6-ink,#0B1220)] dark:text-[color:var(--v6-ink-3,#B8C7DC)] dark:hover:text-white'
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
            class="rounded-2xl border border-dashed border-slate-900/[0.18] p-3.5 text-xs text-[color:var(--v6-ink-3,#475569)] dark:border-white/20 dark:text-[color:var(--v6-ink-3,#B8C7DC)]"
          >
            {{ t('modelPlaza.videoModal.templateUnavailable') }}
          </p>

          <p class="text-[11px] leading-snug text-[color:var(--v6-ink-3,#475569)] dark:text-[color:var(--v6-ink-3,#B8C7DC)]">
            {{ t('modelPlaza.videoModal.idempotencyNote') }}
          </p>

          <div class="flex flex-wrap items-center justify-between gap-2 rounded-2xl border border-slate-900/[0.16] bg-[#F4F6FD]/85 p-3.5 dark:border-white/[0.18] dark:bg-[#0F1626]">
            <p class="min-w-0 flex-1 text-xs leading-snug text-[color:var(--v6-ink-2,#263247)] dark:text-[color:var(--v6-ink-2,#E6EDF7)]">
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
