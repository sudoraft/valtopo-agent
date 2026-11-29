<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { now } from '@/lib/clock'
import { bytes, number, percent, rate } from '@/lib/format'
import { connectionMode, type CollectorId, type Snapshot } from '@/lib/types'
import StateBadge from './StateBadge.vue'
import IconArrowUpRight from '~icons/lucide/arrow-up-right'

// What leaves this machine, as it is right now: one row per collector with its current value and whether it is part
// of the next delivery. Built from the live snapshot; no record of earlier deliveries is kept.
const props = defineProps<{ snapshot: Snapshot }>()
const { t, locale } = useI18n()

const status = computed(() => props.snapshot.status)
const mode = computed(() => connectionMode(status.value))
const sending = computed(() => mode.value === 'connected' || mode.value === 'waiting' || mode.value === 'problem')
const sample = computed(() => props.snapshot.latest.sample)

/** The next request: the pending inventory goes first, otherwise the queued samples; at most one every 30 s. */
const nextIn = computed(() => {
  if (!sending.value || !status.value.lastRequestAt || status.value.lastRequestAt.startsWith('0001-')) return null
  const due = new Date(status.value.lastRequestAt).getTime() + 30_000
  return Math.max(0, Math.round((due - now.value.getTime()) / 1000))
})

/** Current value of each collector, in the words of the page. */
function current(id: CollectorId): string {
  const value = sample.value
  switch (id) {
    case 'cpu': return value.cpu ? `${percent(value.cpu.usage, locale.value)} · ${t('outgoing.cores', { count: value.cpu.cores })}` : ''
    case 'memory': return value.memory ? `${percent(value.memory.usedPct, locale.value)} / ${bytes(value.memory.totalBytes, locale.value)}` : ''
    case 'disk': return value.disks ? t('outgoing.mounts', { count: value.disks.length }) : ''
    case 'network': {
      if (!value.network) return ''
      const rx = value.network.reduce((sum, item) => sum + item.rxBps, 0)
      const tx = value.network.reduce((sum, item) => sum + item.txBps, 0)
      return `${t('outgoing.interfaces', { count: value.network.length })} · ↓ ${rate(rx, locale.value)} ↑ ${rate(tx, locale.value)}`
    }
    case 'services': return value.services ? t('outgoing.services', { count: value.services.length }) : ''
    case 'containers': {
      if (!value.containers) return ''
      const running = value.containers.filter(item => item.state === 'running').length
      return t('outgoing.containers', { count: value.containers.length, running })
    }
    case 'processes': return value.processes ? t('outgoing.processes', { count: value.processes.length }) : ''
    case 'diskHealth': return value.diskHealth ? t('outgoing.smart', { count: value.diskHealth.length }) : ''
    case 'host': {
      const host = props.snapshot.host
      return host ? `${host.os} ${host.osVersion} · ${t('outgoing.ips', { count: host.ips.length })}` : ''
    }
    case 'packages': return props.snapshot.packages.count ? t('outgoing.packages', { count: number(props.snapshot.packages.count, locale.value), manager: props.snapshot.packages.manager }) : ''
    default: return ''
  }
}

// Local collectors (the connection map) never leave the machine, so they are not part of what is sent.
const rows = computed(() => props.snapshot.collectors.filter(item => item.kind !== 'local').map(item => ({
  ...item,
  value: current(item.id),
  included: item.enabled && item.state === 'ok',
})))
const includedCount = computed(() => rows.value.filter(row => row.included).length)
</script>

<template>
  <section class="rounded-panel border border-line bg-surface shadow-panel">
    <header class="flex flex-wrap items-start justify-between gap-3 border-b border-line px-5 py-3.5">
      <div class="min-w-0">
        <h2 class="text-[15px] font-semibold text-ink">{{ t('outgoing.title') }}</h2>
        <p class="mt-0.5 text-[13px] text-ink-faint">{{ t(`outgoing.subtitle.${sending ? 'sending' : mode === 'paused' ? 'paused' : 'standalone'}`) }}</p>
      </div>
      <div class="text-right text-xs text-ink-faint">
        <p v-if="sending" class="font-medium text-ink">
          {{ status.pendingInventory ? t('outgoing.nextInventory') : t('outgoing.nextReport', { count: status.queueCount }) }}
        </p>
        <p v-if="nextIn !== null" class="tabular">{{ nextIn > 0 ? t('outgoing.inSeconds', { seconds: nextIn }) : t('outgoing.anyMoment') }}</p>
        <p>{{ t('outgoing.included', { count: includedCount, total: rows.length }) }}</p>
      </div>
    </header>
    <ul class="divide-y divide-line">
      <li v-for="row in rows" :key="row.id" class="flex flex-wrap items-center gap-x-4 gap-y-1 px-5 py-2.5" :class="row.included ? '' : 'opacity-60'">
        <span class="w-40 shrink-0 text-sm font-medium text-ink">{{ t(`collector.${row.id}.name`) }}</span>
        <span class="tabular min-w-0 flex-1 truncate font-mono text-xs text-ink-soft">{{ row.included ? (row.value || t('outgoing.collecting')) : '—' }}</span>
        <span class="flex items-center gap-2">
          <span v-if="row.included" class="inline-flex items-center gap-1 text-xs font-medium" :class="sending ? 'text-accent' : 'text-ink-faint'">
            <IconArrowUpRight class="size-3.5" />{{ sending ? t('outgoing.sent') : t('outgoing.wouldSend') }}
          </span>
          <StateBadge v-else :state="row.enabled ? row.state : 'disabled'" />
        </span>
      </li>
    </ul>
    <p class="border-t border-line px-5 py-3 text-xs text-ink-faint">
      {{ t('outgoing.note') }}
      <RouterLink to="/preview" class="font-medium text-accent hover:underline">{{ t('connection.seePreview') }}</RouterLink>
    </p>
  </section>
</template>
