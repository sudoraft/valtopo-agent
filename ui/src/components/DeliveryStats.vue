<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { bytes, dateTime, number, relative } from '@/lib/format'
import type { Delivery } from '@/lib/types'
import UiBadge, { type Tone } from './ui/Badge.vue'

// Delivery statistics of this enrollment: totals only, no list of past deliveries. They start over when the agent
// connects again and are cleared on disconnect.
const props = defineProps<{ delivery: Delivery }>()
const { t, locale } = useI18n()

const started = computed(() => props.delivery.requests > 0)
const outcomeTones: Record<string, Tone> = { ok: 'ok', deferred: 'warn', failed: 'bad' }
const stats = computed(() => [
  { label: t('delivery.requests'), value: number(props.delivery.requests, locale.value) },
  { label: t('delivery.succeeded'), value: number(props.delivery.succeeded, locale.value), tone: 'text-ok' },
  { label: t('delivery.deferred'), value: number(props.delivery.deferred, locale.value), hint: t('delivery.deferredHint') },
  { label: t('delivery.failed'), value: number(props.delivery.failed, locale.value), tone: props.delivery.failed ? 'text-bad' : '' },
  { label: t('delivery.reports'), value: number(props.delivery.reports, locale.value) },
  { label: t('delivery.inventories'), value: number(props.delivery.inventories, locale.value) },
  { label: t('delivery.samples'), value: number(props.delivery.samples, locale.value) },
  { label: t('delivery.bytes'), value: bytes(props.delivery.bytes, locale.value) },
])
</script>

<template>
  <section class="rounded-panel border border-line bg-surface shadow-panel">
    <header class="border-b border-line px-5 py-3.5">
      <h2 class="text-[15px] font-semibold text-ink">{{ t('delivery.title') }}</h2>
      <p class="mt-0.5 text-[13px] text-ink-faint">
        {{ started ? t('delivery.since', { time: dateTime(delivery.since, locale) }) : t('delivery.none') }}
      </p>
    </header>
    <template v-if="started">
      <dl class="grid grid-cols-2 gap-px bg-line sm:grid-cols-4">
        <div v-for="stat in stats" :key="stat.label" class="bg-surface px-5 py-3" :title="stat.hint">
          <dt class="text-xs text-ink-faint">{{ stat.label }}</dt>
          <dd class="tabular mt-1 font-display text-lg font-semibold" :class="stat.tone || 'text-ink'">{{ stat.value }}</dd>
        </div>
      </dl>
      <p class="flex flex-wrap items-center gap-2 border-t border-line px-5 py-3 text-[13px] text-ink-soft">
        {{ t('delivery.last') }}:
        <span class="font-medium text-ink">{{ t(`delivery.kind.${delivery.lastKind || 'report'}`) }}</span>
        · {{ bytes(delivery.lastBytes, locale) }}
        · <span :title="dateTime(delivery.lastAt, locale)">{{ relative(delivery.lastAt, locale) }}</span>
        <UiBadge v-if="delivery.lastOutcome" :tone="outcomeTones[delivery.lastOutcome]" dot>{{ t(`delivery.outcome.${delivery.lastOutcome}`) }}</UiBadge>
      </p>
    </template>
  </section>
</template>
