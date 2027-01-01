<template>
  <div class="relative h-72">
    <Bar :data="data" :options="options" :aria-label="t('admin.spending.daily')" />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Bar } from 'vue-chartjs'
import { Chart, CategoryScale, LinearScale, BarElement, Tooltip, type ChartOptions } from 'chart.js'
import { useThemeChartColors } from '@/composables/useThemeChartColors'
import { dollars, type SpendingReport } from './spending'

Chart.register(CategoryScale, LinearScale, BarElement, Tooltip)
const props = defineProps<{ report: SpendingReport; labels: string[] }>()
const colors = useThemeChartColors()
const { t } = useI18n()
const data = computed(() => ({
  labels: props.report.rows.map(day => day.date),
  datasets: props.labels.map((label, i) => ({
    label,
    data: props.report.rows.map(day => day.amounts[i]),
    backgroundColor: colors.value.series[i],
    maxBarThickness: 52,
    borderRadius: 4
  }))
}))
const options = computed<ChartOptions<'bar'>>(() => ({
  responsive: true,
  maintainAspectRatio: false,
  animation: false,
  interaction: { mode: 'index', intersect: false },
  plugins: {
    legend: { display: false },
    tooltip: {
      callbacks: {
        label: item => ` ${item.dataset.label}: ${dollars(Number(item.raw))}`,
        footer: items => items.length > 1 ? `${t('admin.spending.total')}: ${dollars(props.report.rows[items[0].dataIndex].cost)}` : ''
      }
    }
  },
  scales: {
    x: {
      stacked: true,
      grid: { display: false },
      ticks: { color: colors.value.text, maxRotation: 0, maxTicksLimit: 12, callback(value) { return this.getLabelForValue(Number(value)).slice(5) } }
    },
    y: {
      stacked: true,
      beginAtZero: true,
      grid: { color: colors.value.grid },
      ticks: { color: colors.value.text, maxTicksLimit: 6, callback: value => `$${value}` }
    }
  }
}))
</script>
