<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { bytes, number, percent, rate, relative } from '@/lib/format'
import { containerHealth, type Health } from '@/lib/model'
import type { CollectorView, Container, ContainerPoint } from '@/lib/types'
import HealthDot from './HealthDot.vue'
import Sparkline from './Sparkline.vue'
import StateBadge from './StateBadge.vue'
import UiBadge, { type Tone } from './ui/Badge.vue'
import UiButton from './ui/Button.vue'
import UiMeter from './ui/Meter.vue'
import IconBox from '~icons/lucide/box'
import IconNetwork from '~icons/lucide/network'
import IconWaypoints from '~icons/lucide/waypoints'

// Containers on the overview: totals, every container's state, health and resource usage with a one-hour CPU trend,
// and the Docker networks that connect them (which containers can talk to each other).
const props = defineProps<{ containers: Container[], history: Record<string, ContainerPoint[]>, collector?: CollectorView, collectedAt?: string }>()
const { t, locale } = useI18n()

type Filter = 'all' | 'running' | 'problems'
const filter = ref<Filter>('all')

const RANK: Record<Health, number> = { critical: 0, warning: 1, unknown: 2, healthy: 3, offline: 4 }
const rows = computed(() => props.containers
  .map(item => ({ item, health: containerHealth(item) }))
  .filter(({ item, health }) => filter.value === 'all' || (filter.value === 'running' ? item.state === 'running' : health === 'critical' || health === 'warning'))
  .sort((a, b) => RANK[a.health] - RANK[b.health] || a.item.name.localeCompare(b.item.name)))

const running = computed(() => props.containers.filter(item => item.state === 'running'))
const totals = computed(() => running.value.reduce((sum, item) => ({
  cpu: sum.cpu + item.cpuPct, mem: sum.mem + item.memBytes, rx: sum.rx + item.netRxBps, tx: sum.tx + item.netTxBps,
}), { cpu: 0, mem: 0, rx: 0, tx: 0 }))
const unhealthy = computed(() => props.containers.filter(item => item.health === 'unhealthy').length)
const stopped = computed(() => props.containers.length - running.value.length)

/** Docker networks with their containers: containers on the same network can reach each other. */
const networks = computed(() => {
  const map = new Map<string, Container[]>()
  for (const item of props.containers) {
    for (const network of item.networks ?? []) {
      map.set(network, [...(map.get(network) ?? []), item])
    }
  }
  return [...map.entries()]
    .map(([name, members]) => ({
      name, members,
      rx: members.reduce((sum, item) => sum + item.netRxBps, 0),
      tx: members.reduce((sum, item) => sum + item.netTxBps, 0),
    }))
    .sort((a, b) => b.members.length - a.members.length || a.name.localeCompare(b.name))
})

const healthTones: Record<string, Tone> = { healthy: 'ok', unhealthy: 'bad', starting: 'warn' }
const stateTones: Record<string, Tone> = { running: 'ok', restarting: 'warn', paused: 'warn', exited: 'neutral', created: 'neutral', dead: 'bad' }
const memoryPct = (item: Container) => (item.memLimit ? (item.memBytes / item.memLimit) * 100 : 0)
const cpuTrend = (item: Container) => (props.history[item.name] ?? []).map(point => point.cpu)
const unavailable = computed(() => props.containers.length === 0 && props.collector && props.collector.state !== 'ok')
</script>

<template>
  <section class="rounded-panel border border-line bg-surface shadow-panel">
    <header class="flex flex-wrap items-start justify-between gap-3 border-b border-line px-5 py-3.5">
      <div class="min-w-0">
        <h2 class="flex items-center gap-2 text-[15px] font-semibold text-ink"><IconBox class="size-4 text-accent" />{{ t('containers.title') }}</h2>
        <p class="mt-0.5 text-[13px] text-ink-faint">
          {{ t('containers.description') }}<template v-if="collectedAt"> · {{ t('containers.updated', { time: relative(collectedAt, locale) }) }}</template>
        </p>
      </div>
      <div class="flex items-center gap-2">
        <div class="flex rounded-control border border-line bg-raised p-0.5">
          <button
            v-for="option in (['all', 'running', 'problems'] as const)"
            :key="option"
            type="button"
            class="h-7 rounded-[5px] px-2.5 text-[13px] font-medium"
            :class="filter === option ? 'bg-surface text-ink shadow-panel' : 'text-ink-faint hover:text-ink-soft'"
            @click="filter = option"
          >
            {{ t(`containers.filter.${option}`) }}
          </button>
        </div>
        <UiButton size="sm" variant="ghost" :icon="IconWaypoints" to="/topology">{{ t('containers.onMap') }}</UiButton>
      </div>
    </header>

    <div v-if="unavailable" class="flex flex-wrap items-center gap-3 px-5 py-5 text-sm text-ink-soft">
      <StateBadge :state="collector!.enabled ? collector!.state : 'disabled'" />
      <span class="font-mono text-xs">{{ collector!.reason }}</span>
      <RouterLink to="/collectors" class="text-[13px] font-medium text-accent hover:underline">{{ t('containers.openCollectors') }}</RouterLink>
    </div>
    <p v-else-if="containers.length === 0" class="px-5 py-5 text-sm text-ink-faint">{{ t('containers.none') }}</p>

    <template v-else>
      <!-- Totals -->
      <dl class="grid grid-cols-2 gap-px border-b border-line bg-line sm:grid-cols-5">
        <div class="bg-surface px-5 py-3">
          <dt class="text-xs text-ink-faint">{{ t('containers.running') }}</dt>
          <dd class="tabular mt-1 font-display text-xl font-semibold text-ink">{{ running.length }}<span class="text-sm font-normal text-ink-faint"> / {{ containers.length }}</span></dd>
        </div>
        <div class="bg-surface px-5 py-3">
          <dt class="text-xs text-ink-faint">{{ t('containers.health') }}</dt>
          <dd class="mt-1 flex items-center gap-2 text-sm">
            <span :class="unhealthy ? 'font-semibold text-bad' : 'text-ok'">{{ unhealthy ? t('containers.unhealthy', { count: unhealthy }) : t('containers.allHealthy') }}</span>
          </dd>
          <dd v-if="stopped" class="text-xs text-ink-faint">{{ t('containers.stopped', { count: stopped }) }}</dd>
        </div>
        <div class="bg-surface px-5 py-3">
          <dt class="text-xs text-ink-faint">{{ t('containers.cpuTotal') }}</dt>
          <dd class="tabular mt-1 font-display text-xl font-semibold text-ink">{{ percent(totals.cpu, locale) }}</dd>
        </div>
        <div class="bg-surface px-5 py-3">
          <dt class="text-xs text-ink-faint">{{ t('containers.memoryTotal') }}</dt>
          <dd class="tabular mt-1 font-display text-xl font-semibold text-ink">{{ bytes(totals.mem, locale) }}</dd>
        </div>
        <div class="col-span-2 bg-surface px-5 py-3 sm:col-span-1">
          <dt class="text-xs text-ink-faint">{{ t('containers.traffic') }}</dt>
          <dd class="tabular mt-1 font-mono text-[13px] text-ink">↓ {{ rate(totals.rx, locale) }}</dd>
          <dd class="tabular font-mono text-[13px] text-ink">↑ {{ rate(totals.tx, locale) }}</dd>
        </div>
      </dl>

      <!-- Containers -->
      <div class="overflow-x-auto">
        <table class="w-full min-w-[900px] text-sm">
          <thead>
            <tr class="border-b border-line text-left text-xs text-ink-faint">
              <th class="px-5 py-2.5 font-medium">{{ t('containers.columns.name') }}</th>
              <th class="px-3 py-2.5 font-medium">{{ t('containers.columns.state') }}</th>
              <th class="w-44 px-3 py-2.5 font-medium">{{ t('containers.columns.cpu') }}</th>
              <th class="w-44 px-3 py-2.5 font-medium">{{ t('containers.columns.memory') }}</th>
              <th class="px-3 py-2.5 font-medium">{{ t('containers.columns.network') }}</th>
              <th class="px-3 py-2.5 font-medium">{{ t('containers.columns.disk') }}</th>
              <th class="px-5 py-2.5 font-medium">{{ t('containers.columns.ports') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-line">
            <tr v-for="{ item, health } in rows" :key="item.id ?? item.name" class="align-top hover:bg-raised/40" :class="item.state === 'running' ? '' : 'text-ink-faint'">
              <td class="px-5 py-2.5">
                <span class="flex items-center gap-2">
                  <HealthDot :health="health" />
                  <span class="truncate font-mono text-[13px] font-medium text-ink">{{ item.name }}</span>
                </span>
                <span class="mt-0.5 block max-w-64 truncate pl-4 font-mono text-[11px] text-ink-faint" :title="item.image">
                  {{ item.project ? `${item.project}${item.service ? ` / ${item.service}` : ''} · ` : '' }}{{ item.image }}
                </span>
              </td>
              <td class="px-3 py-2.5">
                <div class="flex flex-wrap gap-1">
                  <UiBadge :tone="stateTones[item.state] ?? 'neutral'" dot>{{ t(`describe.containerState.${item.state}`, item.state) }}</UiBadge>
                  <UiBadge v-if="item.health" :tone="healthTones[item.health]">{{ t(`describe.healthState.${item.health}`) }}</UiBadge>
                </div>
                <span class="mt-1 block text-[11px] text-ink-faint">{{ item.status }}</span>
              </td>
              <td class="px-3 py-2.5">
                <template v-if="item.state === 'running'">
                  <span class="tabular font-mono text-[13px] text-ink">{{ percent(item.cpuPct, locale) }}</span>
                  <Sparkline v-if="cpuTrend(item).length > 1" :values="cpuTrend(item)" :height="20" class="mt-1" :label="t('containers.cpuTrend', { name: item.name })" />
                </template>
                <span v-else>—</span>
              </td>
              <td class="px-3 py-2.5">
                <template v-if="item.state === 'running'">
                  <span class="tabular font-mono text-[13px] text-ink">{{ bytes(item.memBytes, locale) }}</span>
                  <span v-if="item.memLimit" class="text-[11px] text-ink-faint"> / {{ bytes(item.memLimit, locale) }}</span>
                  <UiMeter v-if="item.memLimit" :value="memoryPct(item)" class="mt-1.5" />
                </template>
                <span v-else>—</span>
              </td>
              <td class="tabular px-3 py-2.5 font-mono text-xs whitespace-nowrap text-ink-soft">
                <template v-if="item.state === 'running'">↓ {{ rate(item.netRxBps, locale) }}<br>↑ {{ rate(item.netTxBps, locale) }}</template>
                <template v-else>—</template>
              </td>
              <td class="tabular px-3 py-2.5 font-mono text-xs whitespace-nowrap text-ink-soft">
                <template v-if="item.state === 'running'">R {{ rate(item.blockReadBps, locale) }}<br>W {{ rate(item.blockWriteBps, locale) }}</template>
                <template v-else>—</template>
              </td>
              <td class="px-5 py-2.5">
                <div class="flex max-w-56 flex-wrap gap-1">
                  <span v-for="port in item.ports ?? []" :key="port" class="rounded bg-raised px-1.5 font-mono text-[11px] text-ink-soft">{{ port }}</span>
                  <span v-if="!item.ports?.length" class="text-xs">—</span>
                </div>
              </td>
            </tr>
            <tr v-if="rows.length === 0"><td colspan="7" class="px-5 py-4 text-sm text-ink-faint">{{ t('containers.noMatch') }}</td></tr>
          </tbody>
        </table>
      </div>

      <!-- Networks: which containers share a network -->
      <div v-if="networks.length" class="border-t border-line px-5 py-4">
        <h3 class="mb-1 flex items-center gap-2 text-[13px] font-semibold text-ink-soft"><IconNetwork class="size-4 text-blue" />{{ t('containers.networks') }}</h3>
        <p class="mb-3 text-xs text-ink-faint">{{ t('containers.networksHint') }}</p>
        <div class="grid gap-3 lg:grid-cols-2">
          <div v-for="network in networks" :key="network.name" class="flex items-stretch gap-3 rounded-panel border border-line bg-raised/40 p-3">
            <div class="flex w-40 shrink-0 flex-col justify-center border-r border-line pr-3">
              <span class="truncate font-mono text-[13px] font-medium text-ink" :title="network.name">{{ network.name }}</span>
              <span class="text-[11px] text-ink-faint">{{ t('containers.members', { count: number(network.members.length, locale) }) }}</span>
              <span class="tabular mt-1 font-mono text-[11px] text-ink-faint">↓ {{ rate(network.rx, locale) }} · ↑ {{ rate(network.tx, locale) }}</span>
            </div>
            <div class="flex min-w-0 flex-wrap content-center gap-1.5">
              <span
                v-for="member in network.members"
                :key="member.name"
                class="inline-flex items-center gap-1.5 rounded-full border border-line bg-surface px-2 py-0.5 font-mono text-[11px] text-ink"
              >
                <HealthDot :health="containerHealth(member)" />{{ member.name }}
              </span>
            </div>
          </div>
        </div>
      </div>
    </template>
  </section>
</template>
