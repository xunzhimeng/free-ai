<template>
  <div class="relative" ref="containerRef">
    <button
      ref="triggerRef"
      type="button"
      @click="toggle"
      :class="['date-picker-trigger', isOpen && 'date-picker-trigger-open']"
    >
      <span class="date-picker-icon">
        <Icon name="calendar" size="sm" />
      </span>
      <span class="date-picker-value">
        {{ displayValue }}
      </span>
      <span class="date-picker-chevron">
        <Icon
          name="chevronDown"
          size="sm"
          :class="['transition-transform duration-200', isOpen && 'rotate-180']"
        />
      </span>
    </button>

    <Teleport to="body">
      <Transition name="date-picker-dropdown">
        <div
          v-if="isOpen"
          ref="dropdownRef"
          class="date-picker-dropdown date-picker-dropdown-portal"
          :style="dropdownStyle"
        >
          <!-- Quick presets -->
          <div class="date-picker-presets">
            <button
              v-for="preset in visiblePresets"
              :key="preset.value"
              type="button"
              @click="selectPreset(preset)"
              :class="['date-picker-preset', isPresetActive(preset) && 'date-picker-preset-active']"
            >
              {{ t(preset.labelKey) }}
            </button>
          </div>

          <div class="date-picker-divider"></div>

          <!-- Custom date range inputs -->
          <div class="date-picker-custom">
            <div class="date-picker-field">
              <label class="date-picker-label">{{ t('dates.startDate') }}</label>
              <input
                type="date"
                v-model="startDateInput"
                :max="endDateInput || tomorrow()"
                class="date-picker-input"
                @change="onDateChange"
              />
            </div>
            <div class="date-picker-separator">
              <Icon name="arrowRight" size="sm" class="text-[color:var(--v6-ink-3,#475569)]" />
            </div>
            <div class="date-picker-field">
              <label class="date-picker-label">{{ t('dates.endDate') }}</label>
              <input
                type="date"
                v-model="endDateInput"
                :min="startDateInput"
                :max="tomorrow()"
                class="date-picker-input"
                @change="onDateChange"
              />
            </div>
          </div>

          <!-- Apply button -->
          <div class="date-picker-actions">
            <button type="button" @click="apply" class="date-picker-apply">
              {{ t('dates.apply') }}
            </button>
          </div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, nextTick, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

interface DatePreset {
  labelKey: string
  value: string
  getRange: () => { start: string; end: string }
}

interface Props {
  startDate: string
  endDate: string
  // Opt in where the consumer accepts RFC3339 instants as well as calendar dates.
  rolling24Hours?: boolean
  // Calendar-only consumers can omit the rolling-window shortcut.
  showLast24Hours?: boolean
}

interface Emits {
  (e: 'update:startDate', value: string): void
  (e: 'update:endDate', value: string): void
  (e: 'change', range: { startDate: string; endDate: string; preset: string | null }): void
}

const props = withDefaults(defineProps<Props>(), {
  showLast24Hours: true
})
const emit = defineEmits<Emits>()

const { t, locale } = useI18n()

const isOpen = ref(false)
const containerRef = ref<HTMLElement | null>(null)
const triggerRef = ref<HTMLButtonElement | null>(null)
const dropdownRef = ref<HTMLElement | null>(null)
const dropdownStyle = ref<Record<string, string>>({})
const DROPDOWN_VIEWPORT_PADDING = 8
const DROPDOWN_MIN_WIDTH = 320
const DROPDOWN_OFFSET = 8
const DROPDOWN_ESTIMATED_HEIGHT = 280
const localStartDate = ref(props.startDate)
const localEndDate = ref(props.endDate)
const activePreset = ref<string | null>('last24Hours')

const today = () => formatDateToString(new Date())

// Tomorrow's date - used for max date to handle timezone differences
// When user is in a timezone behind the server, "today" on server might be "tomorrow" locally
const tomorrow = () => {
  const d = new Date()
  d.setDate(d.getDate() + 1)
  return formatDateToString(d)
}

// Helper function to format date to YYYY-MM-DD using local timezone
const formatDateToString = (date: Date): string => {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

const calendarDate = (value: string) => value.includes('T') ? formatDateToString(new Date(value)) : value
const startDateInput = computed({
  get: () => calendarDate(localStartDate.value),
  set: (value: string) => { localStartDate.value = value }
})
const endDateInput = computed({
  get: () => calendarDate(localEndDate.value),
  set: (value: string) => { localEndDate.value = value }
})

const presets: DatePreset[] = [
  {
    labelKey: 'dates.today',
    value: 'today',
    getRange: () => {
      const t = today()
      return { start: t, end: t }
    }
  },
  {
    labelKey: 'dates.yesterday',
    value: 'yesterday',
    getRange: () => {
      const d = new Date()
      d.setDate(d.getDate() - 1)
      const yesterday = formatDateToString(d)
      return { start: yesterday, end: yesterday }
    }
  },
  {
    labelKey: 'dates.last24Hours',
    value: 'last24Hours',
    getRange: () => {
      const end = new Date()
      const start = new Date(end.getTime() - 24 * 60 * 60 * 1000)
      return {
        start: props.rolling24Hours ? start.toISOString() : formatDateToString(start),
        end: props.rolling24Hours ? end.toISOString() : formatDateToString(end)
      }
    }
  },
  {
    labelKey: 'dates.last7Days',
    value: '7days',
    getRange: () => {
      const end = today()
      const d = new Date()
      d.setDate(d.getDate() - 6)
      const start = formatDateToString(d)
      return { start, end }
    }
  },
  {
    labelKey: 'dates.last14Days',
    value: '14days',
    getRange: () => {
      const end = today()
      const d = new Date()
      d.setDate(d.getDate() - 13)
      const start = formatDateToString(d)
      return { start, end }
    }
  },
  {
    labelKey: 'dates.last30Days',
    value: '30days',
    getRange: () => {
      const end = today()
      const d = new Date()
      d.setDate(d.getDate() - 29)
      const start = formatDateToString(d)
      return { start, end }
    }
  },
  {
    labelKey: 'dates.thisMonth',
    value: 'thisMonth',
    getRange: () => {
      const now = new Date()
      const start = formatDateToString(new Date(now.getFullYear(), now.getMonth(), 1))
      return { start, end: today() }
    }
  },
  {
    labelKey: 'dates.lastMonth',
    value: 'lastMonth',
    getRange: () => {
      const now = new Date()
      const start = formatDateToString(new Date(now.getFullYear(), now.getMonth() - 1, 1))
      const end = formatDateToString(new Date(now.getFullYear(), now.getMonth(), 0))
      return { start, end }
    }
  }
]

const visiblePresets = computed(() => props.showLast24Hours
  ? presets
  : presets.filter(preset => preset.value !== 'last24Hours'))

const displayValue = computed(() => {
  if (activePreset.value) {
    const preset = visiblePresets.value.find((p) => p.value === activePreset.value)
    if (preset) return t(preset.labelKey)
  }

  if (localStartDate.value && localEndDate.value) {
    if (localStartDate.value === localEndDate.value) {
      return formatDate(localStartDate.value)
    }
    return `${formatDate(localStartDate.value)} - ${formatDate(localEndDate.value)}`
  }

  return t('dates.selectDateRange')
})

const formatDate = (dateStr: string): string => {
  const date = new Date(dateStr.includes('T') ? dateStr : dateStr + 'T00:00:00')
  const dateLocale = locale.value === 'zh' ? 'zh-CN' : 'en-US'
  return date.toLocaleDateString(dateLocale, { month: 'short', day: 'numeric' })
}

const isPresetActive = (preset: DatePreset): boolean => {
  return activePreset.value === preset.value
}

const selectPreset = (preset: DatePreset) => {
  const range = preset.getRange()
  localStartDate.value = range.start
  localEndDate.value = range.end
  activePreset.value = preset.value
}

const detectPreset = () => {
  // Recognize an applied snapshot without requiring it to equal the current clock.
  // Date-only pairs must never be mistaken for a rolling window.
  if (props.showLast24Hours && props.rolling24Hours && localStartDate.value.includes('T') && localEndDate.value.includes('T') &&
      Date.parse(localEndDate.value) - Date.parse(localStartDate.value) === 86_400_000) {
    activePreset.value = 'last24Hours'
    return
  }
  // Check if current dates match any preset
  activePreset.value = null
  for (const preset of visiblePresets.value) {
    if (props.rolling24Hours && preset.value === 'last24Hours') continue
    const range = preset.getRange()
    if (range.start === localStartDate.value && range.end === localEndDate.value) {
      activePreset.value = preset.value
      break
    }
  }
}

const onDateChange = () => {
  // Editing either date switches the entire range back to calendar-day semantics.
  localStartDate.value = calendarDate(localStartDate.value)
  localEndDate.value = calendarDate(localEndDate.value)
  detectPreset()
}

const updateDropdownPosition = () => {
  if (!triggerRef.value || typeof window === 'undefined') return
  const rect = triggerRef.value.getBoundingClientRect()
  const viewportWidth = window.innerWidth
  const viewportHeight = window.innerHeight
  const width = Math.min(
    Math.max(DROPDOWN_MIN_WIDTH, dropdownRef.value?.offsetWidth || DROPDOWN_MIN_WIDTH),
    Math.max(0, viewportWidth - DROPDOWN_VIEWPORT_PADDING * 2)
  )
  const maxLeft = Math.max(DROPDOWN_VIEWPORT_PADDING, viewportWidth - width - DROPDOWN_VIEWPORT_PADDING)
  const left = Math.min(Math.max(DROPDOWN_VIEWPORT_PADDING, rect.left), maxLeft)
  const measuredHeight = dropdownRef.value?.offsetHeight || DROPDOWN_ESTIMATED_HEIGHT
  const spaceBelow = viewportHeight - rect.bottom - DROPDOWN_VIEWPORT_PADDING
  const spaceAbove = rect.top - DROPDOWN_VIEWPORT_PADDING
  const openAbove = spaceBelow < measuredHeight && spaceAbove > spaceBelow
  const style: Record<string, string> = {
    position: 'fixed',
    left: `${left}px`,
    maxWidth: `${Math.max(0, viewportWidth - DROPDOWN_VIEWPORT_PADDING * 2)}px`,
    zIndex: '9999'
  }
  if (openAbove) {
    style.bottom = `${viewportHeight - rect.top + DROPDOWN_OFFSET}px`
  } else {
    style.top = `${rect.bottom + DROPDOWN_OFFSET}px`
  }
  dropdownStyle.value = style
}

const detachPositionListeners = () => {
  if (typeof window === 'undefined') return
  window.removeEventListener('scroll', updateDropdownPosition, { capture: true })
  window.removeEventListener('resize', updateDropdownPosition)
}

const attachPositionListeners = () => {
  if (typeof window === 'undefined') return
  window.addEventListener('scroll', updateDropdownPosition, { capture: true, passive: true })
  window.addEventListener('resize', updateDropdownPosition, { passive: true })
}

const toggle = () => {
  isOpen.value = !isOpen.value
}

const apply = () => {
  if (props.showLast24Hours && props.rolling24Hours && activePreset.value === 'last24Hours') {
    selectPreset(presets.find(preset => preset.value === 'last24Hours')!)
  }
  emit('update:startDate', localStartDate.value)
  emit('update:endDate', localEndDate.value)
  emit('change', {
    startDate: localStartDate.value,
    endDate: localEndDate.value,
    preset: activePreset.value
  })
  isOpen.value = false
}

const handleClickOutside = (event: MouseEvent) => {
  const target = event.target as Node | null
  if (!target) return
  const insideTrigger = containerRef.value?.contains(target) ?? false
  const insideDropdown = dropdownRef.value?.contains(target) ?? false
  if (!insideTrigger && !insideDropdown) {
    isOpen.value = false
  }
}

const handleEscape = (event: KeyboardEvent) => {
  if (event.key === 'Escape' && isOpen.value) {
    isOpen.value = false
  }
}

// Restore the applied range after dismissal, including parent updates from Apply.
watch(isOpen, (open) => {
  if (open) {
    updateDropdownPosition()
    attachPositionListeners()
    void nextTick(() => updateDropdownPosition())
    return
  }
  detachPositionListeners()
  localStartDate.value = props.startDate
  localEndDate.value = props.endDate
  detectAppliedRange()
}, { flush: 'post' })

// Sync local state with props
const detectAppliedRange = () => {
  localStartDate.value = props.startDate
  localEndDate.value = props.endDate
  detectPreset()
}
watch(() => [props.startDate, props.endDate], detectAppliedRange)
watch(() => [props.showLast24Hours, props.rolling24Hours], detectPreset)

detectPreset()

onMounted(() => {
  document.addEventListener('click', handleClickOutside)
  document.addEventListener('keydown', handleEscape)
})

onUnmounted(() => {
  detachPositionListeners()
  document.removeEventListener('click', handleClickOutside)
  document.removeEventListener('keydown', handleEscape)
})
</script>

<style scoped>
.date-picker-trigger {
  @apply flex items-center gap-2;
  @apply rounded-xl px-3 py-2.5 text-sm;
  background: var(--v6-ctrl-bg, rgba(255, 255, 255, 0.88));
  border: 1px solid var(--v6-ctrl-border, rgba(15, 23, 42, 0.22));
  color: var(--v6-ink, #0B1220);
  box-shadow: inset 0 1px 2px rgba(15, 23, 42, 0.05), 0 1px 0 rgba(255, 255, 255, 0.72);
  transition: border-color 0.16s ease, box-shadow 0.16s ease, background-color 0.16s ease;
  @apply focus:outline-none;
  @apply cursor-pointer;
}

.date-picker-trigger:hover {
  background: var(--v6-ctrl-hover, #FFFFFF);
  border-color: rgb(var(--c-primary-500, 59 130 246) / 0.55);
}

.date-picker-trigger:focus,
.date-picker-trigger-open {
  background: var(--v6-ctrl-hover, #FFFFFF);
  border-color: rgb(var(--c-primary-600, 37 99 235));
  box-shadow: 0 0 0 3px rgb(var(--c-primary-500, 59 130 246) / 0.18);
}

.date-picker-icon,
.date-picker-chevron {
  display: inline-flex;
  align-items: center;
  color: var(--v6-ink-3, #475569);
}

.date-picker-value {
  @apply font-medium;
}
</style>

<style>
.date-picker-dropdown-portal {
  min-width: 320px;
  border-radius: 16px;
  overflow: hidden;
  background: #FAFBFD;
  border: 1px solid rgba(15, 23, 42, 0.16);
  color: var(--v6-ink, #0B1220);
  box-shadow: 0 18px 44px -12px rgba(32, 28, 76, 0.22), 0 4px 12px -4px rgba(15, 23, 42, 0.06);
  pointer-events: auto;
}

.dark .date-picker-dropdown-portal {
  background: #0F1626;
  border-color: rgba(255, 255, 255, 0.22);
  color: #F8FAFC;
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.14), 0 22px 52px -12px rgba(0, 0, 0, 0.72);
}

.date-picker-dropdown-portal .date-picker-presets {
  @apply grid grid-cols-2 gap-1 p-2;
}

.date-picker-dropdown-portal .date-picker-preset {
  @apply rounded-lg px-3 py-1.5 text-xs font-medium transition-colors duration-150;
  color: var(--v6-ink-2, #263247);
  cursor: pointer;
}

.date-picker-dropdown-portal .date-picker-preset:hover {
  background: rgba(15, 23, 42, 0.06);
  color: var(--v6-ink, #0B1220);
}

.dark .date-picker-dropdown-portal .date-picker-preset:hover {
  background: rgba(255, 255, 255, 0.10);
  color: #FFFFFF;
}

.date-picker-dropdown-portal .date-picker-preset-active {
  background: var(--v6-brand-soft, rgba(67, 56, 202, 0.11));
  color: var(--v6-brand, #3730A3);
  font-weight: 600;
}

.dark .date-picker-dropdown-portal .date-picker-preset-active {
  background: rgba(var(--v6-m1, 99, 102, 241), 0.26);
  box-shadow: inset 0 0 0 1px rgba(var(--v6-m3, 56, 189, 248), 0.28);
  color: #FFFFFF;
}

.date-picker-dropdown-portal .date-picker-divider {
  border-top: 1px solid var(--v6-line, rgba(15, 23, 42, 0.17));
}

.date-picker-dropdown-portal .date-picker-custom {
  @apply flex items-end gap-2 p-3;
}

.date-picker-dropdown-portal .date-picker-field {
  @apply flex-1 min-w-0;
}

.date-picker-dropdown-portal .date-picker-label {
  @apply mb-1 block text-xs font-medium;
  color: var(--v6-ink-3, #475569);
}

.date-picker-dropdown-portal .date-picker-input {
  @apply w-full rounded-lg px-2 py-1.5 text-sm focus:outline-none;
  background: var(--v6-ctrl-bg, rgba(255, 255, 255, 0.88));
  border: 1px solid var(--v6-ctrl-border, rgba(15, 23, 42, 0.22));
  color: var(--v6-ink, #0B1220);
}

.dark .date-picker-dropdown-portal .date-picker-input {
  color-scheme: dark;
  background: rgba(8, 13, 24, 0.86);
  border-color: rgba(255, 255, 255, 0.20);
  color: #F8FAFC;
}

.date-picker-dropdown-portal .date-picker-input:focus {
  border-color: rgba(var(--v6-m1, 99, 102, 241), 0.55);
  box-shadow: 0 0 0 3px rgba(var(--v6-m1, 99, 102, 241), 0.14);
}

.date-picker-dropdown-portal .date-picker-separator {
  @apply flex items-center justify-center pb-1;
}

.date-picker-dropdown-portal .date-picker-actions {
  @apply flex justify-end p-2 pt-0;
}

.date-picker-dropdown-portal .date-picker-apply {
  @apply rounded-xl px-4 py-1.5 text-sm font-semibold transition-all duration-150;
  background: var(--v6-cta-bg, linear-gradient(180deg, #252A3A 0%, #10131C 100%));
  color: var(--v6-cta-fg, #FFFFFF);
  box-shadow: var(--v6-cta-shadow, 0 8px 18px -6px rgba(15, 23, 42, 0.35));
  cursor: pointer;
}

.date-picker-dropdown-portal .date-picker-apply:hover {
  filter: brightness(1.07);
}

/* Dropdown animation */
.date-picker-dropdown-enter-active,
.date-picker-dropdown-leave-active {
  transition: opacity 0.16s ease, transform 0.16s ease;
}

.date-picker-dropdown-enter-from,
.date-picker-dropdown-leave-to {
  opacity: 0;
  transform: translateY(-6px);
}
</style>
