<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { bytes, percent } from '@/lib/format'
import { allOwners, type MapOwner, type MapPort, type MapRemote, type NetMap } from '@/lib/netmap'
import UiBadge, { type Tone } from '../ui/Badge.vue'
import UiButton from '../ui/Button.vue'
import IconX from '~icons/lucide/x'

// Detail of the item selected on the connection map: what it is and everything linked to it. Selecting a program
// covers its ports too, so "who uses this database" is one click.
const props = defineProps<{ map: NetMap, selectedId: string }>()
const emit = defineEmits<{ close: [] }>()
const { t, locale } = useI18n()

const owners = computed(() => allOwners(props.map))
const port = computed<MapPort | undefined>(() => props.map.ports.find(item => item.id === props.selectedId))
const owner = computed<MapOwner | undefined>(() => owners.value.find(item => item.id === props.selectedId))
const remote = computed<MapRemote | undefined>(() => [...props.map.clients, ...props.map.dests].find(item => item.id === props.selectedId))

const scopeTone: Record<string, Tone> = { all: 'warn', address: 'blue', loopback: 'neutral', public: 'warn', private: 'blue' }

/** Display name of any item on the map. */
function label(id: string): string {
  const item = props.map.ports.find(p => p.id === id)
  if (item) return `${item.port}/${item.proto}`
  const own = owners.value.find(o => o.id === id)
  if (own) return own.kind === 'unknown' ? t('netmap.unknownProcess') : own.name
  const rem = [...props.map.clients, ...props.map.dests].find(r => r.id === id)
  if (rem) return rem.port ? `${rem.ip}:${rem.port}` : rem.ip
  return id
}

interface Link { key: string, name: string, via?: string, count: number, kind: string }

/** Who connects to the selection (and on which port), and where the selection connects to. */
const linked = computed(() => {
  const id = props.selectedId
  const group = new Set([id, ...(owner.value?.ports ?? [])])
  const incoming: Link[] = props.map.edges
    .filter(edge => group.has(edge.to))
    .map(edge => ({ key: edge.id, name: label(edge.from), via: edge.to !== id ? label(edge.to) : undefined, count: edge.count, kind: edge.kind }))
  const outgoing: Link[] = props.map.edges
    .filter(edge => edge.from === id)
    .map(edge => ({ key: edge.id, name: label(edge.to), count: edge.count, kind: edge.kind }))
  if (port.value) {
    // A port is answered by its program.
    outgoing.unshift({ key: 'owner', name: label(port.value.ownerId), count: 0, kind: 'owner' })
  }
  return { incoming: incoming.sort((a, b) => b.count - a.count), outgoing: outgoing.sort((a, b) => b.count - a.count) }
})

const title = computed(() => {
  if (port.value) return `${port.value.port}/${port.value.proto}`
  if (owner.value) return label(owner.value.id)
  if (remote.value) return remote.value.port ? `${remote.value.ip}:${remote.value.port}` : remote.value.ip
  return ''
})
</script>

<template>
  <aside class="flex h-full flex-col border-l border-line bg-surface shadow-float">
    <header class="flex items-start gap-3 border-b border-line p-4">
      <div class="min-w-0 flex-1">
        <p class="truncate font-mono text-sm font-semibold text-ink" :title="title">{{ title }}</p>
        <p class="mt-1 flex flex-wrap items-center gap-1.5 text-xs text-ink-faint">
          <template v-if="port">
            {{ t('netmap.kind.port') }}
            <UiBadge :tone="scopeTone[port.scope]" dot>{{ t(`netmap.exposure.${port.scope}`) }}</UiBadge>
          </template>
          <template v-else-if="owner">
            {{ t(`netmap.kind.${owner.kind}`) }}
            <UiBadge v-if="owner.exposed" tone="warn" dot>{{ t('netmap.legend.exposed') }}</UiBadge>
          </template>
          <template v-else-if="remote">
            {{ t(`netmap.kind.${remote.kind}`) }}
            <UiBadge :tone="scopeTone[remote.scope]" dot>{{ t(`netmap.scope.${remote.scope}`) }}</UiBadge>
          </template>
        </p>
      </div>
      <UiButton variant="ghost" size="sm" icon-only :icon="IconX" :label="t('common.close')" @click="emit('close')" />
    </header>

    <div class="min-h-0 flex-1 space-y-5 overflow-y-auto p-4 text-[13px]">
      <dl v-if="port" class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2">
        <dt class="text-ink-faint">{{ t('netmap.facts.addresses') }}</dt><dd class="font-mono text-xs leading-5 break-all text-ink">{{ port.addresses.join(', ') }}</dd>
        <template v-if="port.containerPort">
          <dt class="text-ink-faint">{{ t('netmap.facts.containerPort') }}</dt><dd class="font-mono text-xs text-ink">{{ port.containerPort }}</dd>
        </template>
        <dt class="text-ink-faint">{{ t('netmap.facts.inbound') }}</dt><dd class="font-mono text-ink">{{ port.inbound }}</dd>
        <dt class="text-ink-faint">{{ t('netmap.facts.internal') }}</dt><dd class="font-mono text-ink">{{ port.internal }}</dd>
      </dl>
      <p v-if="port?.scope === 'all'" class="rounded-control bg-warn/10 px-3 py-2 text-xs text-warn">{{ t('netmap.exposedNote') }}</p>

      <dl v-if="owner" class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2">
        <template v-if="owner.pids.length">
          <dt class="text-ink-faint">PID</dt><dd class="font-mono text-xs text-ink">{{ owner.pids.join(', ') }}</dd>
        </template>
        <template v-if="owner.container">
          <dt class="text-ink-faint">{{ t('netmap.facts.image') }}</dt><dd class="font-mono text-xs break-all text-ink">{{ owner.container.image }}</dd>
          <dt class="text-ink-faint">CPU</dt><dd class="font-mono text-ink">{{ percent(owner.container.cpuPct, locale) }}</dd>
          <dt class="text-ink-faint">RAM</dt><dd class="font-mono text-ink">{{ bytes(owner.container.memBytes, locale) }}</dd>
          <template v-if="owner.container.networks?.length">
            <dt class="text-ink-faint">{{ t('netmap.facts.networks') }}</dt><dd class="font-mono text-xs text-ink">{{ owner.container.networks.join(', ') }}</dd>
          </template>
        </template>
        <dt class="text-ink-faint">{{ t('netmap.facts.ports') }}</dt><dd class="font-mono text-xs text-ink">{{ owner.ports.map(label).join(', ') || '—' }}</dd>
        <dt class="text-ink-faint">{{ t('netmap.facts.outbound') }}</dt><dd class="font-mono text-ink">{{ owner.outbound }}</dd>
      </dl>
      <p v-if="owner?.kind === 'unknown'" class="text-xs text-ink-faint">{{ t('netmap.unknownNote') }}</p>

      <dl v-if="remote" class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2">
        <dt class="text-ink-faint">{{ t('netmap.facts.connections') }}</dt><dd class="font-mono text-ink">{{ remote.count }}</dd>
      </dl>

      <div v-for="section in (['incoming', 'outgoing'] as const)" :key="section">
        <template v-if="linked[section].length">
          <p class="mb-1.5 text-xs font-medium text-ink-soft">{{ t(section === 'incoming' ? 'netmap.from' : 'netmap.to') }}</p>
          <ul class="space-y-1">
            <li v-for="item in linked[section]" :key="item.key" class="flex items-center justify-between gap-3 rounded-control bg-raised px-2.5 py-1.5">
              <span class="min-w-0 truncate font-mono text-xs text-ink">
                <span v-if="item.kind === 'internal'" class="mr-1 text-violet">↩</span>{{ item.name }}<span v-if="item.via" class="text-ink-faint"> → {{ item.via }}</span>
              </span>
              <span v-if="item.count" class="shrink-0 font-mono text-[11px] text-ink-faint">×{{ item.count }}</span>
            </li>
          </ul>
        </template>
      </div>
    </div>
  </aside>
</template>
