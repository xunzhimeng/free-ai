<template>
  <div class="space-y-4">
    <!-- OpenAI Fast / UltraFast Forced Tier Section -->
    <div
      v-if="showFastControls"
      class="space-y-3 rounded-xl border border-gray-200 p-4 dark:border-dark-600"
      data-test="key-fast-tier-section"
    >
      <p class="text-sm font-medium text-gray-900 dark:text-white">
        {{ t('keys.fastSectionTitle') }}
      </p>

      <div class="flex items-start justify-between gap-3">
        <div class="min-w-0">
          <label class="text-sm font-medium text-gray-700 dark:text-gray-200">
            {{ t('keys.forceOpenaiFast') }}
          </label>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{ t('keys.forceOpenaiFastHint') }}
          </p>
        </div>
        <button
          type="button"
          role="switch"
          :disabled="disabled"
          :aria-checked="forceOpenaiFast ? 'true' : 'false'"
          data-test="key-force-openai-fast"
          :class="[
            'relative inline-flex h-5 w-9 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none disabled:cursor-not-allowed disabled:opacity-50',
            forceOpenaiFast ? 'bg-primary-600' : 'bg-gray-200 dark:bg-dark-600'
          ]"
          @click="emit('update:forceOpenaiFast', !forceOpenaiFast)"
        >
          <span
            :class="[
              'pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out',
              forceOpenaiFast ? 'translate-x-4' : 'translate-x-0'
            ]"
          />
        </button>
      </div>

      <div class="flex items-start justify-between gap-3 border-t border-gray-100 pt-3 dark:border-dark-600">
        <div class="min-w-0">
          <label class="text-sm font-medium text-gray-700 dark:text-gray-200">
            {{ t('keys.forceOpenaiUltrafast') }}
          </label>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{ t('keys.forceOpenaiUltrafastHint') }}
          </p>
        </div>
        <button
          type="button"
          role="switch"
          :disabled="disabled"
          :aria-checked="forceOpenaiUltrafast ? 'true' : 'false'"
          data-test="key-force-openai-ultrafast"
          :class="[
            'relative inline-flex h-5 w-9 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none disabled:cursor-not-allowed disabled:opacity-50',
            forceOpenaiUltrafast ? 'bg-amber-500' : 'bg-gray-200 dark:bg-dark-600'
          ]"
          @click="emit('update:forceOpenaiUltrafast', !forceOpenaiUltrafast)"
        >
          <span
            :class="[
              'pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out',
              forceOpenaiUltrafast ? 'translate-x-4' : 'translate-x-0'
            ]"
          />
        </button>
      </div>
    </div>

    <!-- Group-Based Model Filter Section -->
    <div
      class="space-y-3 rounded-xl border border-gray-200 p-4 dark:border-dark-600"
      data-test="key-model-filter-section"
    >
      <div class="flex flex-wrap items-center justify-between gap-2">
        <p class="text-sm font-medium text-gray-900 dark:text-white">
          {{ t('keys.modelFilterTitle') }}
        </p>
        <div class="flex items-center gap-2">
          <span
            v-if="deniedModels.length > 0"
            class="rounded-full bg-red-50 px-2 py-0.5 text-xs font-medium text-red-700 dark:bg-red-900/30 dark:text-red-300"
            data-test="key-model-denied-count"
          >
            {{ t('keys.modelFilterDeniedCount', { count: deniedModels.length }) }}
          </span>
          <button
            v-if="deniedModels.length > 0"
            type="button"
            :disabled="disabled"
            data-test="key-model-clear-denied"
            class="text-xs font-medium text-primary-600 hover:text-primary-700 disabled:opacity-50 dark:text-primary-400 dark:hover:text-primary-300"
            @click="clearDeniedModels"
          >
            {{ t('keys.modelFilterAllowAllBtn') }}
          </button>
        </div>
      </div>

      <p class="text-xs text-gray-500 dark:text-gray-400">
        {{ t('keys.modelFilterHint') }}
      </p>

      <div v-if="normalizedGroupIds.length === 0" class="rounded-lg bg-gray-50 px-3 py-2 text-xs text-gray-500 dark:bg-dark-700 dark:text-gray-400">
        {{ t('keys.modelFilterSelectGroupFirst') }}
      </div>

      <template v-else>
        <div class="space-y-2">
          <div class="flex flex-wrap items-center gap-2">
            <input
              v-model="searchKeyword"
              type="text"
              :disabled="disabled"
              autocomplete="off"
              class="input flex-1 text-sm"
              :placeholder="t('keys.modelFilterSearchPlaceholder')"
              data-test="key-model-filter-search"
              @keydown.enter.prevent="addWildcardFromKeyword"
            />
            <button
              v-if="wildcardCandidate"
              type="button"
              :disabled="disabled || hasExactRule(wildcardPattern)"
              data-test="key-model-wildcard-deny"
              class="btn btn-secondary text-xs"
              @click="addWildcardFromKeyword"
            >
              {{ t('keys.modelFilterWildcardBtn', { keyword: wildcardCandidate }) }}
            </button>
            <button
              v-if="wildcardCandidate && unblockedFilteredModels.length > 0"
              type="button"
              :disabled="disabled"
              data-test="key-model-block-matched"
              class="btn btn-secondary text-xs"
              @click="blockFilteredModels"
            >
              {{ t('keys.modelFilterBlockMatchedBtn', { count: unblockedFilteredModels.length }) }}
            </button>
          </div>

          <div v-if="loadingModels" class="py-2 text-xs text-gray-500 dark:text-gray-400">
            {{ t('keys.modelFilterLoading') }}
          </div>

          <template v-else-if="groupModels.length > 0">
            <p class="text-xs text-gray-500 dark:text-gray-400">
              {{ t('keys.modelFilterGroupCount', { total: groupModels.length, allowed: allowedGroupModelCount }) }}
            </p>
            <div
              v-if="filteredGroupModels.length > 0"
              class="flex max-h-40 flex-wrap gap-1.5 overflow-y-auto rounded-lg bg-gray-50 p-2.5 dark:bg-dark-700/70"
              data-test="key-group-model-chips"
            >
              <button
                v-for="model in filteredGroupModels"
                :key="model"
                type="button"
                :disabled="disabled"
                :data-test="`key-group-model-chip-${model}`"
                :class="[
                  'inline-flex items-center gap-1 rounded-md border px-2 py-1 font-mono text-xs transition-colors disabled:cursor-not-allowed disabled:opacity-50',
                  isModelDenied(model)
                    ? 'border-red-200 bg-red-50 text-red-700 line-through hover:bg-red-100 dark:border-red-800/60 dark:bg-red-900/25 dark:text-red-300'
                    : 'border-emerald-200 bg-white text-gray-800 hover:border-red-300 hover:bg-red-50/50 dark:border-dark-500 dark:bg-dark-800 dark:text-gray-200'
                ]"
                @click="toggleGroupModel(model)"
              >
                <span aria-hidden="true">{{ isModelDenied(model) ? '✕' : '✓' }}</span>
                <span>{{ model }}</span>
              </button>
            </div>
            <p v-else class="text-xs text-gray-500 dark:text-gray-400">
              {{ t('keys.modelFilterNoMatch') }}
            </p>
          </template>
        </div>
      </template>

      <div>
        <ModelTagInput
          :model-value="deniedModels"
          :candidates="groupModels"
          :placeholder="t('keys.modelFilterCustomPlaceholder')"
          @update:model-value="updateDeniedModels"
        />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { supportsGroupOpenAIFast } from '@/views/admin/groupsOpenAIFast'
import ModelTagInput from '@/components/admin/group/ModelTagInput.vue'

const props = withDefaults(
  defineProps<{
    groupIds: number[]
    platforms?: string[]
    forceOpenaiFast: boolean
    forceOpenaiUltrafast: boolean
    deniedModels: string[]
    disabled?: boolean
  }>(),
  {
    platforms: () => [],
    disabled: false
  }
)

const emit = defineEmits<{
  'update:forceOpenaiFast': [value: boolean]
  'update:forceOpenaiUltrafast': [value: boolean]
  'update:deniedModels': [value: string[]]
}>()

const { t } = useI18n()

const groupModels = ref<string[]>([])
const loadingModels = ref(false)
const searchKeyword = ref('')
let fetchGeneration = 0

onUnmounted(() => {
  fetchGeneration++
})

const showFastControls = computed(() => {
  if (props.forceOpenaiFast || props.forceOpenaiUltrafast) return true
  return props.platforms.some((platform) => supportsGroupOpenAIFast(platform))
})

const normalizedGroupIds = computed(() => [
  ...new Set(props.groupIds.filter((id) => Number.isInteger(id) && id > 0))
])

watch(
  () => normalizedGroupIds.value.join(','),
  async (joined) => {
    const currentGen = ++fetchGeneration
    if (!joined) {
      groupModels.value = []
      loadingModels.value = false
      return
    }
    loadingModels.value = true
    try {
      const keysApiModule = await import('@/api/keys')
      if (typeof keysApiModule.getGroupModels !== 'function') {
        groupModels.value = []
        return
      }
      const res = await keysApiModule.getGroupModels(normalizedGroupIds.value)
      if (currentGen !== fetchGeneration) return
      groupModels.value = Array.isArray(res?.models) ? res.models : []
    } catch {
      if (currentGen !== fetchGeneration) return
      groupModels.value = []
    } finally {
      if (currentGen === fetchGeneration) loadingModels.value = false
    }
  },
  { immediate: true }
)

function patternMatchesModel(pattern: string, model: string): boolean {
  const p = pattern.trim().toLowerCase()
  const m = model.trim().toLowerCase()
  if (!p || !m) return false
  const parts = p.split('*')
  if (parts.length === 1) return p === m
  if (!m.startsWith(parts[0])) return false
  let rest = m.slice(parts[0].length)
  for (let i = 1; i < parts.length - 1; i++) {
    const idx = rest.indexOf(parts[i])
    if (idx < 0) return false
    rest = rest.slice(idx + parts[i].length)
  }
  return rest.endsWith(parts[parts.length - 1])
}

function isModelDenied(model: string): boolean {
  return props.deniedModels.some((rule) => patternMatchesModel(rule, model))
}

function hasExactRule(rule: string): boolean {
  const lower = rule.trim().toLowerCase()
  return props.deniedModels.some((existing) => existing.trim().toLowerCase() === lower)
}

const allowedGroupModelCount = computed(
  () => groupModels.value.filter((model) => !isModelDenied(model)).length
)

const filteredGroupModels = computed(() => {
  const kw = searchKeyword.value.trim().toLowerCase().replace(/\*/g, '')
  if (!kw) return groupModels.value
  return groupModels.value.filter((model) => model.toLowerCase().includes(kw))
})

const unblockedFilteredModels = computed(() =>
  filteredGroupModels.value.filter((model) => !isModelDenied(model))
)

const wildcardCandidate = computed(() => {
  const clean = searchKeyword.value.trim().replace(/^\*+|\*+$/g, '').replace(/\s+/g, '')
  return clean
})

const wildcardPattern = computed(() =>
  wildcardCandidate.value ? `*${wildcardCandidate.value}*` : ''
)

function updateDeniedModels(next: string[]) {
  const seen = new Set<string>()
  const normalized: string[] = []
  for (const item of next) {
    const trimmed = item.trim()
    if (!trimmed || /\s/.test(trimmed)) continue
    const key = trimmed.toLowerCase()
    if (seen.has(key)) continue
    seen.add(key)
    normalized.push(trimmed)
  }
  emit('update:deniedModels', normalized)
}

function toggleGroupModel(model: string) {
  const lower = model.toLowerCase()
  if (hasExactRule(model)) {
    updateDeniedModels(props.deniedModels.filter((rule) => rule.trim().toLowerCase() !== lower))
    return
  }
  if (isModelDenied(model)) {
    // Blocked by a wildcard rule: remove matching wildcard rules and keep other matched group models if needed,
    // or simply remove the matching wildcard rules so clicking a blocked chip unblocks it immediately.
    updateDeniedModels(props.deniedModels.filter((rule) => !patternMatchesModel(rule, model)))
    return
  }
  updateDeniedModels([...props.deniedModels, model])
}

function addWildcardFromKeyword() {
  if (!wildcardPattern.value) return
  if (!hasExactRule(wildcardPattern.value)) {
    updateDeniedModels([...props.deniedModels, wildcardPattern.value])
  }
  searchKeyword.value = ''
}

function blockFilteredModels() {
  if (unblockedFilteredModels.value.length === 0) return
  updateDeniedModels([...props.deniedModels, ...unblockedFilteredModels.value])
}

function clearDeniedModels() {
  emit('update:deniedModels', [])
}
</script>
