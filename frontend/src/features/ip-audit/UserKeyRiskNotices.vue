<template>
  <section class="min-w-0 rounded-2xl border border-slate-900/[0.15] bg-white/80 backdrop-blur-md shadow-[inset_0_1px_0_rgba(255,255,255,0.9),0_8px_24px_-14px_rgba(32,28,76,0.12)] dark:border-white/[0.16] dark:bg-white/[0.06] dark:shadow-none" :aria-labelledby="titleId">
    <h2 :id="titleId">
      <button
        type="button"
        class="flex w-full min-w-0 items-center justify-between gap-3 rounded-2xl px-4 py-2.5 text-left text-sm transition-colors hover:bg-slate-900/[0.03] dark:hover:bg-white/[0.04]"
        :aria-expanded="expanded"
        :aria-controls="detailsId"
        data-test="toggle-risk-notices"
        @click="expanded = !expanded"
      >
        <span class="flex min-w-0 items-center gap-2.5">
          <span class="h-2 w-2 shrink-0 rounded-full bg-amber-500 ring-4 ring-amber-500/15" aria-hidden="true" />
          <span class="min-w-0 truncate font-semibold text-slate-900 dark:text-white">{{ t('ipAudit.keyRisk.userTitle') }}</span>
          <span v-if="error" class="shrink-0 text-xs font-medium text-rose-600 dark:text-rose-300">{{ t('ipAudit.keyRisk.error') }}</span>
          <span v-else class="inline-flex shrink-0 items-center rounded-full border border-amber-600/25 bg-amber-500/[0.11] px-2 py-0.5 text-xs font-medium text-amber-800 dark:border-amber-400/25 dark:bg-amber-400/15 dark:text-amber-200">{{ t('ipAudit.keyRisk.noticeCount', { count: items.length }) }}</span>
        </span>
        <span class="shrink-0 rounded-lg border border-slate-900/[0.14] bg-white/85 px-2.5 py-1 text-xs font-medium text-slate-700 transition-colors hover:border-primary-500/45 hover:text-primary-700 dark:border-white/[0.16] dark:bg-white/[0.08] dark:text-slate-200">{{ t(expanded ? 'ipAudit.keyRisk.collapseNotices' : 'ipAudit.keyRisk.expandNotices') }}</span>
      </button>
    </h2>
    <div
      v-show="expanded"
      :id="detailsId"
      data-test="risk-notices-details"
      class="max-h-[min(24vh,16rem)] overflow-y-auto overscroll-contain px-4 pb-4"
    >
      <div class="flex justify-end">
        <button class="btn btn-secondary btn-sm" :disabled="busy" @click="load(0)">{{ t('common.refresh') }}</button>
      </div>
      <p class="mt-2 text-sm text-gray-600 dark:text-gray-300">{{ t('ipAudit.keyRisk.userHint') }}</p>
      <p v-if="error" role="alert" class="mt-2 text-sm text-red-600">{{ t('ipAudit.keyRisk.error') }}</p>
      <p v-if="message" role="status" class="mt-2 text-sm">{{ message }}</p>
      <p v-if="!busy && !error && !items.length" class="mt-2 text-sm">{{ t('ipAudit.keyRisk.noNotices') }}</p>
      <ul class="mt-3 space-y-3">
        <li v-for="item in items" :key="`${item.event_id}-${item.generation}`" class="rounded-xl border border-slate-900/[0.07] bg-white/80 p-3 dark:border-white/[0.10] dark:bg-white/[0.05]">
          <p class="font-medium">{{ t(`ipAudit.keyRisk.${item.rule}`) }} · #{{ item.event_id }}</p>
          <div class="my-1 space-y-1 text-sm"><p class="text-xs text-gray-500">{{ t('ipAudit.keyRisk.keys') }}</p><div v-for="id in item.key_ids" :key="id"><RiskIdentity :id="id" :name="item.keys?.find(key => key.id === id)?.name" /></div><p v-if="!item.key_ids.length">—</p></div>
          <p class="text-sm text-gray-500">{{ new Date(item.last_seen).toLocaleString() }} · {{ t('ipAudit.keyRisk.attempts', { count: item.attempts, max: item.max_reminders }) }}</p>
          <p v-if="item.acknowledged_at" class="mt-2 text-sm" role="status">{{ t('ipAudit.keyRisk.acknowledged') }} · {{ new Date(item.acknowledged_at).toLocaleString() }}</p>
          <p v-else-if="item.state !== 'pending'" class="mt-2 text-sm">{{ t(`ipAudit.keyRisk.${item.state}`) }}</p>
          <template v-else>
            <p v-if="item.attempts >= item.max_reminders" class="mt-2 text-sm">{{ t('ipAudit.keyRisk.limitReached') }}</p>
            <button class="btn btn-secondary btn-sm mt-2" :disabled="busy" @click="confirming = item">{{ t('ipAudit.keyRisk.acknowledge') }}</button>
          </template>
          <div v-if="confirming?.event_id === item.event_id" class="mt-3 space-y-2 rounded-xl border border-amber-500/30 bg-amber-50/60 p-3 dark:border-amber-400/25 dark:bg-amber-500/[0.08]" role="group" :aria-label="t('ipAudit.keyRisk.acknowledge')">
            <p class="text-sm">{{ t('ipAudit.keyRisk.ackConfirm') }}</p>
            <div class="flex flex-wrap gap-2">
              <button class="btn btn-primary btn-sm" :disabled="busy" data-test="confirm-risk" @click="acknowledge(item)">{{ t('ipAudit.keyRisk.ackSubmit') }}</button>
              <button class="btn btn-secondary btn-sm" :disabled="busy" @click="confirming = null">{{ t('common.cancel') }}</button>
            </div>
          </div>
        </li>
      </ul>
      <div v-if="before || items.length === 50" class="mt-3 flex gap-2">
        <button class="btn btn-secondary btn-sm" :disabled="busy || !before" @click="load(0)">{{ t('ipAudit.keyRisk.firstPage') }}</button>
        <button class="btn btn-secondary btn-sm" :disabled="busy || items.length < 50" @click="load(items[items.length - 1]!.event_id)">{{ t('ipAudit.next') }}</button>
      </div>
    </div>
  </section>
</template>
<script setup lang="ts">
import { onMounted, ref, useId } from 'vue'
import RiskIdentity from './RiskIdentity.vue'
import { useI18n } from 'vue-i18n'
import { userKeyRiskApi, type UserKeyRiskNotice } from './keyRiskApi'
const { t } = useI18n()
const noticeId = useId()
const titleId = `key-risk-notices-title-${noticeId}`
const detailsId = `key-risk-notices-details-${noticeId}`
const items = ref<UserKeyRiskNotice[]>([])
const expanded = ref(false)
const busy = ref(false), error = ref(false), message = ref(''), before = ref(0)
const confirming = ref<UserKeyRiskNotice | null>(null)
async function load(cursor: number) {
  if (busy.value) return
  busy.value = true; error.value = false; message.value = ''; confirming.value = null
  try { items.value = (await userKeyRiskApi.list(cursor)).items; before.value = cursor }
  catch { error.value = true }
  finally { busy.value = false }
}
async function acknowledge(item: UserKeyRiskNotice) {
  if (busy.value) return
  busy.value = true; error.value = false; message.value = ''
  try {
    await userKeyRiskApi.acknowledge(item)
    confirming.value = null
    message.value = t('ipAudit.keyRisk.acknowledged')
    items.value = (await userKeyRiskApi.list(before.value)).items
  } catch { error.value = true }
  finally { busy.value = false }
}
onMounted(() => load(0))
</script>
