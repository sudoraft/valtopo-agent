<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import ConnectionCard from '@/components/ConnectionCard.vue'
import ContainersPanel from '@/components/ContainersPanel.vue'
import HealthDot from '@/components/HealthDot.vue'
import NodeIcon from '@/components/NodeIcon.vue'
import PageHeader from '@/components/PageHeader.vue'
import RefreshControl from '@/components/RefreshControl.vue'
import StatCard from '@/components/StatCard.vue'
import UiButton from '@/components/ui/Button.vue'
import UiPanel from '@/components/ui/Panel.vue'
import { summary } from '@/lib/describe'
import { bytes, dateTime, duration, number, percent, rate, relative } from '@/lib/format'
import { allNodes } from '@/lib/model'
import { layers, machineHealth, snapshot } from '@/lib/state'
import IconAlertTriangle from '~icons/lucide/alert-triangle'
import IconCircleCheck from '~icons/lucide/circle-check'
import IconCpu from '~icons/lucide/cpu'
import IconHardDrive from '~icons/lucide/hard-drive'
import IconMemoryStick from '~icons/lucide/memory-stick'
import IconNetwork from '~icons/lucide/network'
import IconWaypoints from '~icons/lucide/waypoints'

// Overview: the machine at a glance, like the panel's dashboard — usage with two-hour trends, machine details, the
// optional Valtopo connection, what needs attention, and the containers with their resource usage and networks.
const { t, locale } = useI18n()

const sample = computed(() => snapshot.value?.latest.sample)
const host = computed(() => snapshot.value?.host)
const status = computed(() => snapshot.value?.status)
const history = computed(() => snapshot.value?.history.host ?? [])

const busiestDisk = computed(() => [...(sample.value?.disks ?? [])].sort((a, b) => b.usedPct - a.usedPct)[0])
const traffic = computed(() => (sample.value?.network ?? []).reduce((sum, item) => ({ rx: sum.rx + item.rxBps, tx: sum.tx + item.txBps }), { rx: 0, tx: 0 }))

const nodes = computed(() => allNodes(layers.value))
const problems = computed(() => nodes.value.filter(node => node.health === 'critical' || node.health === 'warning'))
const deniedCollectors = computed(() => snapshot.value?.collectors.filter(item => item.enabled && item.state === 'denied') ?? [])
const containerCollector = computed(() => snapshot.value?.collectors.find(item => item.id === 'containers'))

const counts = computed(() => {
  const count = (kind: string, health?: string) => nodes.value.filter(node => node.kind === kind && (!health || node.health === health)).length
  return [
    { kind: 'container' as const, total: count('container'), detail: t('overview.running', { count: count('container', 'healthy') }) },
    { kind: 'service' as const, total: count('service'), detail: t('overview.failed', { count: count('service', 'critical') }) },
    { kind: 'disk' as const, total: count('disk'), detail: t('overview.mounts') },
    { kind: 'interface' as const, total: count('interface'), detail: t('overview.interfaces') },
    { kind: 'packages' as const, total: snapshot.value?.packages.count ?? 0, detail: snapshot.value?.packages.manager || '—' },
  ]
})

const monitor = computed(() => snapshot.value?.monitor)
const sockets = computed(() => snapshot.value?.latest.sockets)
/** Distinct TCP ports this machine listens on, and how many of them other machines can reach. */
const listening = computed(() => {
  const ports = new Map<number, boolean>()
  for (const item of sockets.value?.listeners ?? []) {
    if (item.proto !== 'tcp') continue
    ports.set(item.port, (ports.get(item.port) ?? false) || item.scope !== 'loopback')
  }
  return { total: ports.size, exposed: [...ports.values()].filter(Boolean).length }
})
const severityDot = { info: 'bg-off', warning: 'bg-warn', critical: 'bg-bad' }

const uptimeLabels = computed(() => ({ d: t('units.days'), h: t('units.hours'), m: t('units.minutes') }))
</script>

<template>
  <div v-if="snapshot && status">
    <PageHeader :title="t('overview.title')" :description="t('overview.description', { host: status.hostname })">
      <RefreshControl />
      <UiButton variant="primary" :icon="IconWaypoints" to="/topology">{{ t('overview.openMap') }}</UiButton>
    </PageHeader>

    <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <StatCard
        :icon="IconCpu" :label="t('overview.cpu')" :value="percent(sample?.cpu?.usage, locale)"
        :caption="sample?.cpu ? t('overview.cpuCaption', { cores: sample.cpu.cores, load: sample.cpu.load1 }) : t('overview.noData')"
        :trend="history.map(point => point.cpu)" :trend-max="100" :trend-label="t('overview.trend', { name: t('overview.cpu') })"
      />
      <StatCard
        :icon="IconMemoryStick" :label="t('overview.memory')" :value="percent(sample?.memory?.usedPct, locale)"
        :caption="sample?.memory ? t('overview.memoryCaption', { total: bytes(sample.memory.totalBytes, locale), swap: percent(sample.memory.swapUsedPct, locale) }) : t('overview.noData')"
        :trend="history.map(point => point.memory)" :trend-max="100" :trend-label="t('overview.trend', { name: t('overview.memory') })"
      />
      <StatCard
        :icon="IconHardDrive" :label="t('overview.disk')" :value="percent(busiestDisk?.usedPct, locale)"
        :caption="busiestDisk ? t('overview.diskCaption', { mount: busiestDisk.mount, total: bytes(busiestDisk.totalBytes, locale) }) : t('overview.noData')"
        :meter="busiestDisk?.usedPct"
      />
      <StatCard
        :icon="IconNetwork" :label="t('overview.network')" :value="`↓ ${rate(traffic.rx, locale)}`"
        :caption="`↑ ${rate(traffic.tx, locale)} · ${t('overview.interfaceCount', { count: sample?.network?.length ?? 0 })}`"
        :trend="history.map(point => point.rxBps + point.txBps)" :trend-label="t('overview.trend', { name: t('overview.network') })"
      />
    </div>
    <p v-if="history.length < 2" class="mt-2 text-xs text-ink-faint">{{ t('overview.trendWarming') }}</p>

    <div class="mt-4 grid gap-4 lg:grid-cols-3">
      <UiPanel :title="t('overview.machine')">
        <template #actions><HealthDot :health="machineHealth" /></template>
        <dl v-if="host" class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 text-sm">
          <dt class="whitespace-nowrap text-ink-faint">{{ t('overview.hostname') }}</dt><dd class="truncate font-mono text-ink">{{ host.hostname }}</dd>
          <dt class="whitespace-nowrap text-ink-faint">{{ t('overview.os') }}</dt><dd class="text-ink">{{ host.os }} {{ host.osVersion }}</dd>
          <dt class="whitespace-nowrap text-ink-faint">{{ t('overview.kernel') }}</dt><dd class="truncate font-mono text-ink">{{ host.kernel }}</dd>
          <dt class="whitespace-nowrap text-ink-faint">{{ t('overview.arch') }}</dt><dd class="font-mono text-ink">{{ host.arch }}</dd>
          <dt class="whitespace-nowrap text-ink-faint">{{ t('overview.cpuModel') }}</dt><dd class="text-ink">{{ host.cpuModel || '—' }}</dd>
          <dt class="whitespace-nowrap text-ink-faint">{{ t('overview.uptime') }}</dt><dd class="text-ink">{{ duration(host.uptimeSec, uptimeLabels) }}</dd>
          <dt class="whitespace-nowrap text-ink-faint">{{ t('overview.ips') }}</dt>
          <dd class="flex flex-wrap gap-1">
            <span v-for="ip in host.ips.slice(0, 6)" :key="ip" class="rounded bg-raised px-1.5 font-mono text-xs text-ink-soft">{{ ip }}</span>
            <span v-if="host.ips.length > 6" class="text-xs text-ink-faint">+{{ host.ips.length - 6 }}</span>
          </dd>
        </dl>
        <p v-else class="text-sm text-ink-faint">{{ t('overview.noHost') }}</p>
      </UiPanel>

      <ConnectionCard :status="status" />

      <UiPanel :title="t('overview.attention')">
        <ul v-if="problems.length || deniedCollectors.length || status.revoked" class="-my-1 divide-y divide-line">
          <li v-if="status.revoked" class="flex items-start gap-2.5 py-2 text-sm text-bad">
            <IconAlertTriangle class="mt-0.5 size-4 shrink-0" />{{ t('overview.revoked') }}
          </li>
          <li v-for="node in problems.slice(0, 8)" :key="node.id" class="flex items-center gap-2.5 py-2">
            <NodeIcon :kind="node.kind" size="sm" />
            <span class="min-w-0 flex-1">
              <span class="block truncate font-mono text-[13px] text-ink">{{ node.name }}</span>
              <span class="block truncate text-xs text-ink-faint">{{ summary(node, t, locale) }}</span>
            </span>
            <HealthDot :health="node.health" />
          </li>
          <li v-if="problems.length > 8" class="py-2 text-xs text-ink-faint">
            <RouterLink to="/topology" class="hover:underline">{{ t('overview.moreProblems', { count: problems.length - 8 }) }}</RouterLink>
          </li>
          <li v-for="item in deniedCollectors" :key="item.id" class="flex items-start gap-2.5 py-2 text-sm">
            <IconAlertTriangle class="mt-0.5 size-4 shrink-0 text-warn" />
            <RouterLink to="/collectors" class="min-w-0 text-ink hover:underline">
              {{ t('overview.collectorDenied', { name: t(`collector.${item.id}.name`) }) }}
            </RouterLink>
          </li>
        </ul>
        <p v-else class="flex items-center gap-2 text-sm text-ok"><IconCircleCheck class="size-4" />{{ t('overview.allGood') }}</p>
      </UiPanel>
    </div>

    <div class="mt-4 grid gap-4 lg:grid-cols-3">
      <UiPanel :title="t('overview.events')" class="lg:col-span-2" flush>
        <template #actions>
          <UiButton variant="ghost" size="sm" to="/events">{{ t('overview.allEvents') }}</UiButton>
        </template>
        <ul v-if="monitor?.events.length" class="divide-y divide-line">
          <li v-for="event in monitor.events" :key="event.id" class="flex items-center gap-3 px-5 py-2.5">
            <span class="size-2 shrink-0 rounded-full" :class="severityDot[event.severity]" />
            <span class="min-w-0 flex-1 truncate text-[13px] text-ink">{{ event.message }}</span>
            <span class="shrink-0 text-xs text-ink-faint" :title="dateTime(event.at, locale)">{{ relative(event.at, locale) }}</span>
          </li>
        </ul>
        <p v-else class="px-5 py-4 text-sm text-ink-faint">{{ t('overview.noEvents') }}</p>
      </UiPanel>

      <UiPanel :title="t('overview.connections')">
        <template #actions>
          <UiButton variant="ghost" size="sm" to="/topology">{{ t('overview.openConnectionMap') }}</UiButton>
        </template>
        <dl v-if="sockets" class="grid grid-cols-[1fr_auto] gap-x-4 gap-y-1.5 text-[13px]">
          <dt class="text-ink-faint">{{ t('overview.listening') }}</dt>
          <dd class="font-mono text-ink">{{ listening.total }}</dd>
          <dt class="text-ink-faint">{{ t('overview.exposed') }}</dt>
          <dd class="font-mono" :class="listening.exposed ? 'text-warn' : 'text-ink'">{{ listening.exposed }}</dd>
          <dt class="text-ink-faint">{{ t('overview.peers') }}</dt>
          <dd class="font-mono text-ink">{{ sockets.peers.reduce((sum, peer) => sum + peer.count, 0) }}</dd>
        </dl>
        <p v-else class="text-sm text-ink-faint">{{ t('overview.noConnections') }}</p>
      </UiPanel>
    </div>

    <ContainersPanel
      class="mt-4"
      :containers="sample?.containers ?? []"
      :history="snapshot.history.containers"
      :collector="containerCollector"
      :collected-at="snapshot.latest.collectedAt.containers"
    />

    <div class="mt-4 grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
      <RouterLink
        v-for="item in counts"
        :key="item.kind"
        to="/inventory"
        class="flex items-center gap-3 rounded-panel border border-line bg-surface p-4 shadow-panel transition-colors hover:border-line-strong"
      >
        <NodeIcon :kind="item.kind" size="lg" />
        <span class="min-w-0">
          <span class="tabular block font-display text-xl font-semibold text-ink">{{ number(item.total, locale) }}</span>
          <span class="block truncate text-xs text-ink-faint">{{ t(`kind.${item.kind}`) }} · {{ item.detail }}</span>
        </span>
      </RouterLink>
    </div>
  </div>
</template>
