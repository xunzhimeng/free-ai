<template>
  <div ref="root" class="relative" @keydown.esc="closeAndFocus">
    <button
      ref="trigger"
      type="button"
      class="inline-flex h-9 w-9 items-center justify-center rounded-xl text-slate-700 transition-all hover:bg-gray-900/[0.05] hover:text-slate-900 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/60 dark:text-slate-200 dark:hover:bg-white/[0.08] dark:hover:text-white"
      :aria-label="label"
      :title="label"
      :aria-expanded="open"
      aria-controls="customer-theme-picker"
      @click="toggle"
    >
      <Icon name="sparkles" size="sm" />
    </button>
    <transition name="theme-popover">
      <div
        v-if="open"
        id="customer-theme-picker"
        class="glass-popover fixed right-2 top-16 z-50 mt-2 w-80 max-w-[calc(100vw-1rem)] rounded-2xl p-4 sm:absolute sm:right-0 sm:top-full"
      >
        <div class="mb-3 flex items-center justify-between gap-2">
          <div class="flex items-center gap-2">
            <span class="flex h-7 w-7 items-center justify-center rounded-lg bg-primary-500/[0.12] text-primary-700 dark:bg-primary-400/15 dark:text-primary-300">
              <Icon name="sparkles" size="xs" />
            </span>
            <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ label }}</h3>
          </div>
          <button
            type="button"
            class="inline-flex items-center gap-1 rounded-lg px-2 py-1 text-xs font-medium text-gray-500 transition-colors hover:bg-gray-900/[0.05] hover:text-gray-900 dark:text-dark-300 dark:hover:bg-white/[0.08] dark:hover:text-white"
            data-testid="theme-reset-btn"
            @click="resetPersonalPreferences"
          >
            <Icon name="refresh" size="xs" />
            {{ zh ? '重置' : 'Reset' }}
          </button>
        </div>

        <fieldset>
          <legend class="mb-2 text-xs font-medium text-gray-500 dark:text-dark-400">{{ zh ? '主题色' : 'Accent color' }}</legend>
          <label
            class="mb-2 flex cursor-pointer items-center justify-between rounded-xl border px-3 py-2 text-xs font-medium transition-all focus-within:ring-2 focus-within:ring-primary-500/60"
            :class="preset === null
              ? 'border-primary-500/50 bg-primary-500/10 text-primary-700 dark:border-primary-400/50 dark:bg-primary-400/15 dark:text-primary-300'
              : 'border-slate-300/90 bg-slate-50/80 text-slate-700 hover:border-slate-400 hover:bg-white dark:border-white/10 dark:bg-white/[0.03] dark:text-gray-200'"
          >
            <input type="radio" name="customer-preset" class="sr-only" :checked="preset === null" @change="setPreset(null)">
            <span>{{ zh ? '跟随站点主题' : 'Site default' }}</span>
            <Icon v-if="preset === null" name="check" size="xs" />
          </label>
          <div class="grid grid-cols-2 gap-1.5">
            <label
              v-for="item in THEME_PRESETS"
              :key="item.id"
              class="flex min-h-9 cursor-pointer items-center gap-2 rounded-xl border px-2.5 py-1.5 text-xs font-medium transition-all focus-within:ring-2 focus-within:ring-primary-500/60"
              :class="preset === item.id
                ? 'bg-primary-500/10 text-gray-900 shadow-sm dark:bg-primary-400/[0.12] dark:text-white'
                : 'border-slate-300/90 bg-slate-50/80 text-slate-700 hover:border-slate-400 hover:bg-white dark:border-white/10 dark:bg-white/[0.03] dark:text-gray-200 dark:hover:bg-white/[0.07]'"
              :style="{ borderColor: preset === item.id ? swatch(item) : undefined }"
            >
              <input type="radio" name="customer-preset" class="sr-only" :value="item.id" :checked="preset === item.id" @change="setPreset(item.id)">
              <span class="h-3.5 w-3.5 shrink-0 rounded-full ring-2 ring-white/80 dark:ring-dark-900/80" :style="{ background: swatch(item) }" aria-hidden="true" />
              <span class="truncate">{{ zh ? item.zh : item.en }}</span>
              <Icon v-if="preset === item.id" name="check" size="xs" class="ml-auto shrink-0 text-primary-600 dark:text-primary-400" />
            </label>
          </div>
        </fieldset>

        <div class="mt-3.5 border-t border-[color:var(--v6-line)] pt-3">
          <fieldset>
            <legend class="mb-2 text-xs font-medium text-[color:var(--v6-ink-3)]">{{ zh ? '光晕氛围' : 'Silk mood' }}</legend>
            <div class="grid grid-cols-3 gap-1 rounded-xl border border-[color:var(--v6-chip-border)] bg-[var(--v6-chip-bg)] p-1">
              <label
                v-for="item in THEME_MOODS"
                :key="item.id"
                class="flex cursor-pointer items-center justify-center gap-1.5 rounded-lg px-2 py-1.5 text-[11px] font-medium transition-all focus-within:ring-2 focus-within:ring-primary-500/60"
                :class="mood === item.id
                  ? 'v6-nav-active-pill'
                  : 'text-[color:var(--v6-ink-2)] hover:bg-white/60 hover:text-[color:var(--v6-ink)] dark:hover:bg-white/10'"
              >
                <input type="radio" name="customer-mood" class="sr-only" :value="item.id" :checked="mood === item.id" @change="setMood(item.id)">
                <span class="h-2.5 w-2.5 shrink-0 rounded-full" :style="{ background: moodSwatch(item.id) }" aria-hidden="true" />
                {{ zh ? item.zh : item.en }}
              </label>
            </div>
          </fieldset>
        </div>

        <div class="mt-3.5 border-t border-[color:var(--v6-line)] pt-3">
          <fieldset>
            <legend class="mb-2 text-xs font-medium text-[color:var(--v6-ink-3)]">{{ zh ? '明暗模式' : 'Color mode' }}</legend>
            <div class="grid grid-cols-4 gap-1 rounded-xl border border-[color:var(--v6-chip-border)] bg-[var(--v6-chip-bg)] p-1">
              <label
                class="flex cursor-pointer items-center justify-center rounded-lg px-1.5 py-1.5 text-center text-[11px] font-medium transition-all focus-within:ring-2 focus-within:ring-primary-500/60"
                :class="override === null
                  ? 'v6-nav-active-pill'
                  : 'text-[color:var(--v6-ink-2)] hover:bg-white/60 hover:text-[color:var(--v6-ink)] dark:hover:bg-white/10'"
              >
                <input type="radio" name="customer-mode" class="sr-only" :checked="override === null" @change="setPreference(null)">
                {{ zh ? '默认' : 'Site' }}
              </label>
              <label
                v-for="mode in modes"
                :key="mode.id"
                class="flex cursor-pointer items-center justify-center rounded-lg px-1.5 py-1.5 text-center text-[11px] font-medium transition-all focus-within:ring-2 focus-within:ring-primary-500/60"
                :class="override === mode.id
                  ? 'v6-nav-active-pill'
                  : 'text-[color:var(--v6-ink-2)] hover:bg-white/60 hover:text-[color:var(--v6-ink)] dark:hover:bg-white/10'"
              >
                <input type="radio" name="customer-mode" class="sr-only" :checked="override === mode.id" @change="setPreference(mode.id)">
                {{ zh ? mode.zh : mode.en }}
              </label>
            </div>
          </fieldset>
        </div>

        <div class="mt-3.5 border-t border-[color:var(--v6-line)] pt-3">
          <fieldset>
            <legend class="mb-2 text-xs font-medium text-[color:var(--v6-ink-3)]">{{ zh ? '玻璃质感' : 'Glass surface' }}</legend>
            <div class="grid grid-cols-3 gap-1 rounded-xl border border-[color:var(--v6-chip-border)] bg-[var(--v6-chip-bg)] p-1">
              <label
                v-for="option in glassOptions"
                :key="option.id"
                class="flex cursor-pointer items-center justify-center rounded-lg px-2 py-1.5 text-[11px] font-medium transition-all focus-within:ring-2 focus-within:ring-primary-500/60"
                :class="glassIntensity === option.id
                  ? 'v6-nav-active-pill'
                  : 'text-[color:var(--v6-ink-2)] hover:bg-white/60 hover:text-[color:var(--v6-ink)] dark:hover:bg-white/10'"
              >
                <input type="radio" name="customer-glass" class="sr-only" :value="option.id" :checked="glassIntensity === option.id" @change="setGlassIntensity(option.id)">
                {{ zh ? option.zh : option.en }}
              </label>
            </div>
          </fieldset>
        </div>

        <div class="mt-3.5 grid grid-cols-2 gap-3 border-t border-[color:var(--v6-line)] pt-3">
          <fieldset>
            <legend class="mb-2 text-xs font-medium text-[color:var(--v6-ink-3)]">{{ zh ? '信息密度' : 'Density' }}</legend>
            <div class="grid grid-cols-2 gap-1 rounded-xl border border-[color:var(--v6-chip-border)] bg-[var(--v6-chip-bg)] p-1">
              <label
                v-for="option in densityOptions"
                :key="option.id"
                class="flex cursor-pointer items-center justify-center rounded-lg px-1 py-1 text-[11px] font-medium transition-all focus-within:ring-2 focus-within:ring-primary-500/60"
                :class="density === option.id
                  ? 'v6-nav-active-pill'
                  : 'text-[color:var(--v6-ink-2)] hover:bg-white/60 hover:text-[color:var(--v6-ink)] dark:hover:bg-white/10'"
              >
                <input type="radio" name="customer-density" class="sr-only" :value="option.id" :checked="density === option.id" @change="setDensity(option.id)">
                {{ zh ? option.zh : option.en }}
              </label>
            </div>
          </fieldset>

          <fieldset>
            <legend class="mb-2 text-xs font-medium text-[color:var(--v6-ink-3)]">{{ zh ? '圆角' : 'Radius' }}</legend>
            <div class="grid grid-cols-3 gap-1 rounded-xl border border-[color:var(--v6-chip-border)] bg-[var(--v6-chip-bg)] p-1">
              <label
                v-for="option in radiusOptions"
                :key="option.id"
                class="flex cursor-pointer items-center justify-center rounded-lg px-1 py-1 text-[11px] font-medium transition-all focus-within:ring-2 focus-within:ring-primary-500/60"
                :class="radius === option.id
                  ? 'v6-nav-active-pill'
                  : 'text-[color:var(--v6-ink-2)] hover:bg-white/60 hover:text-[color:var(--v6-ink)] dark:hover:bg-white/10'"
              >
                <input type="radio" name="customer-radius" class="sr-only" :value="String(option.id)" :checked="radius === option.id" @change="setRadius(option.id)">
                {{ zh ? option.zh : option.en }}
              </label>
            </div>
          </fieldset>
        </div>

        <p class="mt-3 text-[11px] leading-relaxed text-gray-500 dark:text-dark-400">{{ zh ? '仅保存在当前浏览器，可随时恢复站点默认主题。' : 'Saved locally in this browser. Reset any time.' }}</p>
      </div>
    </transition>
  </div>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, nextTick, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { THEME_MOODS, THEME_PRESETS, useSiteColorMode, useSiteTheme, type ThemeMood } from '@/composables/useSiteTheme'
import { paletteHex } from '@/theme/palettes'
const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const label = computed(() => zh.value ? '外观与主题' : 'Appearance and themes')
const {
  preset, setPreset,
  mood, setMood,
  glassIntensity, setGlassIntensity,
  density, setDensity,
  radius, setRadius,
  resetPersonalPreferences
} = useSiteTheme()
const { override, setPreference } = useSiteColorMode()
const open = ref(false)
const root = ref<HTMLElement | null>(null)
const trigger = ref<HTMLButtonElement | null>(null)
const modes = [{ id: 'light', zh: '浅色', en: 'Light' }, { id: 'dark', zh: '深色', en: 'Dark' }, { id: 'system', zh: '系统', en: 'System' }] as const
const glassOptions = [{ id: 'off', zh: '关闭', en: 'Off' }, { id: 'subtle', zh: '轻柔', en: 'Subtle' }, { id: 'frosted', zh: '磨砂', en: 'Frosted' }] as const
const densityOptions = [{ id: 'comfortable', zh: '舒适', en: 'Comfy' }, { id: 'compact', zh: '紧凑', en: 'Dense' }] as const
const radiusOptions = [{ id: 0.25, zh: '方', en: 'S' }, { id: 0.375, zh: '中', en: 'M' }, { id: 0.5, zh: '圆', en: 'L' }] as const
const moodSwatch = (id: ThemeMood) => {
  if (id === 'solstice') return 'linear-gradient(135deg, #F97316, #EC4899)'
  if (id === 'glacier') return 'linear-gradient(135deg, #10B981, #38BDF8)'
  return 'linear-gradient(135deg, #6366F1, #F472B6)'
}
const swatch = (item: typeof THEME_PRESETS[number]) => paletteHex(item.primary === 'black' ? 'neutral' : item.primary, 600)
async function toggle() {
  open.value = !open.value
  if (open.value) { await nextTick(); root.value?.querySelector<HTMLInputElement>('input:checked')?.focus() }
}
function closeAndFocus() { open.value = false; trigger.value?.focus() }
function outside(event: PointerEvent) { if (!root.value?.contains(event.target as Node)) open.value = false }
onMounted(() => document.addEventListener('pointerdown', outside))
onBeforeUnmount(() => document.removeEventListener('pointerdown', outside))
</script>
<style scoped>
.theme-popover-enter-active,
.theme-popover-leave-active {
  transition: opacity 160ms ease, transform 160ms ease;
}
.theme-popover-enter-from,
.theme-popover-leave-to {
  opacity: 0;
  transform: scale(0.96) translateY(-4px);
}
</style>
