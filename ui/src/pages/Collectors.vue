<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import CodeBlock from '@/components/CodeBlock.vue'
import PageHeader from '@/components/PageHeader.vue'
import StateBadge from '@/components/StateBadge.vue'
import UiBadge from '@/components/ui/Badge.vue'
import UiButton from '@/components/ui/Button.vue'
import UiSwitch from '@/components/ui/Switch.vue'
import { api, errorKey } from '@/lib/api'
import { relative } from '@/lib/format'
import { refreshSnapshot, snapshot } from '@/lib/state'
import type { CollectorView } from '@/lib/types'
import IconSave from '~icons/lucide/save'

// Collectors: switch each on or off and set its interval. Only the administrator of this machine decides what is
// collected; the Valtopo server cannot change these settings.
const { t, locale } = useI18n()
const draft = reactive<Record<string, { enabled: boolean, intervalSec: number }>>({})
const saving = ref(false)
const saved = ref(false)
const error = ref('')

watch(() => snapshot.value?.collectors, (collectors) => {
  for (const item of collectors ?? []) {
    if (!draft[item.id]) draft[item.id] = { enabled: item.enabled, intervalSec: item.intervalSec }
  }
}, { immediate: true })

const changed = (item: CollectorView) => draft[item.id] && (draft[item.id]!.enabled !== item.enabled || draft[item.id]!.intervalSec !== item.intervalSec)

async function save() {
  saving.value = true
  error.value = ''
  try {
    const items = Object.entries(draft).map(([id, value]) => ({ id, enabled: value.enabled, intervalSec: Number(value.intervalSec) }))
    await api.put('/api/collectors', { items })
    await refreshSnapshot()
    for (const item of snapshot.value?.collectors ?? []) draft[item.id] = { enabled: item.enabled, intervalSec: item.intervalSec }
    saved.value = true
    setTimeout(() => { saved.value = false }, 2500)
  }
  catch (err) {
    error.value = t(errorKey(err))
  }
  finally {
    saving.value = false
  }
}
</script>

<template>
  <div v-if="snapshot">
    <PageHeader :title="t('collectors.title')" :description="t('collectors.description')">
      <span v-if="saved" class="text-sm text-ok">{{ t('common.saved') }}</span>
      <UiButton variant="primary" :icon="IconSave" :loading="saving" @click="save">{{ t('common.save') }}</UiButton>
    </PageHeader>
    <p v-if="error" class="mb-4 rounded-control bg-bad/10 px-3 py-2 text-sm text-bad" role="alert">{{ error }}</p>

    <div class="grid gap-3 lg:grid-cols-2">
      <article
        v-for="item in snapshot.collectors"
        :key="item.id"
        class="rounded-panel border bg-surface p-4 shadow-panel"
        :class="changed(item) ? 'border-accent/60' : 'border-line'"
      >
        <div class="flex items-start justify-between gap-4">
          <div class="min-w-0">
            <p class="flex flex-wrap items-center gap-2">
              <span class="font-semibold text-ink">{{ t(`collector.${item.id}.name`) }}</span>
              <StateBadge :state="item.enabled ? item.state : 'disabled'" />
              <UiBadge v-if="item.kind === 'local'" tone="blue">{{ t('collectors.localOnly') }}</UiBadge>
            </p>
            <p class="mt-0.5 text-[13px] text-ink-faint">{{ t(`collector.${item.id}.description`) }}</p>
          </div>
          <UiSwitch v-if="draft[item.id]" v-model="draft[item.id]!.enabled" :aria-label="t(`collector.${item.id}.name`)" />
        </div>

        <div class="mt-3 flex flex-wrap items-center gap-x-4 gap-y-2 text-[13px] text-ink-soft">
          <label class="flex items-center gap-2">
            {{ t('collectors.interval') }}
            <input
              v-if="draft[item.id]"
              v-model.number="draft[item.id]!.intervalSec"
              type="number"
              :min="item.minSec"
              max="86400"
              class="h-7 w-24 rounded-control border border-line bg-raised px-2 font-mono text-xs text-ink focus:border-accent focus:outline-none"
            >
            {{ t('units.seconds') }}
          </label>
          <span class="text-xs text-ink-faint">{{ t('collectors.lastRun', { time: relative(item.checkedAt, locale) }) }}</span>
        </div>

        <p v-if="item.reason && item.enabled" class="mt-3 rounded-control bg-raised px-3 py-2 font-mono text-xs text-ink-soft">{{ item.reason }}</p>
        <div v-if="item.state === 'denied' && item.hint && item.enabled" class="mt-3">
          <p class="mb-1.5 text-xs font-medium text-ink-soft">{{ t('collectors.howTo') }}</p>
          <CodeBlock :code="item.hint" />
        </div>
      </article>
    </div>
  </div>
</template>
